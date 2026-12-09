package catalog

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/jkanime/schedule"
)

var ordinalSeason = regexp.MustCompile(`\b([1-9][0-9]?)(?:st|nd|rd|th)-season\b`)
var numberedEdition = regexp.MustCompile(`\b(season|part)-?([1-9][0-9]?)\b`)
var romanSeasons = map[string]string{
	"ii": "2", "iii": "3", "iv": "4", "vi": "6", "vii": "7", "viii": "8", "ix": "9",
}

func titleWords(title string) string {
	title = strings.TrimSpace(title)
	if strings.HasSuffix(strings.ToLower(title), " (tv)") {
		title = title[:len(title)-len(" (tv)")]
	}
	// One-half can appear as a single character or as a fraction in titles.
	slug := ordinalSeason.ReplaceAllString(matchSlug(strings.ReplaceAll(title, "½", "1/2")), "season-$1")
	for _, suffix := range []string{"-tokubetsu-hen", "-special-episodes"} {
		if stem, ok := strings.CutSuffix(slug, suffix); ok {
			slug = stem + "-special"
			break
		}
	}
	// Publishers sometimes use a terminal number in place of a season label.
	if separator := strings.LastIndexByte(slug, '-'); separator >= 0 {
		stem, suffix := slug[:separator], slug[separator+1:]
		if number := romanSeasons[suffix]; number != "" {
			slug = strings.TrimSuffix(stem, "-season") + "-season-" + number
		} else if len(suffix) == 1 && suffix[0] >= '2' && suffix[0] <= '9' && canEndInSeason(stem) {
			slug = stem + "-season-" + suffix
		}
	}
	return numberedEdition.ReplaceAllString(slug, "$1-$2")
}

func canEndInSeason(stem string) bool {
	word := stem[strings.LastIndexByte(stem, '-')+1:]
	switch word {
	case "season", "part", "chapter", "volume", "episode", "cour", "movie", "film", "ova", "ona", "special":
		return false
	}
	last := word[len(word)-1]
	return last < '0' || last > '9'
}

func titleKey(title, premiereYear string) string {
	slug := titleWords(title)
	if premiereYear != "" {
		slug = strings.TrimSuffix(slug, "-"+premiereYear)
	}
	return strings.ReplaceAll(slug, "-", "")
}

func animeTitleKeys(anime catalog.Anime, premiereYear string) []string {
	keys := []string{titleKey(anime.Title, premiereYear)}
	for _, alias := range anime.AlternateTitles {
		if key := titleKey(alias, premiereYear); key != "" && !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	return keys
}

// scheduleCandidate suggests a canonical URL from one shared, cached season
// page. The series page must still confirm its title, date and format.
func scheduleCandidate(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, keys []string, year string) string {
	if anime.Status != "current" {
		return ""
	}
	week, err := schedule.WeeklySchedule(ctx, client)
	if err != nil {
		return ""
	}
	return candidateFromSchedule(week, anime.Title, keys, year)
}

func candidateFromSchedule(week catalog.WeeklySchedule, title string, keys []string, year string) string {
	var primary, aliases []string
	for _, group := range week.Days {
		for _, entry := range group.Entries {
			if entry.Episode == "" {
				continue
			}
			key := titleKey(entry.Title, year)
			if key == "" {
				continue
			}
			if key == keys[0] {
				primary = appendSlug(primary, entry.Slug)
			} else if slices.Contains(keys[1:], key) {
				aliases = appendSlug(aliases, entry.Slug)
			}
		}
	}
	if len(primary) > 0 {
		return uniqueSlug(primary)
	}
	if len(aliases) > 0 {
		return uniqueSlug(aliases)
	}
	return translatedScheduleCandidate(week, title)
}

func appendSlug(slugs []string, slug string) []string {
	if slices.Contains(slugs, slug) {
		return slugs
	}
	return append(slugs, slug)
}

func uniqueSlug(slugs []string) string {
	if len(slugs) == 1 {
		return slugs[0]
	}
	return ""
}

// A translated title can share a proper name and explicit season or part.
// Use a single candidate only. Neither signal is accepted as title evidence.
func translatedScheduleCandidate(week catalog.WeeklySchedule, title string) string {
	slug := titleWords(title)
	editions := numberedEdition.FindAllString(slug, -1)
	if len(editions) == 0 {
		return ""
	}
	words := strings.Split(slug, "-")
	var candidates []string
	for _, group := range week.Days {
		for _, entry := range group.Entries {
			if entry.Episode != "" && sharesEditionAndName(entry.Title, editions, words) {
				candidates = appendSlug(candidates, entry.Slug)
			}
		}
	}
	return uniqueSlug(candidates)
}

func sharesEditionAndName(title string, editions, words []string) bool {
	slug := titleWords(title)
	if !slices.Equal(editions, numberedEdition.FindAllString(slug, -1)) {
		return false
	}
	other := strings.Split(slug, "-")
	return slices.ContainsFunc(words, func(word string) bool {
		return len(word) >= 7 && word[0] >= 'a' && word[0] <= 'z' && slices.Contains(other, word)
	})
}

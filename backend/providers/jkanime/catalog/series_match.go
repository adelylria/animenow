package catalog

import (
	"context"
	"slices"
	"strings"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/jkanime/schedule"
)

// scheduleCandidate suggests a canonical URL from one shared, cached season
// page. The series page must still confirm its title, date and format.
func scheduleCandidate(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, keys titleKeys) string {
	if anime.Status != "current" {
		return ""
	}
	week, err := schedule.WeeklySchedule(ctx, client)
	if err != nil {
		return ""
	}
	return candidateFromSchedule(week, anime.Title, keys)
}

func candidateFromSchedule(week catalog.WeeklySchedule, title string, keys titleKeys) string {
	var found listingCandidates
	for _, group := range week.Days {
		for _, entry := range group.Entries {
			if entry.Episode != "" {
				found.add(keys.listingTier(entry.Title), entry.Slug)
			}
		}
	}
	if found.evidence != noTitle {
		return found.slug()
	}
	return translatedScheduleCandidate(week, title)
}

// listingCandidates keeps the slugs listed with the best title evidence.
type listingCandidates struct {
	evidence titleEvidence
	slugs    []string
}

func (c *listingCandidates) add(evidence titleEvidence, slug string) {
	if evidence == noTitle || evidence < c.evidence {
		return
	}
	if evidence > c.evidence {
		c.evidence, c.slugs = evidence, nil
	}
	c.slugs = appendSlug(c.slugs, slug)
}

// slug returns a candidate only when the best evidence names one series.
func (c listingCandidates) slug() string {
	return uniqueSlug(c.slugs)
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

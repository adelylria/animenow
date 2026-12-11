package catalog

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/htmlnode"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/jkanime/site"
)

const (
	directoryTTL      = 24 * time.Hour
	maxDirectoryPages = 4
)

var seasons = [...]string{"invierno", "primavera", "verano", "otoño"}

type directoryEntry struct {
	Slug   string `json:"slug"`
	Title  string `json:"title"`
	Format string `json:"type"`
}

type directoryPage struct {
	Page    int              `json:"current_page"`
	Last    int              `json:"last_page"`
	Entries []directoryEntry `json:"data"`
}

// JKAnime renders the directory from JSON embedded in the public page.
func loadDirectoryPage(ctx context.Context, client *providerhttp.Client, address string, page int) (directoryPage, error) {
	doc, err := client.GetHTML(ctx, address, directoryTTL)
	if err != nil {
		return directoryPage{}, err
	}
	for node := range doc.Descendants() {
		if node.Data != "script" {
			continue
		}
		if _, assignment, ok := strings.Cut(htmlnode.TextContent(node), "var animes ="); ok {
			var data directoryPage
			if err := json.NewDecoder(strings.NewReader(assignment)).Decode(&data); err == nil &&
				data.Page == page && data.Last >= page && data.Entries != nil && len(data.Entries) <= 100 {
				return data, nil
			}
		}
	}
	return directoryPage{}, providerhttp.ErrUnavailable
}

// quarter is one season of JKAnime's directory; season indexes seasons.
type quarter struct{ year, season int }

func (q quarter) add(n int) quarter {
	index := q.year*len(seasons) + q.season + n
	return quarter{year: index / len(seasons), season: index % len(seasons)}
}

// directoryQuarters lists the quarter of a premiere and, in its first or last
// month, the adjacent quarter where JKAnime may list the series instead.
func directoryQuarters(start time.Time) []quarter {
	month := int(start.Month()) - 1
	own := quarter{year: start.Year(), season: month / 3}
	switch month % 3 {
	case 0:
		return []quarter{own, own.add(-1)}
	case 2:
		return []quarter{own, own.add(1)}
	default:
		return []quarter{own}
	}
}

// A quarter is shared by all series that premiered in it. The published
// directory narrows down the candidates; the anime page confirms the match.
func directoryCandidate(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, q quarter, keys titleKeys) (string, error) {
	params := url.Values{"fecha": {strconv.Itoa(q.year)}, "temporada": {seasons[q.season]}}
	var entries []directoryEntry
	for page := 1; page <= maxDirectoryPages; page++ {
		if page > 1 {
			params.Set("p", strconv.Itoa(page))
		}
		data, err := loadDirectoryPage(ctx, client, site.Origin+"directorio?"+params.Encode(), page)
		if err != nil {
			return "", err
		}
		// A partial directory cannot establish that a candidate is unique.
		if data.Last > maxDirectoryPages {
			return "", nil
		}
		entries = append(entries, data.Entries...)
		if page == data.Last {
			break
		}
	}
	return candidateFromDirectory(entries, anime, keys), nil
}

func candidateFromDirectory(entries []directoryEntry, anime catalog.Anime, keys titleKeys) string {
	var found listingCandidates
	var translated, similar []string
	format := strings.ToLower(anime.Format)
	for _, entry := range entries {
		if !catalog.ValidJKAnimeSlug(entry.Slug) || !listedFormat(entry, anime, format, keys) {
			continue
		}
		evidence := keys.listingTier(entry.Title)
		switch {
		case evidence != noTitle:
			found.add(evidence, entry.Slug)
		case sharesTitlePrefix(anime.Title, entry.Title):
			translated = appendSlug(translated, entry.Slug)
		case sharesMostWords(anime.Title, entry.Title):
			similar = appendSlug(similar, entry.Slug)
		}
	}
	if found.evidence != noTitle {
		return found.slug()
	}
	if len(translated) > 0 {
		return uniqueSlug(translated)
	}
	return uniqueSlug(similar)
}

func listedFormat(entry directoryEntry, anime catalog.Anime, format string, keys titleKeys) bool {
	kind := strings.ToLower(entry.Format)
	return matchesFormat("tipo: "+kind, format) ||
		kind == "ona" && singleEpisodeFilm(anime, format) && titleKey(entry.Title, keys.year) == keys.exact[0]
}

// A common franchise name can locate a translated title. The shared prefix
// never validates a match, and it must not point at a different season or part.
func sharesTitlePrefix(first, second string) bool {
	a, b := titleWords(first), titleWords(second)
	if !slices.Equal(numberedEdition.FindAllString(a, -1), numberedEdition.FindAllString(b, -1)) {
		return false
	}
	left, right := strings.Split(a, "-"), strings.Split(b, "-")
	if len(left) < 4 || len(right) < 4 {
		return false
	}
	return len(strings.Join(left[:3], "")) >= 15 && slices.Equal(left[:3], right[:3])
}

// A respelled or retranslated title can still share most of its words, such
// as "FX Fighter Kurumi-chan" and "FX Senshi Kurumi-chan". Like a shared
// prefix, this only locates a page, never another season or part.
func sharesMostWords(first, second string) bool {
	a, b := titleWords(first), titleWords(second)
	if !slices.Equal(numberedEdition.FindAllString(a, -1), numberedEdition.FindAllString(b, -1)) {
		return false
	}
	left, right := distinctWords(a), distinctWords(b)
	if len(left) < 3 || len(right) < 3 {
		return false
	}
	shared := 0
	for _, word := range left {
		if slices.Contains(right, word) {
			shared++
		}
	}
	// At least three in five of all their distinct words.
	return 5*shared >= 3*(len(left)+len(right)-shared)
}

func distinctWords(slug string) []string {
	words := strings.Split(slug, "-")
	slices.Sort(words)
	return slices.Compact(words)
}

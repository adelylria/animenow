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

// A quarter is shared by all series that premiered in it. The published
// directory narrows down the candidates; the anime page confirms the match.
func directoryCandidate(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, start time.Time, keys []string) (string, error) {
	season := seasons[(start.Month()-1)/3]
	params := url.Values{"fecha": {start.Format("2006")}, "temporada": {season}}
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
	return candidateFromDirectory(entries, anime, start.Format("2006"), keys), nil
}

func candidateFromDirectory(entries []directoryEntry, anime catalog.Anime, year string, keys []string) string {
	var primary, aliases, translated []string
	format := strings.ToLower(anime.Format)
	for _, entry := range entries {
		if !catalog.ValidJKAnimeSlug(entry.Slug) {
			continue
		}
		key := titleKey(entry.Title, year)
		if key == "" {
			continue
		}
		kind := strings.ToLower(entry.Format)
		if !matchesFormat("tipo: "+kind, format) && !(kind == "ona" && key == keys[0] && singleEpisodeFilm(anime, format)) {
			continue
		}
		switch {
		case key == keys[0]:
			primary = appendSlug(primary, entry.Slug)
		case slices.Contains(keys[1:], key):
			aliases = appendSlug(aliases, entry.Slug)
		case sharesTitlePrefix(anime.Title, entry.Title):
			translated = appendSlug(translated, entry.Slug)
		}
	}
	if len(primary) > 0 {
		return uniqueSlug(primary)
	}
	if len(aliases) > 0 {
		return uniqueSlug(aliases)
	}
	return uniqueSlug(translated)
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

// Package ranking reads the series JKAnime's users are watching most.
package ranking

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/htmlnode"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/jkanime/site"
	"golang.org/x/net/html"
)

// rankingTTL keeps a ranking for half an hour. It counts the users who have
// saved each series as being watched, which changes slowly.
const rankingTTL = 30 * time.Minute

// Watching reads the series most JKAnime users have saved as being watched,
// the most watched first.
func Watching(ctx context.Context, client *providerhttp.Client) (catalog.Ranking, error) {
	doc, err := client.GetHTML(ctx, site.Origin+"ranking", rankingTTL)
	if err != nil {
		return catalog.Ranking{}, err
	}
	// The series being watched come first. JKAnime gives the next block, of
	// the series already watched, the same class.
	block := site.FirstElement(doc, "div", "page_mirando")
	if block == nil {
		return catalog.Ranking{}, providerhttp.ErrUnavailable
	}
	result := catalog.Ranking{Entries: []catalog.RankedSeries{}}
	seen := map[string]bool{}
	for item := range block.Descendants() {
		if item.Data != "div" || !htmlnode.HasClass(item, "anime__item") {
			continue
		}
		entry := rankedSeries(item)
		if entry.Slug == "" || entry.Title == "" || seen[entry.Slug] {
			continue
		}
		seen[entry.Slug] = true
		result.Entries = append(result.Entries, entry)
	}
	if len(result.Entries) == 0 {
		return catalog.Ranking{}, providerhttp.ErrUnavailable
	}
	return result, nil
}

// rankedSeries reads a card of the ranking. A card that does not open a
// series has no slug.
func rankedSeries(item *html.Node) catalog.RankedSeries {
	slug, episode := site.SeriesLink(site.FirstElement(item, "a", ""))
	if episode != "" {
		slug = ""
	}
	return catalog.RankedSeries{
		Title:    site.ElementText(site.FirstElement(item, "h5", "")),
		Slug:     slug,
		Cover:    site.Poster(site.FirstElement(item, "div", "anime__item__pic"), "data-setbg"),
		Watching: watchers(site.ElementText(site.FirstElement(item, "span", "tags"))),
	}
}

// watchers reads a count such as "14304 usuarios", with or without a point
// between the thousands.
func watchers(label string) int {
	digits, _, _ := strings.Cut(label, " ")
	n, err := strconv.Atoi(strings.ReplaceAll(digits, ".", ""))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

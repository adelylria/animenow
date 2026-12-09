package fansubscat

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strconv"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
)

// List pages the file IDs linked by the series page. An episode and all its
// published copies stay together, including corrected files and other groups.
// The exclusive chapter-number cursor is stable when newer episodes appear.
func List(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, cursor string) (editions.ListPage, error) {
	before := math.Inf(1)
	if cursor != "" {
		if !editions.ValidEpisode(cursor) {
			return editions.ListPage{}, catalog.ErrInvalidInput
		}
		before, _ = strconv.ParseFloat(cursor, 64)
	}
	doc, err := seriesPage(ctx, client, anime)
	if err != nil || doc == nil {
		return editions.ListPage{}, err
	}
	items := versionEditions(doc, anime.Title, "")
	number := func(item editions.Edition) float64 { v, _ := strconv.ParseFloat(item.Episode, 64); return v }
	slices.SortStableFunc(items, func(a, b editions.Edition) int { return cmp.Compare(number(b), number(a)) })
	result := editions.ListPage{}
	previous := math.Inf(1)
	chapters := 0
	for _, item := range items {
		current := number(item)
		if current >= before {
			continue
		}
		if current != previous {
			if chapters == catalog.PageSize {
				result.Next = result.Editions[len(result.Editions)-1].Episode
				break
			}
			chapters++
			previous = current
		}
		result.Editions = append(result.Editions, item)
	}
	return result, nil
}

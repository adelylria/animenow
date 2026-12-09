// Package tenrai retrieves MyAnimeList episode metadata from Tenrai.
package tenrai

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
)

// Episodes retrieves one page of episode metadata from MyAnimeList via Tenrai.
func Episodes(ctx context.Context, client *providerhttp.Client, mapping catalog.Mappings, page int) (catalog.EpisodePage, error) {
	mal := mapping.FirstID("myanimelist/anime")
	if mal == "" {
		return catalog.EmptyGuide(page), nil
	}
	// Each 100-episode response serves five local pages from the same cache entry.
	const upstreamSize = 100
	offset := (page - 1) * catalog.PageSize
	remotePage := offset/upstreamSize + 1
	start := offset % upstreamSize
	address := fmt.Sprintf("https://api.tenrai.org/v1/anime/%s/episodes?page=%d", mal, remotePage)
	var data struct {
		Pagination struct {
			HasNext bool `json:"has_next_page"`
		}
		Data []struct {
			Number        int `json:"mal_id"`
			Title, Aired  string
			Filler, Recap bool
		}
	}
	if err := client.GetJSON(ctx, address, 24*time.Hour, &data); err != nil {
		return catalog.MappedLookupError(page, err)
	}
	start = min(start, len(data.Data))
	end := min(start+catalog.PageSize, len(data.Data))
	episodes := make([]catalog.Episode, 0, end-start)
	for _, row := range data.Data[start:end] {
		kind := "regular"
		switch {
		case row.Recap:
			kind = "recap"
		case row.Filler:
			kind = "filler"
		}
		date, _, _ := strings.Cut(row.Aired, "T")
		number := strconv.Itoa(row.Number)
		episodes = append(episodes, catalog.Episode{
			ID: mal + "/" + number, Title: row.Title, Kind: kind, Number: number, AirDate: date,
		})
	}
	total := -1
	if !data.Pagination.HasNext && (len(data.Data) > 0 || remotePage == 1) {
		total = (remotePage-1)*upstreamSize + len(data.Data)
	}
	return catalog.EpisodePage{Page: page, Total: total, HasNext: end < len(data.Data) || data.Pagination.HasNext,
		Episodes: episodes, URL: "https://myanimelist.net/anime/" + mal}, nil
}

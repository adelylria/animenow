package bangumi

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/wikidata"
)

// Episodes retrieves one page of episode metadata from Bangumi.
func Episodes(ctx context.Context, client *providerhttp.Client, mapping catalog.Mappings, page int) (catalog.EpisodePage, error) {
	id := mapping.FirstID("bangumi", "bangumi/anime")
	if id == "" {
		links, err := wikidata.ForMAL(ctx, client, mapping.FirstID("myanimelist/anime"))
		if err != nil {
			return catalog.EpisodePage{}, err
		}
		id = links.Bangumi
	}
	if id == "" {
		return catalog.EmptyGuide(page), nil
	}
	offset := (page - 1) * catalog.PageSize
	address := fmt.Sprintf("https://api.bgm.tv/v0/episodes?subject_id=%s&limit=%d&offset=%d", id, catalog.PageSize, offset)
	var data struct {
		Total int
		Data  []struct {
			ID, Type      int
			Name, Airdate string
			NameCN        string `json:"name_cn"`
			EP, Sort      json.Number
		}
	}
	if err := client.GetJSON(ctx, address, catalog.GuideTTL, &data); err != nil {
		return catalog.MappedLookupError(page, err)
	}
	episodes := make([]catalog.Episode, 0, len(data.Data))
	kinds := [...]string{"regular", "special", "opening", "ending", "promo", "other"}
	for _, row := range data.Data {
		kind := "other"
		if row.Type >= 0 && row.Type < len(kinds) {
			kind = kinds[row.Type]
		}
		title := row.Name
		if title == "" {
			title = row.NameCN
		}
		number := row.EP.String()
		order := row.Sort.String()
		if order == number {
			order = ""
		}
		episodes = append(episodes, catalog.Episode{
			ID: strconv.Itoa(row.ID), Title: title, Number: number, SourceOrder: order, Kind: kind, AirDate: row.Airdate,
		})
	}
	return catalog.EpisodePage{Page: page, Total: data.Total, HasNext: offset+len(episodes) < data.Total && len(episodes) > 0,
		Episodes: episodes, URL: "https://bgm.tv/subject/" + id + "/ep"}, nil
}

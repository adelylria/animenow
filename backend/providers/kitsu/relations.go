package kitsu

import (
	"context"
	"net/url"

	"github.com/adelylria/animenow/backend/catalog"
)

// relationsURL asks for the closest relations of an entry, with each related
// anime in the fieldset of its detail. Kitsu sorts the roles from sequels down.
func relationsURL(id string) string {
	return kitsuBase + "/" + id + "/media-relationships?" + url.Values{
		"include":                    {"destination"},
		"fields[mediaRelationships]": {"role,destination"},
		"fields[anime]":              {animeFields},
		"fields[manga]":              {"slug"},
		"sort":                       {"role"},
		"page[limit]":                {"20"},
	}.Encode()
}

type kitsuRelationships struct {
	Data []struct {
		Attributes struct {
			Role string `json:"role"`
		} `json:"attributes"`
		Relationships struct {
			Destination struct {
				Data struct {
					Type string `json:"type"`
					ID   string `json:"id"`
				} `json:"data"`
			} `json:"destination"`
		} `json:"relationships"`
	} `json:"data"`
	Included []struct {
		Type string `json:"type"`
		kitsuResource[kitsuAnime]
	} `json:"included"`
}

// Related lists the anime related to an entry. Each one is remembered, so its
// ficha opens without asking Kitsu again.
func (s *Provider) Related(ctx context.Context, id string) ([]catalog.RelatedSeries, error) {
	if !catalog.ValidID(id) {
		return nil, catalog.ErrInvalidInput
	}
	var result kitsuRelationships
	if err := s.http.GetJSON(ctx, relationsURL(id), animeTTL, &result); err != nil {
		return nil, err
	}
	if result.Data == nil {
		return nil, catalog.ErrUnavailable
	}
	anime := make(map[string]kitsuResource[kitsuAnime], len(result.Included))
	for _, item := range result.Included {
		if item.Type == "anime" && catalog.ValidID(item.ID) {
			anime[item.ID] = item.kitsuResource
		}
	}
	related := make([]catalog.RelatedSeries, 0, len(result.Data))
	seen := map[string]bool{id: true}
	for _, relation := range result.Data {
		destination := relation.Relationships.Destination.Data
		resource, ok := anime[destination.ID]
		entry := resource.Attributes.anime(resource.ID, false)
		if destination.Type != "anime" || !ok || seen[entry.ID] || entry.Title == "" {
			continue
		}
		seen[entry.ID] = true
		s.rememberAnime(resource)
		related = append(related, catalog.RelatedSeries{
			Relation: catalog.Relation(relation.Attributes.Role), ID: entry.ID, Title: entry.Title,
			Format: entry.Format, StartDate: entry.StartDate,
		})
	}
	return related, nil
}

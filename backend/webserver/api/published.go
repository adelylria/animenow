package api

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/episodeindex"
)

// A batch covers the series shown together on the home page.
const maxUpcomingBatch = 12

func registerPublished(mux *http.ServeMux, service *episodeindex.Service) {
	mux.HandleFunc("GET /api/catalog/published", catalogPublished(service.Count))
	mux.HandleFunc("GET /api/anime/{id}/episode-index", jsonPage(func(r *http.Request, page int) (any, error) {
		q := r.URL.Query()
		if q.Has("number") && (q.Get("number") == "" || q.Has("page")) {
			return nil, catalog.ErrInvalidInput
		}
		return service.Page(r.Context(), r.PathValue("id"), page, q.Get("number"))
	}))
	mux.HandleFunc("GET /api/episode-index/upcoming", upcomingEpisodes(service.Next))
}

func catalogPublished(count func(context.Context, string) (episodeindex.Count, error)) http.HandlerFunc {
	return jsonPage(func(r *http.Request, _ int) (any, error) {
		ids, err := readCatalogIDs(r.URL.Query())
		if err != nil {
			return nil, err
		}
		if len(ids) == 2 && ids[0] == ids[1] {
			ids = ids[:1]
		}
		return scatterGather(r.Context(), ids, episodeindex.Count{Status: episodeindex.Unknown}, count)
	})
}

type upcomingItem struct {
	episodeindex.Upcoming
	Unavailable bool `json:"unavailable,omitempty"`
}

// readUpcomingItems reads "anime@episode" pairs. An empty episode asks for the
// first one. Anime IDs and episode numbers never contain "@" or ",".
func readUpcomingItems(raw string) ([]string, error) {
	items := strings.Split(raw, ",")
	if raw == "" || len(items) > maxUpcomingBatch {
		return nil, catalog.ErrInvalidInput
	}
	unique := make([]string, 0, len(items))
	for _, item := range items {
		id, after, found := strings.Cut(item, "@")
		if !found || !catalog.ValidAnimeID(id) || (after != "" && !editions.ValidEpisode(after)) {
			return nil, catalog.ErrInvalidInput
		}
		if !slices.Contains(unique, item) {
			unique = append(unique, item)
		}
	}
	return unique, nil
}

// upcomingEpisodes resolves a batch in parallel. Each series keeps its own
// fallback, so a slow or failing source does not hide the rest.
func upcomingEpisodes(next func(context.Context, string, string) (episodeindex.Upcoming, error)) http.HandlerFunc {
	return jsonPage(func(r *http.Request, _ int) (any, error) {
		items, err := readUpcomingItems(r.URL.Query().Get("items"))
		if err != nil {
			return nil, err
		}
		return scatterGather(r.Context(), items, upcomingItem{Unavailable: true}, func(ctx context.Context, item string) (upcomingItem, error) {
			id, after, _ := strings.Cut(item, "@")
			found, err := next(ctx, id, after)
			return upcomingItem{Upcoming: found}, err
		})
	})
}

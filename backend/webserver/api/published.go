package api

import (
	"context"
	"net/http"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/episodeindex"
)

func registerPublished(mux *http.ServeMux, service *episodeindex.Service) {
	mux.HandleFunc("GET /api/catalog/published", catalogPublished(service.Count))
	mux.HandleFunc("GET /api/anime/{id}/episode-index", jsonPage(func(r *http.Request, page int) (any, error) {
		q := r.URL.Query()
		if q.Has("number") && (q.Get("number") == "" || q.Has("page")) {
			return nil, catalog.ErrInvalidInput
		}
		return service.Page(r.Context(), r.PathValue("id"), page, q.Get("number"))
	}))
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
		return catalogBatch(r.Context(), ids, episodeindex.Count{Status: episodeindex.Unknown}, count)
	})
}

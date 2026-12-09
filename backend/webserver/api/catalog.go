package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/directory"
	"github.com/adelylria/animenow/backend/providers/wikidata"
)

func registerCatalog(mux *http.ServeMux, service *directory.Service) {
	mux.HandleFunc("GET /api/programacion", jsonPage(func(r *http.Request, _ int) (any, error) {
		return service.Programming(r.Context())
	}))
	mux.HandleFunc("GET /api/horario", jsonPage(func(r *http.Request, _ int) (any, error) {
		return service.WeeklySchedule(r.Context())
	}))
	mux.HandleFunc("GET /api/catalog", jsonPage(func(r *http.Request, page int) (any, error) {
		return service.Catalog(r.Context(), r.URL.Query().Get("q"), page)
	}))
	mux.HandleFunc("GET /api/anime/{id}", jsonPage(func(r *http.Request, _ int) (any, error) {
		return service.Anime(r.Context(), r.PathValue("id"))
	}))
	mux.HandleFunc("GET /api/anime/{id}/sources", jsonPage(func(r *http.Request, _ int) (any, error) {
		sources, err := service.Sources(r.Context(), r.PathValue("id"))
		return struct {
			Sources []catalog.Source `json:"sources"`
		}{sources}, err
	}))
	mux.HandleFunc("GET /api/anime/{id}/episodes", jsonPage(func(r *http.Request, page int) (any, error) {
		source := r.URL.Query().Get("source")
		if source == "" {
			source = "kitsu"
		}
		return service.Episodes(r.Context(), r.PathValue("id"), source, page)
	}))
	mux.HandleFunc("GET /api/anime/{id}/introduccion", jsonPage(func(r *http.Request, _ int) (any, error) {
		return service.Introduction(r.Context(), r.PathValue("id"))
	}))
}

func readCatalogIDs(q url.Values) ([]string, error) {
	ids := strings.Split(q.Get("ids"), ",")
	if len(ids) > 2 {
		return nil, catalog.ErrInvalidInput
	}
	for _, id := range ids {
		if !catalog.ValidID(id) {
			return nil, catalog.ErrInvalidInput
		}
	}
	return ids, nil
}

// A failed lookup falls back independently of the other results in the batch.
func catalogBatch[T any](ctx context.Context, ids []string, unknown T, lookup func(context.Context, string) (T, error)) (map[string]T, error) {
	rows := make([]T, len(ids))
	var group sync.WaitGroup
	for i, id := range ids {
		group.Go(func() {
			row, err := lookup(ctx, id)
			if err != nil {
				row = unknown
			}
			rows[i] = row
		})
	}
	group.Wait()
	result := make(map[string]T, len(ids))
	for i, id := range ids {
		result[id] = rows[i]
	}
	return result, ctx.Err()
}

func jsonPage(load func(*http.Request, int) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(contentTypeHeader, "application/json; charset=utf-8")
		page, err := parsePage(r.URL.Query().Get("page"))
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		if id := r.PathValue("id"); id != "" && !catalog.ValidAnimeID(id) {
			writeCatalogError(w, catalog.ErrInvalidInput)
			return
		}
		result, err := load(r, page)
		if r.Context().Err() != nil {
			return
		}
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		if r.Method != http.MethodHead {
			_ = json.NewEncoder(w).Encode(result)
		}
	}
}

func parsePage(raw string) (int, error) {
	if raw == "" {
		return 1, nil
	}
	n, err := strconv.ParseUint(raw, 10, 31)
	if err != nil || n < 1 || n > (1<<31-1)/catalog.PageSize {
		return 0, catalog.ErrInvalidInput
	}
	return int(n), nil
}

func writeCatalogError(w http.ResponseWriter, err error) {
	status := http.StatusBadGateway
	message, catalan := "No se pudo consultar la fuente. Inténtalo de nuevo.", "No s’ha pogut consultar la font. Torna-ho a provar."
	switch {
	case errors.Is(err, catalog.ErrInvalidInput):
		status, message, catalan = http.StatusBadRequest, "La consulta no es válida.", "La consulta no és vàlida."
	case errors.Is(err, catalog.ErrNotFound):
		status, message, catalan = http.StatusNotFound, "No se encontró la ficha en la fuente.", "No s’ha trobat la fitxa a la font."
	case errors.Is(err, catalog.ErrRateLimited):
		status, message, catalan = http.StatusTooManyRequests, "La fuente ha limitado las consultas. Vuelve a intentarlo más tarde.", "La font ha limitat les consultes. Torna-ho a provar més tard."
	case errors.Is(err, context.DeadlineExceeded):
		status, message, catalan = http.StatusGatewayTimeout, "La fuente ha tardado demasiado en responder.", "La font ha trigat massa a respondre."
	case errors.Is(err, catalog.ErrUnavailable):
		status, message, catalan = http.StatusServiceUnavailable, "La fuente no está disponible en este momento.", "La font no està disponible en aquest moment."
	}
	if errors.Is(err, wikidata.ErrLookup) {
		message = "No se pudo identificar la obra en Wikidata. " + message
		catalan = "No s’ha pogut identificar l’obra a Wikidata. " + catalan
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message, "errorCa": catalan})
}

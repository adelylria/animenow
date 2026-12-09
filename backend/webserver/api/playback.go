package api

import (
	"encoding/json"
	"mime"
	"net/http"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/playback"
)

func registerPlayback(mux *http.ServeMux, service *playback.Service, openURL func(string) error) {
	mux.HandleFunc("GET /api/anime/{id}/playback", jsonPage(func(r *http.Request, _ int) (any, error) {
		q := r.URL.Query()
		return service.LookupProvider(r.Context(), r.PathValue("id"), q.Get("episode"), q.Get("provider"), q.Get("edition"))
	}))
	mux.HandleFunc("GET /api/anime/{id}/playback/list", jsonPage(func(r *http.Request, _ int) (any, error) {
		q := r.URL.Query()
		if q.Has("episode") {
			if q.Has("cursor") {
				return nil, catalog.ErrInvalidInput
			}
			return service.ListEpisode(r.Context(), r.PathValue("id"), q.Get("episode"), q.Get("provider"))
		}
		return service.List(r.Context(), r.PathValue("id"), q.Get("provider"), q.Get("cursor"))
	}))
	mux.HandleFunc("POST /api/playback/open", openPlaybackLink(openURL))
}

func openPlaybackLink(openURL func(string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "http://"+r.Host {
			http.Error(w, "Origen no permitido", http.StatusForbidden)
			return
		}
		media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if media != "application/json" {
			http.Error(w, "Se esperaba un enlace en JSON", http.StatusUnsupportedMediaType)
			return
		}
		var input struct{ URL string }
		body := http.MaxBytesReader(w, r.Body, 2048)
		defer body.Close()
		if json.NewDecoder(body).Decode(&input) != nil || !playback.ExternalURL(input.URL) {
			http.Error(w, "Enlace de reproducción no válido", http.StatusBadRequest)
			return
		}
		if openURL == nil || openURL(input.URL) != nil {
			http.Error(w, "No se pudo abrir el reproductor oficial", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

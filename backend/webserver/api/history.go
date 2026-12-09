package api

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/db"
	"github.com/adelylria/animenow/backend/editions"
)

const (
	watchedPath           = "/api/history/watched"
	maxWatchedBatch       = 100
	historyUnavailable    = "El historial no está disponible."
	invalidHistoryRequest = "La consulta del historial no es válida."
)

// RegisterHistory exposes the local watched state, even if the database could not be opened.
func RegisterHistory(mux *http.ServeMux, database *db.Service) {
	mux.HandleFunc("GET "+watchedPath, readWatched(database))
	mux.HandleFunc("PUT "+watchedPath, updateWatched(database))
}

func readWatched(database *db.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		series := query.Get("series")
		episodes := strings.SplitN(query.Get("episodes"), ",", maxWatchedBatch+1)
		if !catalog.ValidID(series) || len(episodes) > maxWatchedBatch || slices.ContainsFunc(episodes, func(number string) bool {
			return !editions.ValidEpisode(number)
		}) {
			http.Error(w, invalidHistoryRequest, http.StatusBadRequest)
			return
		}
		if database == nil {
			http.Error(w, historyUnavailable, http.StatusServiceUnavailable)
			return
		}
		watched, err := database.Watched(r.Context(), "jk:"+series, episodes)
		if err != nil {
			http.Error(w, historyUnavailable, http.StatusServiceUnavailable)
			return
		}
		w.Header().Set(contentTypeHeader, "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(struct {
			Watched []string `json:"watched"`
		}{Watched: watched})
	}
}

func updateWatched(database *db.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "http://"+r.Host {
			http.Error(w, "Origen no permitido", http.StatusForbidden)
			return
		}
		media, _, _ := mime.ParseMediaType(r.Header.Get(contentTypeHeader))
		if media != "application/json" {
			http.Error(w, "Se esperaba una consulta en JSON", http.StatusUnsupportedMediaType)
			return
		}
		var input struct {
			Series  string `json:"series"`
			Episode string `json:"episode"`
			Watched *bool  `json:"watched"`
		}
		body := http.MaxBytesReader(w, r.Body, 1024)
		defer body.Close()
		decoder := json.NewDecoder(body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF || input.Watched == nil ||
			!catalog.ValidID(input.Series) || !editions.ValidEpisode(input.Episode) {
			http.Error(w, invalidHistoryRequest, http.StatusBadRequest)
			return
		}
		if database == nil || database.SetWatched(r.Context(), "jk:"+input.Series, input.Episode, *input.Watched) != nil {
			http.Error(w, historyUnavailable, http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

package api

import (
	"encoding/json"
	"net/http"

	"github.com/adelylria/animenow/backend/preferences"
)

func registerPreferences(mux *http.ServeMux, store *preferences.Store) {
	mux.HandleFunc("GET /api/preferences", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(contentTypeHeader, "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(store.Snapshot())
	})
	mux.HandleFunc("PUT /api/preferences", func(w http.ResponseWriter, r *http.Request) {
		data, err := preferences.Decode(http.MaxBytesReader(w, r.Body, preferences.MaxBytes))
		if err != nil {
			http.Error(w, "Invalid preferences", http.StatusBadRequest)
			return
		}
		if err := store.Update(data); err != nil {
			http.Error(w, "Could not save preferences", http.StatusInternalServerError)
			return
		}
		w.Header().Set(contentTypeHeader, "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(data)
	})
}

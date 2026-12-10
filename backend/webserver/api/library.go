package api

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/adelylria/animenow/backend/library"
)

const (
	libraryPath = "/api/library"
	// Enough for a series snapshot with its longest title and cover address.
	maxLibraryRequest = 4096
)

type episodeChange struct {
	library.Series
	Episode string `json:"episode"`
}

// RegisterLibrary exposes the local library, even if the database could not be opened.
func RegisterLibrary(mux *http.ServeMux, service *library.Service) {
	mux.HandleFunc("GET "+libraryPath, libraryRead(func(r *http.Request) (any, error) {
		entries, err := service.Entries(r.Context())
		return struct {
			Entries []library.Entry `json:"entries"`
		}{entries}, err
	}))
	mux.HandleFunc("GET "+libraryPath+"/watched", libraryRead(func(r *http.Request) (any, error) {
		q := r.URL.Query()
		return service.Watched(r.Context(), q.Get("series"), strings.SplitN(q.Get("episodes"), ",", library.MaxEpisodes+1))
	}))
	mux.HandleFunc("GET "+libraryPath+"/position", libraryRead(func(r *http.Request) (any, error) {
		q := r.URL.Query()
		return service.Position(r.Context(), q.Get("series"), q.Get("episode"))
	}))
	mux.HandleFunc("PUT "+libraryPath+"/series", libraryChange(func(r *http.Request, change library.Series) error {
		return service.Save(r.Context(), change)
	}))
	mux.HandleFunc("PUT "+libraryPath+"/watched", libraryChange(func(r *http.Request, change struct {
		episodeChange
		Watched *bool `json:"watched"`
	}) error {
		if change.Watched == nil {
			return library.ErrInvalidInput
		}
		return service.SetWatched(r.Context(), change.Series, change.Episode, *change.Watched)
	}))
	mux.HandleFunc("PUT "+libraryPath+"/position", libraryChange(func(r *http.Request, change struct {
		episodeChange
		library.Position
	}) error {
		return service.SavePosition(r.Context(), change.Series, change.Episode, change.Position)
	}))
	mux.HandleFunc("PUT "+libraryPath+"/following", libraryChange(func(r *http.Request, change struct {
		library.Series
		Following *bool `json:"following"`
	}) error {
		if change.Following == nil {
			return library.ErrInvalidInput
		}
		return service.Follow(r.Context(), change.Series, *change.Following)
	}))
	mux.HandleFunc("PUT "+libraryPath+"/dismissed", libraryChange(func(r *http.Request, change struct {
		Series string `json:"series"`
	}) error {
		return service.Dismiss(r.Context(), change.Series)
	}))
}

func libraryRead(load func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		result, err := load(r)
		if err != nil {
			writeLibraryError(w, err)
			return
		}
		w.Header().Set(contentTypeHeader, "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(result)
	}
}

// libraryChange accepts one JSON object from the app's own page.
func libraryChange[T any](apply func(*http.Request, T) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "http://"+r.Host {
			writeJSONError(w, http.StatusForbidden, "Origen no permitido.", "Origen no permès.")
			return
		}
		if media, _, _ := mime.ParseMediaType(r.Header.Get(contentTypeHeader)); media != "application/json" {
			writeJSONError(w, http.StatusUnsupportedMediaType, "Se esperaba una consulta en JSON.", "S’esperava una consulta en JSON.")
			return
		}
		var change T
		body := http.MaxBytesReader(w, r.Body, maxLibraryRequest)
		defer body.Close()
		decoder := json.NewDecoder(body)
		decoder.DisallowUnknownFields()
		err := library.ErrInvalidInput
		if decoder.Decode(&change) == nil && decoder.Decode(new(any)) == io.EOF {
			err = apply(r, change)
		}
		if err != nil {
			writeLibraryError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func writeLibraryError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, library.ErrInvalidInput):
		writeJSONError(w, http.StatusBadRequest, "La consulta de la biblioteca no es válida.", "La consulta de la biblioteca no és vàlida.")
	case errors.Is(err, library.ErrNotFound):
		writeJSONError(w, http.StatusNotFound, "La serie no está en tu biblioteca.", "La sèrie no és a la teva biblioteca.")
	default:
		writeJSONError(w, http.StatusServiceUnavailable, "La biblioteca no está disponible.", "La biblioteca no està disponible.")
	}
}

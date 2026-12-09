package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sync/atomic"

	"github.com/adelylria/animenow/backend/updater"
)

type UpdateService interface {
	Current() updater.Status
	Check(context.Context) (updater.Status, error)
	Stage(context.Context, string) error
	Restart(context.Context) error
}

func RegisterUpdates(mux *http.ServeMux, origin string, service UpdateService) {
	installer := &updateInstaller{origin: origin, service: service}
	mux.HandleFunc("GET /api/updates", func(w http.ResponseWriter, _ *http.Request) {
		writeUpdateStatus(w, service.Current())
	})
	mux.HandleFunc("GET /api/updates/latest", func(w http.ResponseWriter, r *http.Request) {
		status, err := service.Check(r.Context())
		if err != nil {
			slog.Warn("update check failed", "error", err)
			http.Error(w, "Update check failed", http.StatusBadGateway)
			return
		}
		writeUpdateStatus(w, status)
	})
	mux.HandleFunc("POST /api/updates/install", installer.install)
	mux.HandleFunc("GET /api/updates/install", func(w http.ResponseWriter, _ *http.Request) {
		writeUpdateStatus(w, struct {
			Failed bool `json:"failed"`
		}{Failed: installer.restartFailed.Load()})
	})
}

type updateInstaller struct {
	origin        string
	service       UpdateService
	installing    atomic.Bool
	restartFailed atomic.Bool
}

func (i *updateInstaller) install(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != i.origin {
		http.Error(w, "Invalid update origin", http.StatusForbidden)
		return
	}
	var input struct {
		Version string `json:"version"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128))
	decoder.DisallowUnknownFields()
	if r.Header.Get(contentTypeHeader) != "application/json" || decoder.Decode(&input) != nil ||
		input.Version == "" || !errors.Is(decoder.Decode(new(json.RawMessage)), io.EOF) {
		http.Error(w, "Invalid update request", http.StatusBadRequest)
		return
	}
	if !i.installing.CompareAndSwap(false, true) {
		http.Error(w, "Update in progress", http.StatusConflict)
		return
	}
	i.restartFailed.Store(false)
	err := i.service.Stage(r.Context(), input.Version)
	if err != nil {
		i.installing.Store(false)
		if errors.Is(err, updater.ErrChanged) {
			http.Error(w, "Selected update is unavailable", http.StatusConflict)
		} else {
			slog.Warn("update staging failed", "error", err)
			http.Error(w, "Update staging failed", http.StatusBadGateway)
		}
		return
	}
	w.WriteHeader(http.StatusAccepted)
	if err := http.NewResponseController(w).Flush(); err != nil {
		slog.Debug("could not flush update response", "error", err)
	}

	// Wails closes the HTTP server during shutdown. Let this request return
	// before the restart waits for the main thread.
	go func() {
		if err := i.service.Restart(context.WithoutCancel(r.Context())); err != nil {
			slog.Warn("update restart failed", "error", err)
			i.restartFailed.Store(true)
			i.installing.Store(false)
		}
	}()
}

func writeUpdateStatus(w http.ResponseWriter, value any) {
	w.Header().Set(contentTypeHeader, "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Debug("could not send update status", "error", err)
	}
}

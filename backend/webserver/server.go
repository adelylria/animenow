// Package webserver serves the desktop UI and its HTTP API on loopback.
package webserver

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/adelylria/animenow/backend/db"
	"github.com/adelylria/animenow/backend/library"
	"github.com/adelylria/animenow/backend/preferences"
	"github.com/adelylria/animenow/backend/webserver/api"
)

type Server struct {
	URL        string
	http       *http.Server
	cancel     context.CancelFunc
	saveCounts func() error
	prefetch   func()
	database   *db.Service
	closing    sync.Once
	closeErr   error
}

func Start(assets fs.FS, openURL func(string) error, updates api.UpdateService) (*Server, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	host := listener.Addr().String()
	ctx, cancel := context.WithCancel(context.Background())
	server := &Server{URL: "http://" + host, cancel: cancel}
	routes := api.New(http.DefaultClient)
	server.prefetch = func() { routes.PrefetchHome(ctx) }
	if cacheDir, err := os.UserCacheDir(); err == nil {
		counts := filepath.Join(cacheDir, "animenow")
		routes.RestoreCaches(counts)
		server.saveCounts = func() error { return routes.SaveCaches(counts) }
	}
	configPath := ""
	if dir, err := os.UserConfigDir(); err == nil {
		configDir := filepath.Join(dir, "animenow")
		configPath = filepath.Join(configDir, "preferences.json")
		server.database, _ = db.Open(filepath.Join(configDir, "animenow.sqlite3"))
	}
	mux := http.NewServeMux()
	registerAssets(mux, assets)
	routes.Register(mux, preferences.Open(configPath), openURL)
	api.RegisterLibrary(mux, library.New(server.database))
	if updates != nil {
		api.RegisterUpdates(mux, server.URL, updates)
	}
	server.http = &http.Server{
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       30 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
		Handler:           localRequests(mux, host, server.URL),
	}
	go func() { _ = server.http.Serve(listener) }()
	return server, nil
}

// PrefetchHome starts reading what Inicio opens with while the window loads.
// The reads stop when the server closes.
func (s *Server) PrefetchHome() {
	s.prefetch()
}

// Close stops the server and keeps the counts for the next session. Only the
// first call does so; later calls report its result.
func (s *Server) Close() error {
	s.closing.Do(func() { s.closeErr = s.close() })
	return s.closeErr
}

func (s *Server) close() error {
	s.cancel()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err := s.http.Shutdown(ctx)
	if err != nil {
		err = s.http.Close()
	}
	if s.database != nil {
		err = errors.Join(err, s.database.Close())
	}
	if s.saveCounts != nil {
		err = errors.Join(err, s.saveCounts())
	}
	return err
}

// Package api serves animenow's local HTTP endpoints.
package api

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"

	"github.com/adelylria/animenow/backend/directory"
	"github.com/adelylria/animenow/backend/episodeindex"
	"github.com/adelylria/animenow/backend/playback"
	"github.com/adelylria/animenow/backend/playback/availability"
	"github.com/adelylria/animenow/backend/preferences"
	"github.com/adelylria/animenow/backend/providerhttp"
)

const contentTypeHeader = "Content-Type"

type Routes struct {
	directory    *directory.Service
	playback     *playback.Service
	index        *episodeindex.Service
	Availability *availability.Service
}

func New(httpClient *http.Client) *Routes {
	// All services share the provider cache and request queues.
	client := providerhttp.New(httpClient)
	catalogService := directory.New(client)
	playbackService := playback.New(client, catalogService.Anime)
	return &Routes{
		directory:    catalogService,
		playback:     playbackService,
		index:        episodeindex.New(client, catalogService.Anime),
		Availability: playbackService.AvailabilityScanner(),
	}
}

// The files in the user's cache folder that keep counts between sessions.
const (
	availabilityFile = "episode-counts-v2.json"
	publishedFile    = "published-counts-v1.json"
)

// RestoreCaches reads the counts SaveCaches kept in dir. It runs before the
// server accepts requests.
func (r *Routes) RestoreCaches(dir string) {
	r.Availability.RestoreAvailability(filepath.Join(dir, availabilityFile))
	r.index.RestoreCounts(filepath.Join(dir, publishedFile))
}

// SaveCaches keeps the counts in dir for the next session.
func (r *Routes) SaveCaches(dir string) error {
	return errors.Join(
		r.Availability.SaveAvailability(filepath.Join(dir, availabilityFile)),
		r.index.SaveCounts(filepath.Join(dir, publishedFile)),
	)
}

// PrefetchHome starts reading the lists Inicio opens with, so the window finds
// them ready. The reads stop with ctx.
func (r *Routes) PrefetchHome(ctx context.Context) {
	go func() { _, _ = r.directory.Programming(ctx) }()
	go func() { _, _ = r.directory.Popular(ctx) }()
}

func (r *Routes) Register(mux *http.ServeMux, settings *preferences.Store, openURL func(string) error) {
	registerCatalog(mux, r.directory, r.index.Remembered)
	registerPlayback(mux, r.playback, openURL)
	registerPublished(mux, r.index)
	scanner := r.Availability
	mux.HandleFunc("GET /api/catalog/availability", catalogAvailability(scanner.Availability, scanner.AutoAvailability))
	mux.HandleFunc("GET /api/", http.NotFound)
	registerPreferences(mux, settings)
}

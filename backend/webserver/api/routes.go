// Package api serves animenow's local HTTP endpoints.
package api

import (
	"net/http"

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

func (r *Routes) Register(mux *http.ServeMux, settings *preferences.Store, openURL func(string) error) {
	registerCatalog(mux, r.directory)
	registerPlayback(mux, r.playback, openURL)
	registerPublished(mux, r.index)
	scanner := r.Availability
	mux.HandleFunc("GET /api/catalog/availability", catalogAvailability(scanner.Availability, scanner.AutoAvailability))
	mux.HandleFunc("GET /api/", http.NotFound)
	registerPreferences(mux, settings)
}

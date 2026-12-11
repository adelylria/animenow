package api

import (
	"maps"
	"net/http"
	"testing"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/preferences"
)

func testAPIMux(client *http.Client, openURL func(string) error) *http.ServeMux {
	return routesMux(New(client), openURL)
}

// routesMux serves routes that a test keeps, for example to save their caches.
func routesMux(routes *Routes, openURL func(string) error) *http.ServeMux {
	mux := http.NewServeMux()
	routes.Register(mux, preferences.Open(""), openURL)
	return mux
}

func TestPrefetchHomeReadsInicioBeforeTheWindowAsks(t *testing.T) {
	client, calls := fixtureClient(t, map[string]string{
		"GET jkanime.net/":        `<div class="tab-pane" id="animes"></div>`,
		"GET jkanime.net/ranking": rankingPage,
	})
	routes := New(client)
	routes.PrefetchHome(t.Context())
	want := map[string]int{"GET jkanime.net/": 1, "GET jkanime.net/ranking": 1}
	deadline := time.Now().Add(5 * time.Second)
	for !maps.Equal(calls(), want) {
		if time.Now().After(deadline) {
			t.Fatalf("the prefetch read %v", calls())
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Inicio then finds both lists without asking JKAnime again.
	mux := routesMux(routes, nil)
	var programming catalog.Programming
	readPublishedTestJSON(t, mux, "/api/programacion", &programming)
	var popular catalog.Ranking
	readPublishedTestJSON(t, mux, "/api/populares", &popular)
	if got := calls(); !maps.Equal(got, want) || len(popular.Entries) != 1 {
		t.Errorf("Inicio read %v and got %+v", got, popular)
	}
}

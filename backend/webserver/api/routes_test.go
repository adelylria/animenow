package api

import (
	"net/http"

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

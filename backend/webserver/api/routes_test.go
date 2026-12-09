package api

import (
	"net/http"

	"github.com/adelylria/animenow/backend/preferences"
)

func testAPIMux(client *http.Client, openURL func(string) error) *http.ServeMux {
	mux := http.NewServeMux()
	New(client).Register(mux, preferences.Open(""), openURL)
	return mux
}

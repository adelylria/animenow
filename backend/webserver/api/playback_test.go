package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenOfficialEpisode(t *testing.T) {
	const origin = "http://127.0.0.1:12345"
	const official = "https://www.3cat.cat/3cat/capitol-1-bulma-i-son-goku/video/3929971/"
	for _, tc := range []struct {
		url, origin string
		status      int
	}{
		{official, origin, 204},
		{official, "https://www.3cat.cat", 403},
		{"https://www.3cat.cat/3cat/", origin, 400},
		{"https://www.youtube.com/watch?v=Otb12UI2HXQ&list=other", origin, 400},
		{"https://www.youtube.com.example.org/watch?v=Otb12UI2HXQ", origin, 400},
	} {
		var opened string
		mux := testAPIMux(nil, func(address string) error { opened = address; return nil })
		req := httptest.NewRequest(http.MethodPost, origin+"/api/playback/open", strings.NewReader(`{"url":"`+tc.url+`"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", tc.origin)
		r := httptest.NewRecorder()
		mux.ServeHTTP(r, req)
		if r.Code != tc.status || (r.Code == 204) != (opened == official) {
			t.Fatalf("open %s with origin %s: status %d, opened %q", tc.url, tc.origin, r.Code, opened)
		}
	}
}

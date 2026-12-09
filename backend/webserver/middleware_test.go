package webserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWorkerActivationHostRejectsApplicationRoutes(t *testing.T) {
	const origin = "http://127.0.0.1:12345"
	handler := localRequests(http.NotFoundHandler(), "127.0.0.1:12345", origin)
	for _, path := range []string{"/activar?url=https://example.com", "/", "/api/catalog", "/sw.js", "/video-init.html", "/video-init.js"} {
		r := httptest.NewRecorder()
		handler.ServeHTTP(r, httptest.NewRequest("GET", "http://localhost:12345"+path, nil))
		if strings.HasPrefix(path, "/activar?") {
			if r.Code != http.StatusOK || r.Header().Get("Refresh") != "1; url="+origin+"/video-init.html?ready=1" {
				t.Fatal("handoff must return to the fixed worker bootstrap page", r.Code, r.Header())
			}
		} else if r.Code != http.StatusForbidden {
			t.Errorf("activation host served %s, status %d", path, r.Code)
		}
	}
}

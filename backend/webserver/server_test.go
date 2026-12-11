package webserver

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/preferences"
	"github.com/adelylria/animenow/backend/webserver/api"
)

func TestStartServesCatalogIndependentlyOfPersonalLibrary(t *testing.T) {
	profile := t.TempDir()
	t.Setenv("AppData", profile)
	t.Setenv("LOCALAPPDATA", profile)
	t.Setenv("XDG_CACHE_HOME", profile)
	t.Setenv("HOME", profile)
	t.Setenv("XDG_CONFIG_HOME", profile)
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(config, "animenow")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	previous := filepath.Join(dir, "biblioteca.json")
	const userData = "pre-existing library from another version"
	if err := os.WriteFile(previous, []byte(userData), 0600); err != nil {
		t.Fatal(err)
	}
	const savedPreferences = `{"locale":"ca"}`
	if err := os.WriteFile(filepath.Join(dir, "preferences.json"), []byte(savedPreferences), 0600); err != nil {
		t.Fatal(err)
	}
	server, err := Start(fstest.MapFS{"index.html": {Data: []byte("animenow")}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// The app closes the server from its shutdown task and after Run.
		for range 2 {
			if err := server.Close(); err != nil {
				t.Error(err)
			}
		}
	})
	address, err := url.Parse(server.URL)
	if err != nil || address.Hostname() != "127.0.0.1" || address.Port() == "" {
		t.Fatalf("unexpected server address %q", server.URL)
	}
	checkRunningRoute(t, server.URL+"/", "animenow")
	checkRunningRoute(t, server.URL+"/api/preferences", savedPreferences+"\n")
	data, err := os.ReadFile(previous)
	if err != nil || string(data) != userData {
		t.Fatal("catalog startup changed the personal library", err)
	}
}

func checkRunningRoute(t *testing.T, address, wantBody string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusOK || string(body) != wantBody {
		t.Fatalf("%s returned %d %q (%v), want 200 %q", address, res.StatusCode, body, err, wantBody)
	}
}

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestReadOnlyLocalRoutes(t *testing.T) {
	const host = "127.0.0.1:12345"
	const origin = "http://" + host
	calls := 0
	client := &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.Host != "kitsu.app" || req.URL.Query().Get("filter[text]") != "cowboy" {
			t.Errorf("unexpected upstream %v", req.URL)
		}
		const body = `{"data":[{"type":"anime","id":"1","attributes":{"canonicalTitle":"Cowboy Bebop"}}],"meta":{"count":1}}`
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	})}
	mux := http.NewServeMux()
	registerAssets(mux, fstest.MapFS{
		"index.html":    {Data: []byte("<html>animenow</html>")},
		"assets/app.js": {Data: []byte("// app")},
	})
	api.New(client).Register(mux, preferences.Open(""), nil)
	handler := localRequests(mux, host, origin)
	for _, tc := range []struct {
		method, path, host, origin string
		want                       int
	}{
		{"GET", "/", host, "", 200},
		{"GET", "/assets/app.js", host, "", 200},
		{"GET", "/api/catalog?q=Cowboy", host, origin, 200},
		{"HEAD", "/api/catalog?q=Cowboy", host, origin, 200},
		{"GET", "/api/catalog?page=-1", host, origin, 400},
		{"GET", "/api/anime/undefined", host, origin, 400},
		{"GET", "/api/library", host, "", 404},
		{"POST", "/api/catalog", host, origin, 405},
		{"POST", "/api/manual", host, origin, 405},
		{"GET", "/api/catalog", "example.org", "", 403},
		{"GET", "/api/catalog", host, "https://example.org", 403},
		{"PUT", "/api/preferences", host, "https://example.org", 403},
	} {
		var body io.Reader
		if tc.method == http.MethodPut {
			body = strings.NewReader(`{"locale":"ca"}`)
		}
		req := httptest.NewRequest(tc.method, origin+tc.path, body)
		req.Host = tc.host
		req.Header.Set("Origin", tc.origin)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != tc.want {
			t.Errorf("%s %s host %q origin %q: status %d, want %d", tc.method, tc.path, tc.host, tc.origin, res.Code, tc.want)
		}
		checkLocalResponse(t, req, res)
	}
	if calls != 1 {
		t.Errorf("got %d upstream requests for a search followed by a cached HEAD, want 1", calls)
	}
}

func checkLocalResponse(t *testing.T, req *http.Request, res *httptest.ResponseRecorder) {
	t.Helper()
	if req.URL.Path == "/assets/app.js" && !strings.Contains(res.Header().Get(contentTypeHeader), "javascript") {
		t.Error("packaged JavaScript has incorrect MIME type")
	}
	if req.Method == http.MethodHead && res.Body.Len() != 0 {
		t.Error("HEAD returned catalog content")
	}
	if req.Method == http.MethodGet && req.URL.RequestURI() == "/api/catalog?q=Cowboy" {
		var page catalog.CatalogPage
		if err := json.Unmarshal(res.Body.Bytes(), &page); err != nil || len(page.Entries) != 1 || page.Entries[0].ID != "1" {
			t.Fatalf("catalog page: %+v, error %v", page, err)
		}
	}
}

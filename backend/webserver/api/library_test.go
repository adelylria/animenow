package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/db"
	"github.com/adelylria/animenow/backend/library"
)

const libraryTestOrigin = "http://127.0.0.1:12345"

func libraryMux(t *testing.T) *http.ServeMux {
	t.Helper()
	database, err := db.Open(filepath.Join(t.TempDir(), "library.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Error(err)
		}
	})
	mux := http.NewServeMux()
	RegisterLibrary(mux, library.New(database))
	return mux
}

func snapshot(series string) string {
	return `"series":"` + series + `","anime":"7442","slug":"shingeki-no-kyojin","title":"Shingeki no Kyojin","cover":"https://media.kitsu.app/anime/7442.jpg"`
}

func checkLibraryJSON(t *testing.T, handler http.Handler, path, want string) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, libraryTestOrigin+path, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Body.String() != want+"\n" {
		t.Fatalf("GET %s returned %d %q, want 200 %s", path, response.Code, response.Body, want)
	}
}

func sendLibraryChange(t *testing.T, handler http.Handler, path, body string, status int) {
	t.Helper()
	request := httptest.NewRequest(http.MethodPut, libraryTestOrigin+libraryPath+path, strings.NewReader(body))
	request.Header.Set("Origin", libraryTestOrigin)
	request.Header.Set(contentTypeHeader, "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != status || status == http.StatusNoContent && response.Body.Len() != 0 {
		t.Fatalf("PUT %s %s returned %d %q, want %d", path, body, response.Code, response.Body, status)
	}
}

func TestLibraryRoutesKeepExactPublishedEpisodeKeys(t *testing.T) {
	mux := libraryMux(t)
	watched := libraryPath + "/watched"
	checkLibraryJSON(t, mux, watched+"?series=42&episodes=2.50,2.5", `{"watched":[],"saved":false}`)
	set := `{` + snapshot("42") + `,"episode":"2.50","watched":true}`
	sendLibraryChange(t, mux, "/watched", set, http.StatusNoContent)
	sendLibraryChange(t, mux, "/watched", set, http.StatusNoContent)
	checkLibraryJSON(t, mux, watched+"?series=42&episodes=1,2.50,2.5", `{"watched":["2.50"],"saved":true}`)
	checkLibraryJSON(t, mux, watched+"?series=43&episodes=2.50,2.5", `{"watched":[],"saved":false}`)
	sendLibraryChange(t, mux, "/watched", `{`+snapshot("42")+`,"episode":"2.50","watched":false}`, http.StatusNoContent)
	checkLibraryJSON(t, mux, watched+"?series=42&episodes=2.50,2.5", `{"watched":[],"saved":true}`)

	sendLibraryChange(t, mux, "/watched", `{`+snapshot("3cat:75816")+`,"episode":"1","watched":true}`, http.StatusNoContent)
	checkLibraryJSON(t, mux, watched+"?series=3cat%3A75816&episodes=1,2", `{"watched":["1"],"saved":true}`)
	checkLibraryJSON(t, mux, watched+"?series=75816&episodes=1", `{"watched":[],"saved":false}`)
}

func TestLibraryRoutesTrackPositionsFollowsAndDismissals(t *testing.T) {
	mux := libraryMux(t)
	sendLibraryChange(t, mux, "/position", `{`+snapshot("42")+`,"episode":"3","seconds":125.5,"duration":1420}`, http.StatusNoContent)
	checkLibraryJSON(t, mux, libraryPath+"/position?series=42&episode=3", `{"seconds":125.5,"duration":1420}`)
	checkLibraryJSON(t, mux, libraryPath+"/position?series=42&episode=4", `{"seconds":0,"duration":0}`)
	sendLibraryChange(t, mux, "/following", `{`+snapshot("3cat:75816")+`,"following":true}`, http.StatusNoContent)

	request := httptest.NewRequest(http.MethodGet, libraryTestOrigin+libraryPath, nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	var listing struct {
		Entries []library.Entry `json:"entries"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &listing); err != nil || response.Code != http.StatusOK || len(listing.Entries) != 2 {
		t.Fatalf("library returned %d %s (%v)", response.Code, response.Body, err)
	}
	for _, entry := range listing.Entries {
		switch entry.Series.Series {
		case "42":
			if !entry.Continue || entry.Following || entry.Resume == nil || entry.Resume.Episode != "3" || entry.Anime != "7442" {
				t.Errorf("series in progress = %+v", entry)
			}
		case "3cat:75816":
			if entry.Continue || !entry.Following || entry.Slug != "shingeki-no-kyojin" {
				t.Errorf("followed series = %+v", entry)
			}
		default:
			t.Errorf("unexpected entry %+v", entry)
		}
	}
	sendLibraryChange(t, mux, "/dismissed", `{"series":"42"}`, http.StatusNoContent)
	sendLibraryChange(t, mux, "/dismissed", `{"series":"43"}`, http.StatusNotFound)
	sendLibraryChange(t, mux, "/series", `{`+snapshot("44")+`}`, http.StatusNoContent)
	checkLibraryJSON(t, mux, libraryPath+"/watched?series=44&episodes=1", `{"watched":[],"saved":true}`)
}

func TestLibraryRoutesRejectInvalidQueries(t *testing.T) {
	mux := libraryMux(t)
	for _, path := range []string{
		"/watched?series=jk:42&episodes=1",
		"/watched?series=3cat:075816&episodes=1",
		"/watched?series=042&episodes=1",
		"/watched?series=42&episodes=1,,2",
		"/watched?series=42&episodes=1.0001",
		"/watched?series=42&episodes=" + strings.Repeat("1,", library.MaxEpisodes) + "2",
		"/position?series=42&episode=01",
		"/position?series=jk:42&episode=1",
	} {
		request := httptest.NewRequest(http.MethodGet, libraryTestOrigin+libraryPath+path, nil)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), `"errorCa"`) {
			t.Errorf("GET %s returned %d %s, want 400", path, response.Code, response.Body)
		}
	}
}

func TestLibraryRoutesRejectInvalidUpdates(t *testing.T) {
	mux := libraryMux(t)
	for path, body := range map[string][]string{
		"/watched": {
			`{` + snapshot("42") + `,"episode":"1"}`,
			`{` + snapshot("42") + `,"episode":"1","watched":null}`,
			`{` + snapshot("42") + `,"episode":"1","watched":true}{}`,
			`{` + snapshot("jk:42") + `,"episode":"1","watched":true}`,
			`{` + snapshot("42") + `,"episode":"01","watched":true}`,
			`{"series":"42","episode":"1","watched":true}`,
			`{` + snapshot("42") + `,"episode":"1","watched":true,"extra":1}`,
			`{` + snapshot("42") + `,"episode":"1","watched":true}` + strings.Repeat(" ", maxLibraryRequest),
		},
		"/position": {
			`{` + snapshot("42") + `,"episode":"1","seconds":30,"duration":20}`,
			`{` + snapshot("42") + `,"episode":"1","seconds":-1,"duration":20}`,
		},
		"/following": {`{` + snapshot("42") + `}`},
		"/dismissed": {`{"series":"jk:42"}`, `{}`},
	} {
		for _, invalid := range body {
			sendLibraryChange(t, mux, path, invalid, http.StatusBadRequest)
		}
	}
}

func TestLibraryRoutesRequireSameOriginJSONAndAvailableDatabase(t *testing.T) {
	valid := `{` + snapshot("42") + `,"episode":"1","watched":true}`
	mux := http.NewServeMux()
	RegisterLibrary(mux, library.New(nil))
	for _, tc := range []struct {
		origin, media string
		status        int
	}{
		{"", "application/json", http.StatusForbidden},
		{"https://outside.example", "application/json", http.StatusForbidden},
		{libraryTestOrigin, "text/plain", http.StatusUnsupportedMediaType},
		{libraryTestOrigin, "application/json", http.StatusServiceUnavailable},
	} {
		request := httptest.NewRequest(http.MethodPut, libraryTestOrigin+libraryPath+"/watched", strings.NewReader(valid))
		request.Header.Set("Origin", tc.origin)
		request.Header.Set(contentTypeHeader, tc.media)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != tc.status {
			t.Errorf("PUT with origin %q and type %q returned %d, want %d", tc.origin, tc.media, response.Code, tc.status)
		}
	}
	for _, path := range []string{"", "/watched?series=42&episodes=1.50", "/position?series=42&episode=1"} {
		request := httptest.NewRequest(http.MethodGet, libraryTestOrigin+libraryPath+path, nil)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != http.StatusServiceUnavailable {
			t.Errorf("GET %s without a database returned %d, want 503", path, response.Code)
		}
	}
}

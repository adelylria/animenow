package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/db"
)

const historyTestOrigin = "http://127.0.0.1:12345"

func TestHistoryRoutesKeepExactPublishedEpisodeKeys(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "history.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := database.SetWatched(t.Context(), "jk:43", "2.5", true); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	RegisterHistory(mux, database)

	checkHistoryJSON(t, mux, "?series=42&episodes=2.50,2.5", `{"watched":[]}`)
	set := `{"series":"42","episode":"2.50","watched":true}`
	checkHistoryUpdate(t, mux, set, http.StatusNoContent)
	checkHistoryUpdate(t, mux, set, http.StatusNoContent)
	checkHistoryJSON(t, mux, "?series=42&episodes=1,2.50,2.5", `{"watched":["2.50"]}`)
	checkHistoryJSON(t, mux, "?series=43&episodes=2.50,2.5", `{"watched":["2.5"]}`)
	checkHistoryUpdate(t, mux, `{"series":"42","episode":"2.50","watched":false}`, http.StatusNoContent)
	checkHistoryJSON(t, mux, "?series=42&episodes=2.50,2.5", `{"watched":[]}`)

	checkHistoryUpdate(t, mux, `{"series":"3cat:75816","episode":"1","watched":true}`, http.StatusNoContent)
	checkHistoryJSON(t, mux, "?series=3cat%3A75816&episodes=1,2", `{"watched":["1"]}`)
	checkHistoryJSON(t, mux, "?series=75816&episodes=1", `{"watched":[]}`)
}

func checkHistoryJSON(t *testing.T, handler http.Handler, query, want string) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, historyTestOrigin+watchedPath+query, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Body.String() != want+"\n" {
		t.Fatalf("history %s returned %d %q, want 200 %s", query, response.Code, response.Body, want)
	}
}

func checkHistoryUpdate(t *testing.T, handler http.Handler, body string, status int) {
	t.Helper()
	request := httptest.NewRequest(http.MethodPut, historyTestOrigin+watchedPath, strings.NewReader(body))
	request.Header.Set("Origin", historyTestOrigin)
	request.Header.Set(contentTypeHeader, "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != status || status == http.StatusNoContent && response.Body.Len() != 0 {
		t.Fatalf("history update returned %d %q, want %d", response.Code, response.Body, status)
	}
}

func TestHistoryRoutesRejectInvalidQueries(t *testing.T) {
	mux := http.NewServeMux()
	RegisterHistory(mux, nil)
	for _, query := range []string{
		"?series=jk:42&episodes=1",
		"?series=3cat:075816&episodes=1",
		"?series=042&episodes=1",
		"?series=42&episodes=1,,2",
		"?series=42&episodes=1.0001",
		"?series=42&episodes=" + strings.Repeat("1,", maxWatchedBatch) + "2",
	} {
		request := httptest.NewRequest(http.MethodGet, historyTestOrigin+watchedPath+query, nil)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest {
			t.Errorf("history %s returned %d, want 400", query, response.Code)
		}
	}
}

func TestHistoryRoutesRejectInvalidUpdates(t *testing.T) {
	mux := http.NewServeMux()
	RegisterHistory(mux, nil)
	for _, body := range []string{
		`{"series":"42","episode":"1"}`,
		`{"series":"42","episode":"1","watched":null}`,
		`{"series":"42","episode":"1","watched":true}{}`,
		`{"series":"jk:42","episode":"1","watched":true}`,
		`{"series":"42","episode":"01","watched":true}`,
		`{"series":"42","episode":"1","watched":true}` + strings.Repeat(" ", 1024),
	} {
		checkHistoryUpdate(t, mux, body, http.StatusBadRequest)
	}
}

func TestHistoryRoutesRequireSameOriginJSONAndAvailableDatabase(t *testing.T) {
	const valid = `{"series":"42","episode":"1","watched":true}`
	mux := http.NewServeMux()
	RegisterHistory(mux, nil)
	for _, tc := range []struct {
		origin, media string
		status        int
	}{
		{"", "application/json", http.StatusForbidden},
		{"https://outside.example", "application/json", http.StatusForbidden},
		{historyTestOrigin, "text/plain", http.StatusUnsupportedMediaType},
		{historyTestOrigin, "application/json", http.StatusServiceUnavailable},
	} {
		request := httptest.NewRequest(http.MethodPut, historyTestOrigin+watchedPath, strings.NewReader(valid))
		request.Header.Set("Origin", tc.origin)
		request.Header.Set(contentTypeHeader, tc.media)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != tc.status {
			t.Errorf("history PUT with origin %q and type %q returned %d, want %d", tc.origin, tc.media, response.Code, tc.status)
		}
	}
	request := httptest.NewRequest(http.MethodGet, historyTestOrigin+watchedPath+"?series=42&episodes=1.50", nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Errorf("history GET without a database returned %d, want 503", response.Code)
	}
}

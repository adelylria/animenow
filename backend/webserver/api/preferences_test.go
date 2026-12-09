package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/preferences"
)

func TestPreferencesPersistAcrossServers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "animenow", "preferences.json")
	handler := func() http.Handler {
		mux := http.NewServeMux()
		registerPreferences(mux, preferences.Open(path))
		return mux
	}

	first := handler()
	assertPreference(t, first, http.MethodGet, "", http.StatusOK, preferences.Spanish)
	assertPreference(t, first, http.MethodPut, `{"locale":"fr"}`, http.StatusBadRequest, "")
	assertPreference(t, first, http.MethodPut, `{"locale":"ca"}{}`, http.StatusBadRequest, "")
	assertPreference(t, first, http.MethodPut, `{"locale":"ca"}`, http.StatusOK, preferences.Catalan)
	second := handler()
	assertPreference(t, second, http.MethodGet, "", http.StatusOK, preferences.Catalan)
	assertPreference(t, second, http.MethodPut, `{"locale":"es"}`, http.StatusOK, preferences.Spanish)
	assertPreference(t, handler(), http.MethodGet, "", http.StatusOK, preferences.Spanish)
}

func assertPreference(t *testing.T, handler http.Handler, method, body string, status int, lang preferences.Locale) {
	t.Helper()
	req := httptest.NewRequest(method, "http://127.0.0.1:12345/api/preferences", strings.NewReader(body))
	reply := httptest.NewRecorder()
	handler.ServeHTTP(reply, req)
	if reply.Code != status {
		t.Fatalf("%s returned %d, want %d", method, reply.Code, status)
	}
	if lang != "" {
		data, err := preferences.Decode(reply.Body)
		if err != nil || data.Locale != lang {
			t.Fatalf("%s returned %+v, %v, want %s", method, data, err, lang)
		}
	}
}

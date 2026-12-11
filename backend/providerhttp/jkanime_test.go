package providerhttp

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestJKFormsRejectInputBeforeRequesting(t *testing.T) {
	var calls int
	client := withTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return httpResult(200, "[]"), nil
	})
	const series, id, token = "https://jkanime.net/una-serie/", "42", "token"
	var dest []any
	checks := []struct {
		name string
		err  error
	}{
		{"page", client.JKChapterIndex(t.Context(), series, id, token, 0, &dest)},
		{"number", client.JKChapterSearch(t.Context(), series, id, token, "1/2", &dest)},
		{"address", client.JKChapterIndex(t.Context(), "https://example.org/una-serie/", id, token, 1, &dest)},
		{"id", client.JKChapterSearch(t.Context(), series, "0", token, "1", &dest)},
		{"token", client.JKCharacters(t.Context(), series, id, "", &dest)},
		{"long token", client.JKCharacters(t.Context(), series, id, strings.Repeat("x", 257), &dest)},
	}
	for _, check := range checks {
		if !errors.Is(check.err, ErrInvalidInput) {
			t.Errorf("%s: err=%v", check.name, check.err)
		}
	}
	if calls != 0 {
		t.Fatalf("invalid forms reached the transport %d times", calls)
	}
}

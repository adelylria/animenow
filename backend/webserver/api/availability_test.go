package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/playback/availability"
)

func TestCatalogAvailabilityKeepsSuccessfulNeighbour(t *testing.T) {
	handler := catalogAvailability(func(_ context.Context, id string, more bool) (availability.Availability, error) {
		if id == "2" {
			return availability.Availability{}, catalog.ErrUnavailable
		}
		if more {
			return availability.Availability{Count: 6, Status: "complete"}, nil
		}
		return availability.Availability{Count: 3, Status: "partial"}, nil
	}, nil)
	for _, tc := range []struct {
		query string
		want  map[string]availability.Availability
	}{
		{"ids=1,2", map[string]availability.Availability{"1": {Count: 3, Status: "partial"}, "2": {Status: "unknown"}}},
		{"ids=1&more=1", map[string]availability.Availability{"1": {Count: 6, Status: "complete"}}},
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/catalog/availability?"+tc.query, nil))
		var rows map[string]availability.Availability
		if err := json.Unmarshal(response.Body.Bytes(), &rows); err != nil || len(rows) != len(tc.want) {
			t.Fatalf("unexpected response %s", response.Body)
		}
		for id, want := range tc.want {
			if rows[id] != want {
				t.Errorf("series %s: got %+v, want %+v", id, rows[id], want)
			}
		}
	}
}

func TestCatalogAvailabilityRejectsInvalidBatches(t *testing.T) {
	handler := catalogAvailability(nil, nil)
	for _, query := range []string{"ids=", "ids=1,2,3", "ids=1,1", "ids=1,jk:serie", "ids=1,2&more=1", "ids=1&more=no", "ids=1&auto=no", "ids=1&more=1&auto=1"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/catalog/availability?"+query, nil))
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s returned %d", query, response.Code)
		}
	}
}

func TestAutoAvailabilityDeduplicatesTheBatch(t *testing.T) {
	calls := 0
	published := 8
	want := availability.AutoAvailability{Availability: availability.Availability{Count: 4, Status: "partial"}, RetryAfterMs: 2000, PublishedTotal: &published}
	handler := catalogAvailability(nil, func(_ context.Context, id string) (availability.AutoAvailability, error) {
		calls++
		if id != "12" {
			t.Errorf("unexpected ID %q", id)
		}
		return want, nil
	})
	r := httptest.NewRecorder()
	handler.ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/catalog/availability?auto=1&ids=12,12", nil))
	var rows map[string]availability.AutoAvailability
	if err := json.Unmarshal(r.Body.Bytes(), &rows); err != nil || len(rows) != 1 || calls != 1 {
		t.Fatalf("unexpected batch result %s, lookups %d", r.Body, calls)
	}
	got := rows["12"]
	if got.Availability != want.Availability || got.RetryAfterMs != want.RetryAfterMs || got.PublishedTotal == nil || *got.PublishedTotal != published {
		t.Fatalf("unexpected availability response %s", r.Body)
	}
}

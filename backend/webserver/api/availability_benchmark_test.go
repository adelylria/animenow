package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/adelylria/animenow/backend/playback/availability"
)

// Inject a fixed 6 ms series check. The first two cases return the same two
// titles; the last sends the same ID twice through the real automatic handler.
func BenchmarkAvailabilityBatch(b *testing.B) {
	for _, workload := range []struct {
		name string
		ids  []string
	}{
		{"SerialRequests", []string{"1", "2"}},
		{"TwoInOneRequest", []string{"1,2"}},
		{"RepeatedID", []string{"1,1"}},
	} {
		b.Run(workload.name, func(b *testing.B) {
			var checks atomic.Int64
			handler := catalogAvailability(nil, func(context.Context, string) (availability.AutoAvailability, error) {
				checks.Add(1)
				time.Sleep(6 * time.Millisecond)
				return availability.AutoAvailability{Availability: availability.Availability{Count: 1, Status: "complete"}}, nil
			})
			for b.Loop() {
				for _, ids := range workload.ids {
					req := httptest.NewRequest(http.MethodGet, "/api/catalog/availability?auto=1&ids="+ids, nil)
					rec := httptest.NewRecorder()
					handler.ServeHTTP(rec, req)
					if rec.Code != http.StatusOK {
						b.Fatalf("request for %s: %d %s", ids, rec.Code, rec.Body)
					}
				}
			}
			b.ReportMetric(float64(checks.Load())/float64(b.N), "series_checks/op")
			b.ReportMetric(float64(len(workload.ids)), "requests/op")
		})
	}
}

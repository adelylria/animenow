package playback

import (
	"context"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/playback/availability"
	"github.com/adelylria/animenow/backend/providerhttp"
)

// Each cold title has one episode and one working copy. A provider call waits
// 3 ms both when listing its page and when resolving its copy, without I/O.
func benchmarkAvailabilityService(calls *atomic.Int64) *availability.Service {
	call := func() {
		calls.Add(1)
		time.Sleep(3 * time.Millisecond)
	}
	return testAvailability(provider{
		id: "fansubscat",
		list: func(context.Context, *providerhttp.Client, catalog.Anime, string) (editions.ListPage, error) {
			call()
			return editions.ListPage{Editions: []editions.Edition{testEdition("1", "copy")}}, nil
		},
		resolve: func(_ context.Context, _ *providerhttp.Client, _ catalog.Anime, number, id string) (editions.Edition, error) {
			call()
			return testEdition(number, id), nil
		},
	})
}

type availabilityWorkload struct {
	name    string
	warm    bool
	readers int
}

func BenchmarkAvailability(b *testing.B) {
	for _, workload := range []availabilityWorkload{
		{"Cold", false, 1},
		{"Cached", true, 1},
		{"ColdSharedByEight", false, 8},
	} {
		b.Run(workload.name, workload.run)
	}
}

func (workload availabilityWorkload) run(b *testing.B) {
	var calls atomic.Int64
	s := benchmarkAvailabilityService(&calls)
	ctx := b.Context()
	check := func(id string) {
		row, err := s.AutoAvailability(ctx, id)
		if err != nil || row.Availability != (availability.Availability{Count: 1, Status: "complete"}) {
			b.Errorf("availability for %s = %+v, %v", id, row, err)
		}
	}
	if workload.warm {
		check("1")
		calls.Store(0)
	}
	iteration := 0
	for b.Loop() {
		iteration++
		id := "1"
		if !workload.warm {
			id = strconv.Itoa(iteration)
		}
		if workload.readers == 1 {
			check(id)
		} else {
			checkConcurrently(workload.readers, id, check)
		}
	}
	b.ReportMetric(float64(calls.Load())/float64(b.N), "provider_calls/op")
}

func checkConcurrently(readers int, id string, check func(string)) {
	start := make(chan struct{})
	var group sync.WaitGroup
	for range readers {
		group.Go(func() {
			<-start
			check(id)
		})
	}
	close(start)
	group.Wait()
}

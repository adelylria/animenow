package parallel

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"
)

func TestMapRunsEveryLookupAtOnceAndKeepsTheItemsOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		items := []int{3, 1, 2}
		var started sync.WaitGroup
		started.Add(len(items))
		got, err := Map(t.Context(), items, func(_ context.Context, item int) (string, error) {
			started.Done()
			started.Wait() // Returns only once every lookup has started.
			return strconv.Itoa(item * 10), nil
		})
		if err != nil || !slices.Equal(got, []string{"30", "10", "20"}) {
			t.Fatalf("Map = %v (%v)", got, err)
		}
	})
}

func TestMapReturnsTheFirstFailureAndCancelsTheRest(t *testing.T) {
	failure := errors.New("kitsu is down")
	got, err := Map(t.Context(), []string{"fails", "waits"}, func(ctx context.Context, item string) (int, error) {
		if item == "fails" {
			return 0, failure
		}
		<-ctx.Done()
		return 0, ctx.Err()
	})
	if !errors.Is(err, failure) || got != nil {
		t.Fatalf("Map = %v (%v), want the lookup's failure", got, err)
	}
}

func TestMapStopsWhenTheCallerGivesUp(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := Map(ctx, []int{1}, func(context.Context, int) (int, error) { return 1, nil }); !errors.Is(err, context.Canceled) || got != nil {
		t.Fatalf("Map = %v (%v), want the caller's cancellation", got, err)
	}
	if got, err := Map(t.Context(), []int(nil), func(context.Context, int) (int, error) { return 1, nil }); err != nil || len(got) != 0 {
		t.Fatalf("empty Map = %v (%v)", got, err)
	}
}

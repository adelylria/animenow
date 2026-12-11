// Package parallel runs independent lookups at the same time.
package parallel

import (
	"context"
	"sync"
)

// Map calls lookup for every item at once and returns the results in the
// items' order. The first failure cancels the other lookups and is returned.
func Map[T, R any](ctx context.Context, items []T, lookup func(context.Context, T) (R, error)) ([]R, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	results := make([]R, len(items))
	var group sync.WaitGroup
	for i, item := range items {
		group.Go(func() {
			result, err := lookup(ctx, item)
			if err != nil {
				cancel(err)
			}
			results[i] = result
		})
	}
	group.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return results, nil
}

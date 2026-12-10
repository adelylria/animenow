package api

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
)

// scatterGather looks up every key at once. A failed lookup falls back to
// unknown without affecting the rest of the batch.
func scatterGather[T any](ctx context.Context, keys []string, unknown T, lookup func(context.Context, string) (T, error)) (map[string]T, error) {
	rows := make([]T, len(keys))
	var group sync.WaitGroup
	for i, key := range keys {
		group.Go(func() {
			row, err := lookup(ctx, key)
			if err != nil {
				row = unknown
			}
			rows[i] = row
		})
	}
	group.Wait()
	result := make(map[string]T, len(keys))
	for i, key := range keys {
		result[key] = rows[i]
	}
	return result, ctx.Err()
}

// writeJSONError reports an error in both interface languages.
func writeJSONError(w http.ResponseWriter, status int, message, catalan string) {
	w.Header().Set(contentTypeHeader, "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message, "errorCa": catalan})
}

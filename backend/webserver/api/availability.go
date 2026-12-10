package api

import (
	"context"
	"net/http"
	"net/url"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/playback/availability"
)

type availabilityBatch struct {
	ids  []string
	auto bool
	more bool
}

func readAvailabilityQuery(q url.Values) (availabilityBatch, error) {
	ids, err := readCatalogIDs(q)
	batch := availabilityBatch{ids: ids, more: q.Has("more"), auto: q.Has("auto")}
	if err != nil || (batch.auto && q.Get("auto") != "1") {
		return availabilityBatch{}, catalog.ErrInvalidInput
	}
	if batch.more && (len(batch.ids) != 1 || batch.auto || q.Get("more") != "1") {
		return availabilityBatch{}, catalog.ErrInvalidInput
	}
	if len(batch.ids) == 2 && batch.ids[0] == batch.ids[1] {
		if !batch.auto {
			return availabilityBatch{}, catalog.ErrInvalidInput
		}
		batch.ids = batch.ids[:1]
	}
	return batch, nil
}

type manualCount func(context.Context, string, bool) (availability.Availability, error)
type automaticCount func(context.Context, string) (availability.AutoAvailability, error)

func catalogAvailability(manual manualCount, auto automaticCount) http.HandlerFunc {
	return jsonPage(func(r *http.Request, _ int) (any, error) {
		batch, err := readAvailabilityQuery(r.URL.Query())
		if err != nil {
			return nil, err
		}
		lookup := auto
		if !batch.auto {
			lookup = func(ctx context.Context, id string) (availability.AutoAvailability, error) {
				row, err := manual(ctx, id, batch.more)
				return availability.AutoAvailability{Availability: row}, err
			}
		}
		unknown := availability.AutoAvailability{Availability: availability.Availability{Status: availability.AvailabilityUnknown}}
		return scatterGather(r.Context(), batch.ids, unknown, lookup)
	})
}

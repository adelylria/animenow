package availability

import (
	"context"
	"time"
)

// preview yields a quick report before the first window of player checks.
// Missing or incomplete pagination metadata falls back to the normal crawl.
func (scan *availabilityScan) preview(ctx context.Context) bool {
	if !scan.primaryPending || scan.previewed {
		return false
	}
	progress := &scan.sources[0]
	if progress.source.Preview == nil {
		return false
	}
	if time.Now().Before(progress.resume) {
		return true
	}
	total, seriesMissing, err := progress.source.Preview(ctx)
	if err != nil {
		progress.deferRetry(ctx)
		return true
	}
	scan.previewed = true
	progress.backoff = 0
	if seriesMissing {
		progress.seriesMissing = true
		scan.afterPrimary(progress)
		return true
	}
	scan.publishedTotal = total
	if total > 0 {
		scan.expires = time.Now().Add(idleScanTTL)
		return true
	}
	return false
}

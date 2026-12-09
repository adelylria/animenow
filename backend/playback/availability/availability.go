// Package availability counts episodes with verified playback options.
package availability

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
)

type AvailabilityStatus string

const (
	AvailabilityComplete AvailabilityStatus = "complete"
	AvailabilityPartial  AvailabilityStatus = "partial"
	AvailabilityUnknown  AvailabilityStatus = "unknown"
)

// Availability counts distinct episodes with at least one resolved edition.
type Availability struct {
	Count  int                `json:"count"`
	Status AvailabilityStatus `json:"status"`
}

// AutoAvailability reports when an interested client may request another pass.
// Complete counts have no retry delay.
type AutoAvailability struct {
	Availability
	RetryAfterMs   int64 `json:"retryAfterMs,omitempty"`
	PublishedTotal *int  `json:"publishedTotal,omitempty"`
}

// Candidate identifies an edition that can be checked for playback.
type Candidate struct {
	Episode, EditionID string
}

// Page records one source's candidates and whether its index is conclusive.
type Page struct {
	Candidates    []Candidate
	Next          string
	Partial       bool
	SeriesMissing bool
}

// Source supplies episode checks for one series. When present, ListChapters
// yields candidates in order while it is reading the page.
type Source struct {
	Primary      bool
	List         func(context.Context, string) (Page, error)
	ListChapters func(context.Context, string, func([]Candidate)) (Page, error)
	Verify       func(context.Context, string, string) (bool, error)
	Preview      func(context.Context) (total int, seriesMissing bool, err error)
}

type Service struct {
	sources      func(id string) []Source
	availability availabilityCache
}

func New(sources func(id string) []Source) *Service {
	return &Service{sources: sources, availability: newAvailabilityCache()}
}

const (
	probeTimeout = 15 * time.Second
	maxChecks    = 12
	// Yield between productive passes. The HTTP client still spaces starts
	// per host and handles Retry-After independently of this scheduler.
	passInterval = 250 * time.Millisecond
	initialRetry = 15 * time.Second
	maxRetry     = 2 * time.Minute
	idleScanTTL  = 15 * time.Minute
)

type sourceProgress struct {
	source        Source
	cursor        string
	lastPage      bool
	seriesMissing bool
	pending       []Candidate
	retries       []Candidate
	visited       map[string]bool
	// Remember definitive negatives while an incomplete page must retain its cursor.
	withdrawn map[Candidate]bool
	resume    time.Time
	backoff   time.Duration
}

type availabilityScan struct {
	sources        []sourceProgress
	primaryPending bool
	previewed      bool
	publishedTotal int
	confirmed      map[string]bool
	next           int
	expires        time.Time
}

func newAvailabilityScan(sources []Source) *availabilityScan {
	scan := &availabilityScan{confirmed: make(map[string]bool), expires: time.Now().Add(idleScanTTL)}
	for _, source := range sources {
		scan.sources = append(scan.sources, sourceProgress{source: source})
	}
	if index := slices.IndexFunc(sources, func(source Source) bool { return source.Primary }); index >= 0 {
		scan.primaryPending = true
		scan.sources[0], scan.sources[index] = scan.sources[index], scan.sources[0]
	}
	return scan
}

// Offer a first report from the primary source before involving the others.
func (scan *availabilityScan) readySources() []sourceProgress {
	if scan.primaryPending {
		return scan.sources[:1]
	}
	return scan.sources
}

func (scan *availabilityScan) afterPrimary(source *sourceProgress) {
	scan.primaryPending = false
	if source.seriesMissing {
		scan.sources = nil
		return
	}
	scan.next = 1 % len(scan.sources)
}

// Providers can spell the same episode as 7.5 and 7.50. Keep the original
// number for the provider call and normalize only the key used for counting.
func episodeKey(number string) string {
	if strings.Contains(number, ".") {
		return strings.TrimSuffix(strings.TrimRight(number, "0"), ".")
	}
	return number
}

func (scan *availabilityScan) snapshot() (Availability, time.Time) {
	now := time.Now()
	var next time.Time
	for _, source := range scan.readySources() {
		if !source.lastPage || source.hasUnverified(scan.confirmed) {
			ready := source.resume
			if ready.Before(now) {
				ready = now
			}
			if next.IsZero() || ready.Before(next) {
				next = ready
			}
		}
	}
	count := len(scan.confirmed)
	if next.IsZero() {
		return Availability{count, AvailabilityComplete}, next
	}
	if next.Before(now.Add(passInterval)) {
		next = now.Add(passInterval)
	}
	if count > 0 {
		return Availability{count, AvailabilityPartial}, next
	}
	return Availability{0, AvailabilityUnknown}, next
}

func (p *sourceProgress) hasUnverified(confirmed map[string]bool) bool {
	missing := func(row Candidate) bool { return !confirmed[episodeKey(row.Episode)] }
	return slices.ContainsFunc(p.pending, missing) || slices.ContainsFunc(p.retries, missing)
}

// A pass reads at most one page per provider and resolves at most maxChecks
// editions. The next pass resumes with the unvisited sources and pending rows.
func (scan *availabilityScan) run(ctx context.Context, mode availabilityMode) {
	if mode == automaticAvailability && scan.preview(ctx) {
		return
	}
	checks := maxChecks
	sources := scan.readySources()
	for range sources {
		if ctx.Err() != nil || checks == 0 {
			return
		}
		source := &sources[scan.next]
		scan.next = (scan.next + 1) % len(sources)
		if mode != manualAvailability && time.Now().Before(source.resume) {
			continue
		}
		used, advanced := source.advance(ctx, scan.confirmed, checks)
		checks -= used
		if advanced {
			scan.expires = time.Now().Add(idleScanTTL)
		}
		if scan.primaryPending && len(source.visited) > 0 {
			scan.afterPrimary(source)
		}
	}
}

func (p *sourceProgress) advance(ctx context.Context, confirmed map[string]bool, budget int) (used int, advanced bool) {
	if p.lastPage && !p.hasUnverified(confirmed) {
		return 0, false
	}
	remaining := len(p.pending) + len(p.retries)
	work := verification{progress: p, confirmed: confirmed, remaining: budget}
	if len(p.pending) == 0 && !p.lastPage {
		advanced = p.readPage(ctx, &work)
	}
	p.pending = work.check(ctx, p.pending)
	if !advanced || p.lastPage {
		p.retries = work.check(ctx, p.retries)
	}
	p.retries = append(p.retries, work.failed...)
	used = budget - work.remaining
	if advanced || work.resolved || len(p.pending)+len(p.retries) < remaining {
		p.backoff = 0
		p.resume = time.Now().Add(passInterval)
		return used, true
	}
	p.deferRetry(ctx)
	return used, false
}

func (p *sourceProgress) deferRetry(ctx context.Context) {
	if ctx.Err() != context.Canceled {
		p.backoff = min(maxRetry, max(initialRetry, 2*p.backoff))
		p.resume = time.Now().Add(p.backoff)
	}
}

func (p *sourceProgress) readPage(ctx context.Context, work *verification) bool {
	queued := make(map[Candidate]bool, len(p.retries))
	for _, row := range p.retries {
		queued[row] = true
	}
	if p.source.ListChapters == nil {
		page, err := p.source.List(ctx, p.cursor)
		if err != nil {
			return false
		}
		p.enqueue(page.Candidates, queued)
		return p.acceptPage(page)
	}
	// A partial window can be retried at this cursor. Retain the definitive
	// negatives found while reading it, just as for non-streamed pages.
	if p.withdrawn == nil {
		p.withdrawn = make(map[Candidate]bool)
	}
	page, err := p.source.ListChapters(ctx, p.cursor, func(rows []Candidate) {
		p.enqueue(rows, queued)
		p.pending = work.check(ctx, p.pending)
	})
	return err == nil && p.acceptPage(page)
}

func (p *sourceProgress) enqueue(rows []Candidate, queued map[Candidate]bool) {
	for _, row := range rows {
		if !queued[row] && !p.withdrawn[row] {
			p.pending = append(p.pending, row)
			queued[row] = true
		}
	}
}

func (p *sourceProgress) acceptPage(page Page) bool {
	// A partial response or a cycle cannot establish that the source is exhausted.
	if page.Partial || (page.Next != "" && p.visited[page.Next]) {
		if p.withdrawn == nil {
			p.withdrawn = make(map[Candidate]bool)
		}
		return false
	}
	p.withdrawn = nil
	if p.visited == nil {
		p.visited = make(map[string]bool)
	}
	p.visited[p.cursor] = true
	p.cursor = page.Next
	p.lastPage = page.Next == ""
	p.seriesMissing = page.SeriesMissing
	return true
}

type verification struct {
	progress  *sourceProgress
	confirmed map[string]bool
	remaining int
	resolved  bool
	failed    []Candidate
}

func (v *verification) check(ctx context.Context, rows []Candidate) []Candidate {
	for len(rows) > 0 && v.remaining > 0 && ctx.Err() == nil {
		row := rows[0]
		rows = rows[1:]
		key := episodeKey(row.Episode)
		if v.confirmed[key] {
			continue
		}
		v.remaining--
		playable, err := v.progress.source.Verify(ctx, row.Episode, row.EditionID)
		switch {
		case playable:
			v.confirmed[key] = true
			v.resolved = true
		case err != nil:
			v.failed = append(v.failed, row)
		default:
			v.resolved = true
			if v.progress.withdrawn != nil {
				v.progress.withdrawn[row] = true
			}
		}
	}
	return rows
}

// Availability reuses a fresh summary unless more requests another bounded
// pass through the remaining editions. Concurrent callers share the same pass.
func (s *Service) Availability(ctx context.Context, id string, more bool) (Availability, error) {
	mode := initialAvailability
	if more {
		mode = manualAvailability
	}
	report, err := s.availabilityReport(ctx, id, mode)
	return report.Availability, err
}

// AutoAvailability advances one bounded pass only when its scheduled delay
// has elapsed. Leaving the directory stops demand and leaves the cursor cached.
func (s *Service) AutoAvailability(ctx context.Context, id string) (AutoAvailability, error) {
	return s.availabilityReport(ctx, id, automaticAvailability)
}

func (s *Service) availabilityReport(ctx context.Context, id string, mode availabilityMode) (AutoAvailability, error) {
	if !catalog.ValidAnimeID(id) {
		return AutoAvailability{}, catalog.ErrInvalidInput
	}
	for ctx.Err() == nil {
		entry, flight := s.beginAvailability(id, mode)
		if flight == nil {
			return entry.report(), nil
		}
		if entry.scan != nil {
			return s.advanceAvailability(ctx, id, entry.scan, flight, mode)
		}
		select {
		case <-ctx.Done():
			return AutoAvailability{}, ctx.Err()
		case <-flight.done:
		}
		if flight.err == nil {
			return flight.entry.report(), nil
		}
		// The owner left its view. Resume any saved progress for this caller.
	}
	return AutoAvailability{}, ctx.Err()
}

func (s *Service) advanceAvailability(ctx context.Context, id string, scan *availabilityScan, flight *availabilityFlight, mode availabilityMode) (AutoAvailability, error) {
	probe, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	select {
	case s.availability.slots <- struct{}{}:
		scan.run(probe, mode)
		<-s.availability.slots
	case <-probe.Done():
	}
	result, next := scan.snapshot()
	err := ctx.Err()
	entry := availabilityEntry{scan: scan, summary: result, publishedTotal: scan.publishedTotal,
		nextAuto: next, recheck: time.Now().Add(time.Minute)}
	s.availability.finish(id, flight, entry, err)
	return entry.report(), err
}

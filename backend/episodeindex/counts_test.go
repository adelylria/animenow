package episodeindex

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

// publisher serves one JKAnime series whose published total can change, and
// counts how often its index is read.
type publisher struct {
	mu    sync.Mutex
	total string
	reads int
}

func (p *publisher) client() *providerhttp.Client {
	return providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		p.mu.Lock()
		defer p.mu.Unlock()
		switch r.URL.Host + r.URL.Path {
		case "jkanime.net/example/":
			return http.StatusOK, `<div class="anime_info"><h3>Example</h3></div><li rel="tipo">Tipo: Serie</li>
<li>Emitido: 03 de Octubre de 2017</li><meta name="csrf-token" content="public-form">
<script>const url='https://jkanime.net/ajax/episodes/42/'</script>`
		case "jkanime.net/ajax/episodes/42/1":
			p.reads++
			return http.StatusOK, `{"current_page":1,"last_page":2,"per_page":16,` + p.total + `"data":[{"id":1,"number":1}]}`
		}
		return http.StatusNotFound, ""
	}))
}

func (p *publisher) publish(total string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.total = total
}

func (p *publisher) indexReads() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.reads
}

func example(status string) func(context.Context, string) (catalog.Anime, error) {
	return func(_ context.Context, id string) (catalog.Anime, error) {
		return catalog.Anime{ID: id, Title: "Example", StartDate: "2017-10-03", Format: "TV", Status: status}, nil
	}
}

func TestCountRereadsATotalOnlyWhenItIsDue(t *testing.T) {
	for _, tc := range []struct {
		status string
		fresh  time.Duration
	}{
		{"current", time.Hour},
		{"finished", 24 * time.Hour},
	} {
		t.Run(tc.status, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				jk := &publisher{total: `"total":26,`}
				s := New(jk.client(), example(tc.status))
				wantCount(t, s, jk, 26, 1)
				time.Sleep(tc.fresh - time.Minute)
				jk.publish(`"total":27,`)
				wantCount(t, s, jk, 26, 1)
				time.Sleep(time.Minute)
				wantCount(t, s, jk, 27, 2)
			})
		})
	}
}

func wantCount(t *testing.T, s *Service, jk *publisher, total, reads int) {
	t.Helper()
	count, err := s.Count(t.Context(), "12")
	if want := (Count{Count: total, Status: Complete}); err != nil || count != want {
		t.Fatalf("Count = %+v (%v), want %+v", count, err, want)
	}
	if got := s.Remembered([]catalog.Anime{{ID: "12"}}); got["12"] != (Count{Count: total, Status: Complete}) {
		t.Fatalf("remembered %+v after reading %d", got, total)
	}
	if got := jk.indexReads(); got != reads {
		t.Fatalf("the index was read %d times, want %d", got, reads)
	}
}

func TestCountDoesNotRememberUnconfirmedTotals(t *testing.T) {
	jk := &publisher{}
	s := New(jk.client(), example("finished"))
	for range 2 {
		if count, err := s.Count(t.Context(), "12"); err != nil || count != (Count{Status: Unknown}) {
			t.Fatalf("Count without a total = %+v (%v)", count, err)
		}
	}
	if got := s.Remembered([]catalog.Anime{{ID: "12"}}); len(got) != 0 {
		t.Errorf("remembered an unconfirmed total: %+v", got)
	}
	failing := New(jk.client(), func(context.Context, string) (catalog.Anime, error) {
		return catalog.Anime{}, catalog.ErrUnavailable
	})
	if _, err := failing.Count(t.Context(), "12"); !errors.Is(err, catalog.ErrUnavailable) {
		t.Errorf("Count without the anime = %v", err)
	}
	if _, err := failing.Count(t.Context(), "jk:example"); !errors.Is(err, catalog.ErrInvalidInput) {
		t.Errorf("Count of a publisher identity = %v", err)
	}
}

func TestRememberedMarksTotalsByTheirSeriesStatus(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(nil, nil)
		s.remember("12", 5)
		s.remember("13", 0)
		entries := []catalog.Anime{{ID: "12", Status: "current"}, {ID: "13", Status: "finished"}, {ID: "14", Status: "current"}}
		for _, step := range []struct {
			after           time.Duration
			airing, settled bool
		}{
			{0, false, false},
			{time.Hour, true, false},
			{23 * time.Hour, true, true},
		} {
			time.Sleep(step.after)
			want := map[string]Count{
				"12": {Count: 5, Status: Complete, Stale: step.airing},
				"13": {Status: Complete, Stale: step.settled},
			}
			if got := s.Remembered(entries); !maps.Equal(got, want) {
				t.Fatalf("after %v: %+v, want %+v", step.after, got, want)
			}
		}
		time.Sleep(countRetention)
		if got := s.Remembered(entries); len(got) != 0 {
			t.Errorf("kept totals past their retention: %+v", got)
		}
	})
}

func TestSavedCountsFillTheNextSessionIn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache", "published.json")
	s := New(nil, nil)
	if err := s.SaveCounts(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("an empty session wrote %s: %v", path, err)
	}
	s.remember("12", 26)
	s.remember("18", 0)
	if err := s.SaveCounts(path); err != nil {
		t.Fatal(err)
	}
	next := New(nil, nil)
	next.RestoreCounts(path)
	entries := []catalog.Anime{{ID: "12", Status: "finished"}, {ID: "18", Status: "finished"}}
	want := map[string]Count{"12": {Count: 26, Status: Complete}, "18": {Status: Complete}}
	if got := next.Remembered(entries); !maps.Equal(got, want) {
		t.Fatalf("restored %+v, want %+v", got, want)
	}
}

func TestRestoreCountsSkipsWhatItCannotTrust(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	rows := map[string]remembered{
		"12":         {Count: 26, Checked: now.Add(-time.Hour)},
		"jk:example": {Count: 3, Checked: now},
		"13":         {Count: -1, Checked: now},
		"14":         {Count: maxCount + 1, Checked: now},
		"15":         {Count: 3, Checked: now.Add(time.Hour)},
		"16":         {Count: 3, Checked: now.Add(-countRetention)},
	}
	path := filepath.Join(dir, "published.json")
	data, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	s := New(nil, nil)
	s.RestoreCounts(path)
	var entries []catalog.Anime
	for id := range rows {
		entries = append(entries, catalog.Anime{ID: id, Status: "finished"})
	}
	if got, want := s.Remembered(entries), map[string]Count{"12": {Count: 26, Status: Complete}}; !maps.Equal(got, want) {
		t.Errorf("restored %+v, want %+v", got, want)
	}

	damaged := filepath.Join(dir, "damaged.json")
	if err := os.WriteFile(damaged, []byte(`{"12":{"count":`), 0600); err != nil {
		t.Fatal(err)
	}
	large := filepath.Join(dir, "large.json")
	if err := os.WriteFile(large, []byte(`{"12":`+strings.Repeat(" ", maxCountsFile)+`{"count":1}}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{damaged, large, filepath.Join(dir, "missing.json")} {
		s := New(nil, nil)
		s.RestoreCounts(file)
		if got := s.Remembered([]catalog.Anime{{ID: "12"}}); len(got) != 0 {
			t.Errorf("%s restored %+v", filepath.Base(file), got)
		}
	}
}

func TestRememberedKeepsAThousandSeries(t *testing.T) {
	s := New(nil, nil)
	entries := make([]catalog.Anime, rememberedLimit)
	for i := range entries {
		id := strconv.Itoa(i + 1)
		s.remember(id, i)
		entries[i] = catalog.Anime{ID: id}
	}
	if got := len(s.Remembered(entries)); got != rememberedLimit {
		t.Errorf("remembered %d of %d series", got, rememberedLimit)
	}
}

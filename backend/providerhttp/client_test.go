package providerhttp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

type directoryTransport func(*http.Request) (*http.Response, error)

const kitsuBase = "https://kitsu.app/api/edge/anime"

func (fn directoryTransport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func httpResult(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

func withTransport(fn directoryTransport) *Client {
	return New(&http.Client{Transport: fn})
}

func TestSharedRequestSurvivesOneCallerCancelling(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var count atomic.Int32
		release := make(chan struct{})
		s := withTransport(func(r *http.Request) (*http.Response, error) {
			count.Add(1)
			select {
			case <-release:
				return httpResult(200, "{}"), nil
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
		})
		get := func(ctx context.Context) error {
			return s.GetJSON(ctx, kitsuBase+"/1", time.Hour, &struct{}{})
		}
		a, cancel := context.WithCancel(t.Context())
		first, second := make(chan error, 1), make(chan error, 1)
		go func() { first <- get(a) }()
		synctest.Wait()
		go func() { second <- get(t.Context()) }()
		synctest.Wait()
		cancel()
		if err := <-first; !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled caller: %v", err)
		}
		close(release)
		if err := <-second; err != nil {
			t.Fatal(err)
		}
		if err := get(t.Context()); err != nil || count.Load() != 1 {
			t.Fatalf("cache hit: err=%v requests=%d", err, count.Load())
		}
	})
}

func TestLastCallerCancelsTransfer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var requests atomic.Int32
		var cancelled atomic.Bool
		s := withTransport(func(req *http.Request) (*http.Response, error) {
			if requests.Add(1) == 1 {
				<-req.Context().Done()
				cancelled.Store(true)
				return nil, req.Context().Err()
			}
			return httpResult(200, "{}"), nil
		})
		fetch := func(ctx context.Context) error {
			return s.GetJSON(ctx, kitsuBase+"/1", time.Hour, &struct{}{})
		}
		ctx, cancel := context.WithCancel(t.Context())
		result := make(chan error, 1)
		go func() { result <- fetch(ctx) }()
		synctest.Wait()
		cancel()
		if err := <-result; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		synctest.Wait()
		if !cancelled.Load() {
			t.Fatal("abandoned transfer was not cancelled")
		}
		if err := fetch(t.Context()); err != nil || requests.Load() != 2 {
			t.Fatalf("fresh caller after cancellation: err=%v requests=%d", err, requests.Load())
		}
	})
}

func TestUpstreamTimeoutRetainsCauseAndShortCache(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		client := withTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			<-r.Context().Done()
			return nil, r.Context().Err()
		})
		for range 2 {
			err := client.GetJSON(t.Context(), "https://"+wikidataHost+"/sparql", time.Hour, &struct{}{})
			if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, ErrUnavailable) {
				t.Fatalf("provider deadline: got %v", err)
			}
		}
		if calls != 1 {
			t.Errorf("got %d upstream calls during negative cache, want 1", calls)
		}
	})
}

func TestHostCooldownAndTTL(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls []time.Time
		s := withTransport(func(r *http.Request) (*http.Response, error) {
			calls = append(calls, time.Now())
			if strings.HasSuffix(r.URL.Path, "/2") {
				resp := httpResult(429, "")
				resp.Header.Set("Retry-After", "7")
				return resp, nil
			}
			return httpResult(200, "{}"), nil
		})
		fetch := func(address string, want error) {
			t.Helper()
			if err := s.GetJSON(t.Context(), address, 9*time.Second, &struct{}{}); !errors.Is(err, want) {
				t.Fatalf("unexpected result for %q: %v", address, err)
			}
		}
		fetch(kitsuBase+"/1", nil)
		fetch(kitsuBase+"/2", ErrRateLimited)
		fetch(kitsuBase+"/3", ErrRateLimited)
		fetch(kitsuBase+"/1", nil)
		fetch("https://api.bgm.tv/v0/subjects/1", nil)
		if len(calls) != 3 || calls[1].Sub(calls[0]) < providerIntervals["kitsu.app"] {
			t.Fatalf("unexpected upstream starts: %v", calls)
		}
		time.Sleep(7 * time.Second)
		fetch(kitsuBase+"/3", nil)
		fetch(kitsuBase+"/1", nil)
		time.Sleep(3 * time.Second)
		fetch(kitsuBase+"/1", nil)
		if len(calls) != 5 {
			t.Fatalf("got %d upstream calls, want 5", len(calls))
		}
	})
}

func TestUnavailableResponsePausesSubsequentRequests(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusServiceUnavailable} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			calls := 0
			client := withTransport(func(*http.Request) (*http.Response, error) {
				calls++
				res := httpResult(status, "")
				res.Header.Set("Retry-After", "60")
				return res, nil
			})
			if err := client.GetJSON(t.Context(), kitsuBase+"/1", time.Hour, &struct{}{}); !errors.Is(err, ErrUnavailable) {
				t.Fatalf("first request: got %v, want ErrUnavailable", err)
			}
			if err := client.GetJSON(t.Context(), kitsuBase+"/2", time.Hour, &struct{}{}); !errors.Is(err, ErrRateLimited) {
				t.Fatalf("request during cooldown: got %v, want ErrRateLimited", err)
			}
			if calls != 1 {
				t.Errorf("got %d upstream requests, want 1", calls)
			}
		})
	}
}

func TestBoundedCacheEvictsLeastRecentlyUsed(t *testing.T) {
	c := newResponseCache()
	now := time.Now()
	body := make([]byte, maxCacheBytes/3)
	for _, k := range []string{"a", "b", "c"} {
		c.put(k, body, nil, now.Add(time.Hour))
	}
	c.get("a", now)
	c.put("d", body, nil, now.Add(time.Hour))
	if _, ok := c.get("b", now); ok || len(c.entries) != 3 || c.bytes > maxCacheBytes {
		t.Fatal("cache exceeded byte budget or discarded a more recent response")
	}
	for i := range maxCacheItems + 10 {
		c.put(strconv.Itoa(i), nil, nil, now.Add(time.Hour))
	}
	if len(c.entries) > maxCacheItems {
		t.Fatal("cache exceeded entry budget")
	}
	if _, present := c.get("d", now.Add(time.Hour)); present {
		t.Fatal("entry served past its TTL")
	}
}

func TestLookupRedirectIsBoundToOneProviderAndRateLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var starts []time.Time
		s := withTransport(func(r *http.Request) (*http.Response, error) {
			starts = append(starts, time.Now())
			switch r.URL.Path {
			case "/lookup/shows":
				res := httpResult(301, "")
				res.Header.Set("Location", "/shows/1121")
				return res, nil
			case "/shows/1121":
				return httpResult(200, "{}"), nil
			case "/wrong":
				res := httpResult(302, "")
				res.Header.Set("Location", "https://example.net/private")
				return res, nil
			default:
				t.Errorf("unexpected upstream %s", r.URL)
				return httpResult(404, ""), nil
			}
		})
		if err := s.GetJSON(t.Context(), "https://api.tvmaze.com/lookup/shows", time.Hour, &struct{}{}); err != nil {
			t.Fatal(err)
		}
		if len(starts) != 2 || starts[1].Sub(starts[0]) < providerIntervals["api.tvmaze.com"] {
			t.Fatal("redirect did not respect host spacing")
		}
		if err := s.GetJSON(t.Context(), "https://api.tvmaze.com/wrong", time.Hour, &struct{}{}); !errors.Is(err, ErrUnavailable) || len(starts) != 3 {
			t.Fatalf("cross-origin redirect: err=%v transfers=%d", err, len(starts))
		}
	})
}

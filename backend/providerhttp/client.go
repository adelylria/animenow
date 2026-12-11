// Package providerhttp retrieves and caches public provider responses.
package providerhttp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"
)

var (
	ErrNotFound     = errors.New("el proveedor no ha encontrado la ficha")
	ErrRateLimited  = errors.New("el proveedor ha pedido una pausa antes de la siguiente consulta")
	ErrInvalidInput = errors.New("consulta de catálogo no válida")
	ErrUnavailable  = errors.New("el proveedor no está disponible")
	ErrFormExpired  = errors.New("ha caducado el formulario de capítulos")
)

const (
	maxBodyBytes    = 12 << 20
	maxPending      = 64
	wikidataHost    = "query-next.wikidata.org"
	megaStorageHost = "userstorage.mega.co.nz"
)

// Each provider has an independent queue. Spacing starts and allowing one
// active transfer per host keeps slow providers from using another's budget.
var providerIntervals = map[string]time.Duration{
	"kitsu.app":          200 * time.Millisecond,
	"api.tvmaze.com":     500 * time.Millisecond,
	"api.bgm.tv":         400 * time.Millisecond,
	wikidataHost:         time.Second,
	"es.wikipedia.org":   500 * time.Millisecond,
	"api.tenrai.org":     time.Second,
	"api.themoviedb.org": 250 * time.Millisecond,
	"api.3cat.cat":       500 * time.Millisecond,
	"api-media.3cat.cat": 500 * time.Millisecond,
	"www.3cat.cat":       500 * time.Millisecond,
	"www.youtube.com":    500 * time.Millisecond,
	"anime.fansubs.cat":  500 * time.Millisecond,
	"jkanime.net":        500 * time.Millisecond,
	"g.api.mega.co.nz":   500 * time.Millisecond,
	megaStorageHost:      500 * time.Millisecond,
}

type hostQueue struct {
	slot    chan struct{}
	spacing time.Duration
	// Accessed only while holding slot.
	next     time.Time
	cooldown time.Time
}

type flight struct {
	done   chan struct{}
	cancel context.CancelFunc
	users  int
	body   []byte
	err    error
}

type Client struct {
	client   *http.Client
	jkClient *http.Client
	hosts    map[string]*hostQueue
	now      func() time.Time
	mu       sync.Mutex
	cache    responseCache
	active   map[string]*flight
}

func New(client *http.Client) *Client {
	if client == nil {
		client = http.DefaultClient
	}
	c := *client
	hosts := make(map[string]*hostQueue, len(providerIntervals))
	for host, interval := range providerIntervals {
		hosts[host] = &hostQueue{slot: make(chan struct{}, 1), spacing: interval}
	}
	s := &Client{client: &c, hosts: hosts, now: time.Now, active: make(map[string]*flight), cache: newResponseCache()}
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > 4 || req.URL.Scheme != "https" || req.URL.Host != via[0].URL.Host || req.URL.User != nil || isMEGANode(via[0].URL) {
			return errors.New("redirección del proveedor no admitida")
		}
		return hosts[req.URL.Host].waitForStart(req.Context(), s.now)
	}
	// JKAnime publishes its episode index as a conventional read-only POST
	// form associated with the anonymous session that received the series page.
	jkClient := c
	jkClient.Jar, _ = cookiejar.New(nil)
	s.jkClient = &jkClient
	return s
}

func (s *Client) GetJSON(ctx context.Context, address string, ttl time.Duration, dest any) error {
	body, err := s.fetch(ctx, address, ttl, requestFormat{})
	return decode(body, err, dest)
}

func (s *Client) GetHTML(ctx context.Context, address string, ttl time.Duration) (*html.Node, error) {
	body, err := s.fetch(ctx, address, ttl, requestFormat{html: true})
	if err != nil {
		return nil, err
	}
	return html.Parse(bytes.NewReader(body))
}

type requestFormat struct {
	html    bool
	prefix  bool
	payload string // A provider's read-only POST.
	referer string // JKAnime's public read-only forms. Their token is not a cache key.
	// An empty body is an empty JSON list.
	emptyList bool
}

func (s *Client) fetch(ctx context.Context, address string, ttl time.Duration, format requestFormat) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.User != nil || s.queue(u, format) == nil {
		return nil, ErrInvalidInput
	}
	key := u.String()
	if format.html {
		key += "\x00html"
	} else if format.prefix {
		key += "\x00prefix"
	} else if format.referer != "" {
		key += "\x00form"
	} else if format.payload != "" {
		key += "\x00" + format.payload
	}
	s.mu.Lock()
	if entry, ok := s.cache.get(key, s.now()); ok {
		s.mu.Unlock()
		return entry.body, entry.err
	}
	f := s.active[key]
	if f == nil {
		if len(s.active) >= maxPending {
			s.mu.Unlock()
			return nil, ErrRateLimited
		}
		shared, cancel := context.WithCancel(context.WithoutCancel(ctx))
		f = &flight{done: make(chan struct{}), cancel: cancel}
		s.active[key] = f
		go s.run(shared, key, u, ttl, format, f)
	}
	f.users++
	s.mu.Unlock()
	select {
	case <-f.done:
		return f.body, f.err
	case <-ctx.Done():
		s.mu.Lock()
		f.users--
		if f.users == 0 && s.active[key] == f {
			delete(s.active, key)
			f.cancel()
		}
		s.mu.Unlock()
		return nil, ctx.Err()
	}
}

func (s *Client) queue(u *url.URL, format requestFormat) *hostQueue {
	if format.prefix && isMEGANode(u) {
		return s.hosts[megaStorageHost]
	}
	if u.Host == megaStorageHost || format.prefix {
		return nil
	}
	return s.hosts[u.Host]
}

func decode(body []byte, err error, dest any) error {
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, dest); err != nil {
		return fmt.Errorf("%w: respuesta JSON incompatible", ErrUnavailable)
	}
	return nil
}

func (s *Client) run(ctx context.Context, key string, u *url.URL, ttl time.Duration, format requestFormat, f *flight) {
	defer f.cancel()
	body, err := s.download(ctx, u, format)
	s.mu.Lock()
	defer s.mu.Unlock()
	f.body, f.err = body, err
	if s.active[key] == f {
		delete(s.active, key)
		switch {
		case err == nil:
			s.cache.put(key, body, nil, s.now().Add(ttl))
		case errors.Is(err, ErrNotFound):
			s.cache.put(key, nil, err, s.now().Add(5*time.Minute))
		case errors.Is(err, ErrUnavailable):
			s.cache.put(key, nil, err, s.now().Add(10*time.Second))
		}
	}
	close(f.done)
}

// The caller holds slot, including during same-origin redirects.
func (q *hostQueue) waitForStart(ctx context.Context, now func() time.Time) error {
	if now().Before(q.cooldown) {
		return ErrRateLimited
	}
	if delay := q.next.Sub(now()); delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	q.next = now().Add(q.spacing)
	return ctx.Err()
}

func providerRequest(ctx context.Context, u *url.URL, format requestFormat) (*http.Request, error) {
	method := http.MethodGet
	var body io.Reader
	if format.payload != "" {
		method = http.MethodPost
		body = strings.NewReader(format.payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, ErrInvalidInput
	}
	req.Header.Set("Accept", "application/json")
	if format.html {
		req.Header.Set("Accept", "text/html")
	} else if format.prefix {
		req.Header.Set("Accept", "application/octet-stream")
	}
	if format.payload != "" {
		if format.referer == "" {
			req.Header.Set("Content-Type", "application/json")
		} else {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Referer", format.referer)
		}
	}
	req.Header.Set("User-Agent", "animenow/0.1 (https://github.com/adelylria/animenow)")
	switch u.Host {
	case "kitsu.app":
		req.Header.Set("Accept", "application/vnd.api+json")
	case wikidataHost:
		req.Header.Set("Accept", "application/sparql-results+json")
	case "api.themoviedb.org":
		if token := os.Getenv("ANIMENOW_TMDB_TOKEN"); token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
	}
	return req, nil
}

func (s *Client) download(ctx context.Context, u *url.URL, format requestFormat) ([]byte, error) {
	q := s.queue(u, format)
	select {
	case q.slot <- struct{}{}:
		defer func() { <-q.slot }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := q.waitForStart(ctx, s.now); err != nil {
		return nil, err
	}
	requestCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := providerRequest(requestCtx, u, format)
	if err != nil {
		return nil, err
	}
	client := s.client
	if u.Host == "jkanime.net" {
		client = s.jkClient
	}
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		q.next = s.now().Add(5 * time.Second)
		return nil, transferError(u.Host, err)
	}
	defer res.Body.Close()
	if err := s.responseError(res, u.Host, format.referer, q); err != nil {
		return nil, err
	}
	return readProviderBody(res.Body, u.Host, format)
}

func (s *Client) responseError(res *http.Response, host, referer string, q *hostQueue) error {
	var err error
	switch res.StatusCode {
	case http.StatusOK:
		return nil
	case 419:
		if referer == "" {
			return ErrUnavailable
		}
		s.mu.Lock()
		if e := s.cache.entries[referer+"\x00html"]; e != nil {
			s.cache.remove(e)
		}
		s.mu.Unlock()
		return ErrFormExpired
	case http.StatusNotFound, http.StatusGone:
		return ErrNotFound
	case http.StatusTooManyRequests, 509: // MEGA uses 509 for an exhausted transfer quota.
		err = ErrRateLimited
	case http.StatusForbidden:
		err = fmt.Errorf("%w: %s (HTTP 403)", ErrUnavailable, host)
	case http.StatusServiceUnavailable:
		err = ErrUnavailable
	default:
		return fmt.Errorf("%w: %s (HTTP %d)", ErrUnavailable, host, res.StatusCode)
	}
	q.cooldown = retryAfter(res.Header.Get("Retry-After"), s.now())
	return err
}

func readProviderBody(r io.Reader, host string, format requestFormat) ([]byte, error) {
	if format.prefix {
		// Public transfer endpoints support /start-end. Never consume a whole
		// file if a CDN ignores the range or returns an HTML error with HTTP 200.
		body, err := io.ReadAll(io.LimitReader(r, 17))
		if err != nil || len(body) != 16 {
			return nil, ErrUnavailable
		}
		return body, nil
	}
	body, err := io.ReadAll(io.LimitReader(r, maxBodyBytes+1))
	if err != nil {
		return nil, transferError(host, err)
	}
	if format.emptyList && len(bytes.TrimSpace(body)) == 0 {
		return []byte("[]"), nil
	}
	if len(body) > maxBodyBytes || (!format.html && !json.Valid(body)) {
		return nil, fmt.Errorf("%w: respuesta incompleta de %s", ErrUnavailable, host)
	}
	return body, nil
}

func transferError(host string, err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%w: %s: %w", ErrUnavailable, host, context.DeadlineExceeded)
	}
	return fmt.Errorf("%w: %s", ErrUnavailable, host)
}

func retryAfter(header string, now time.Time) time.Time {
	header = strings.TrimSpace(header)
	if seconds, err := strconv.ParseUint(header, 10, 32); err == nil {
		return now.Add(time.Duration(seconds) * time.Second)
	}
	if date, err := http.ParseTime(header); err == nil && date.After(now) {
		return date
	}
	return now.Add(time.Minute)
}

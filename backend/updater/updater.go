// Package updater discovers and downloads updates from the public animenow release feed.
package updater

import (
	"context"
	"errors"
	"net/http"
	"runtime"
	"slices"
	"sync"
	"time"
)

// The packaging scripts set version through the linker for tagged builds.
var version = "dev"

var (
	ErrUnsupported = errors.New("this build does not support updates")
	ErrChanged     = errors.New("the selected release is no longer the available update")
)

// Status describes the installed version and any newer release for this platform.
type Status struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion,omitempty"`
	Supported      bool   `json:"supported"`
	Available      bool   `json:"available"`
}

type Service struct {
	client  *http.Client
	version string
	asset   string

	mu       sync.Mutex
	expires  time.Time
	cached   releaseResult
	checking *releaseCheck
}

type releaseResult struct {
	tag   string
	asset verifiedAsset
	err   error
}

type releaseCheck struct {
	done   chan struct{}
	result releaseResult
}

func New() *Service {
	return &Service{
		client:  &http.Client{CheckRedirect: checkRedirect},
		version: version,
		asset:   platformAsset(runtime.GOOS, runtime.GOARCH),
	}
}

func platformAsset(goos, arch string) string {
	switch {
	case goos == "windows" && arch == "amd64":
		return "animenow-windows-amd64.exe"
	case goos == "darwin" && (arch == "arm64" || arch == "amd64"):
		return "animenow-macos-" + arch + ".zip"
	default:
		return ""
	}
}

// Current reports the installed build without contacting GitHub.
func (s *Service) Current() Status {
	_, tagged := stableVersion(s.version)
	return Status{CurrentVersion: s.version, Supported: tagged && s.asset != ""}
}

func (s *Service) Check(ctx context.Context) (Status, error) {
	status := s.Current()
	if !status.Supported {
		return status, nil
	}
	result := s.lookup(ctx, false)
	status.LatestVersion = result.tag
	status.Available = result.asset.address != ""
	return status, result.err
}

func newerVersion(latest, current string) bool {
	next, nextOK := stableVersion(latest)
	installed, installedOK := stableVersion(current)
	return nextOK && installedOK && slices.Compare(next[:], installed[:]) > 0
}

func (s *Service) lookup(ctx context.Context, refresh bool) releaseResult {
	if err := ctx.Err(); err != nil {
		return releaseResult{err: err}
	}
	s.mu.Lock()
	if time.Now().Before(s.expires) && (!refresh || s.cached.err != nil) {
		result := s.cached
		s.mu.Unlock()
		return result
	}
	check := s.checking
	if check == nil {
		check = &releaseCheck{done: make(chan struct{})}
		s.checking = check
		go s.runCheck(context.WithoutCancel(ctx), check)
	}
	s.mu.Unlock()

	select {
	case <-ctx.Done():
		return releaseResult{err: ctx.Err()}
	case <-check.done:
		return check.result
	}
}

func (s *Service) runCheck(ctx context.Context, check *releaseCheck) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	result := s.latestRelease(ctx)
	lifetime := 2 * time.Minute
	if result.err != nil {
		lifetime = 15 * time.Second
		var failure *releaseHTTPError
		if errors.As(result.err, &failure) {
			lifetime = max(lifetime, failure.retryAfter)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cached = result
	s.expires = time.Now().Add(lifetime)
	check.result = result
	s.checking = nil
	close(check.done)
}

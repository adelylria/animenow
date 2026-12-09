package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	repository       = "adelylria/animenow"
	checksumsName    = "checksums.txt"
	releaseEndpoint  = "https://github.com/" + repository + "/releases/latest/download/" + checksumsName
	assetPathPrefix  = "/" + repository + "/releases/download/"
	assetBaseURL     = "https://github.com" + assetPathPrefix
	maxChecksumBytes = 8 << 10
	maxAssetBytes    = 128 << 20
)

var versionPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

type verifiedAsset struct {
	address string
	digest  [sha256.Size]byte
}

func stableVersion(tag string) ([3]uint64, bool) {
	var version [3]uint64
	match := versionPattern.FindStringSubmatch(tag)
	if match == nil {
		return version, false
	}
	for i := range version {
		value, err := strconv.ParseUint(match[i+1], 10, 64)
		if err != nil {
			return version, false
		}
		version[i] = value
	}
	return version, true
}

func (s *Service) latestRelease(ctx context.Context) releaseResult {
	tag, err := s.latestTag(ctx)
	if err != nil {
		return releaseResult{err: err}
	}
	result := releaseResult{tag: tag}
	if !newerVersion(tag, s.version) {
		return result
	}
	digest, err := s.packageDigest(ctx, tag)
	if err != nil {
		result.err = err
		return result
	}
	result.asset = verifiedAsset{address: assetBaseURL + tag + "/" + s.asset, digest: digest}
	return result
}

// Stop at the first redirect. Its versioned URL identifies the release, and
// the checksum body is only needed when the installed build can be upgraded.
func (s *Service) latestTag(ctx context.Context) (string, error) {
	client := *s.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := s.request(ctx, &client, releaseEndpoint)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		location, err := response.Location()
		if err != nil {
			return "", errors.New("GitHub release redirect has no valid location")
		}
		return checksumTag(location)
	default:
		return "", failedReleaseRequest(response)
	}
}

func checksumTag(location *url.URL) (string, error) {
	invalid := errors.New("GitHub release redirect must identify a stable release in this repository")
	if location.Scheme != "https" || location.Host != "github.com" || location.User != nil ||
		location.RawPath != "" || location.RawQuery != "" || location.ForceQuery || location.Fragment != "" {
		return "", invalid
	}
	path, ownRelease := strings.CutPrefix(location.Path, assetPathPrefix)
	tag, isChecksum := strings.CutSuffix(path, "/"+checksumsName)
	if _, stable := stableVersion(tag); !ownRelease || !isChecksum || !stable {
		return "", invalid
	}
	return tag, nil
}

func (s *Service) packageDigest(ctx context.Context, tag string) ([sha256.Size]byte, error) {
	var digest [sha256.Size]byte
	response, err := s.get(ctx, assetBaseURL+tag+"/"+checksumsName)
	if err != nil {
		return digest, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxChecksumBytes+1))
	if err != nil {
		return digest, fmt.Errorf("read GitHub release checksums: %w", err)
	}
	if len(body) > maxChecksumBytes {
		return digest, errors.New("GitHub release checksums are too large")
	}
	return selectDigest(string(body), s.asset)
}

func selectDigest(checksums, name string) ([sha256.Size]byte, error) {
	var digest [sha256.Size]byte
	matched := false
	for line := range strings.SplitSeq(checksums, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 2 || len(fields[0]) != sha256.Size*2 {
			return digest, errors.New("invalid GitHub release checksum entry")
		}
		if fields[1] != name {
			continue
		}
		if matched {
			return digest, errors.New("GitHub release contains duplicate checksums for this platform")
		}
		if _, err := hex.Decode(digest[:], []byte(fields[0])); err != nil {
			return digest, fmt.Errorf("decode GitHub release checksum: %w", err)
		}
		matched = true
	}
	if !matched {
		return digest, errors.New("GitHub release has no checksum for this platform")
	}
	return digest, nil
}

func (s *Service) get(ctx context.Context, address string) (*http.Response, error) {
	response, err := s.request(ctx, s.client, address)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, failedReleaseRequest(response)
	}
	return response, nil
}

func (s *Service) request(ctx context.Context, client *http.Client, address string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "animenow/"+s.version)
	response, err := client.Do(request)
	if err != nil {
		// Avoid logging a CDN URL with its temporary GitHub download token.
		var requestErr *url.Error
		if errors.As(err, &requestErr) {
			err = requestErr.Err
		}
		return nil, fmt.Errorf("request GitHub release: %w", err)
	}
	return response, nil
}

type releaseHTTPError struct {
	status     int
	retryAfter time.Duration
}

func (e *releaseHTTPError) Error() string {
	return fmt.Sprintf("GitHub release request returned HTTP %d", e.status)
}

func failedReleaseRequest(response *http.Response) *releaseHTTPError {
	header := strings.TrimSpace(response.Header.Get("Retry-After"))
	failure := &releaseHTTPError{status: response.StatusCode}
	if seconds, err := strconv.ParseUint(header, 10, 32); err == nil {
		failure.retryAfter = time.Duration(seconds) * time.Second
	} else if date, err := http.ParseTime(header); err == nil {
		failure.retryAfter = time.Until(date)
	}
	return failure
}

func checkRedirect(request *http.Request, via []*http.Request) error {
	if len(via) > 0 && len(via) <= 3 && via[0].URL.Host == "github.com" &&
		request.URL.Scheme == "https" && request.URL.User == nil {
		switch request.URL.Host {
		case "release-assets.githubusercontent.com", "objects.githubusercontent.com":
			return nil
		}
	}
	return errors.New("GitHub release redirect reached an untrusted target")
}

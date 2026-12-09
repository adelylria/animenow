package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const (
	repository       = "adelylria/animenow"
	releaseEndpoint  = "https://api.github.com/repos/" + repository + "/releases/latest"
	assetBaseURL     = "https://github.com/" + repository + "/releases/download/"
	maxReleaseBytes  = 1 << 20
	maxAssetBytes    = 128 << 20
	githubAPIVersion = "2022-11-28"
)

var versionPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

type githubRelease struct {
	Tag         string        `json:"tag_name"`
	Draft       bool          `json:"draft"`
	Prerelease  bool          `json:"prerelease"`
	PublishedAt string        `json:"published_at"`
	Assets      []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name    string `json:"name"`
	Address string `json:"browser_download_url"`
	State   string `json:"state"`
	Digest  string `json:"digest"`
	Size    int64  `json:"size"`
}

type verifiedAsset struct {
	address string
	size    int64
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
	var release githubRelease
	if err := s.readRelease(ctx, &release); err != nil {
		return releaseResult{err: err}
	}
	if _, stable := stableVersion(release.Tag); !stable || release.Draft || release.Prerelease || release.PublishedAt == "" {
		return releaseResult{err: errors.New("GitHub did not return a published stable release")}
	}
	result := releaseResult{tag: release.Tag}
	if newerVersion(release.Tag, s.version) {
		result.asset, result.err = selectAsset(release, s.asset)
	}
	return result
}

func (s *Service) readRelease(ctx context.Context, release *githubRelease) error {
	response, err := s.get(ctx, releaseEndpoint, "application/vnd.github+json")
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxReleaseBytes+1))
	if err != nil {
		return fmt.Errorf("read GitHub release: %w", err)
	}
	if len(body) > maxReleaseBytes {
		return errors.New("GitHub release metadata is too large")
	}
	if err := json.Unmarshal(body, release); err != nil {
		return fmt.Errorf("decode GitHub release: %w", err)
	}
	return nil
}

func selectAsset(release githubRelease, name string) (verifiedAsset, error) {
	var target *githubAsset
	for i := range release.Assets {
		asset := &release.Assets[i]
		if asset.Name == name {
			if target != nil {
				return verifiedAsset{}, errors.New("GitHub release contains duplicate assets")
			}
			target = asset
		}
	}
	if target == nil {
		return verifiedAsset{}, errors.New("GitHub release has no package for this platform")
	}
	expectedAddress := assetBaseURL + release.Tag + "/" + name
	if target.Address != expectedAddress || target.State != "uploaded" || target.Size < 1 || target.Size > maxAssetBytes {
		return verifiedAsset{}, errors.New("invalid GitHub release asset")
	}
	hexDigest, ok := strings.CutPrefix(target.Digest, "sha256:")
	if !ok || len(hexDigest) != sha256.Size*2 {
		return verifiedAsset{}, errors.New("GitHub release asset has no SHA-256 digest")
	}
	asset := verifiedAsset{address: expectedAddress, size: target.Size}
	if _, err := hex.Decode(asset.digest[:], []byte(hexDigest)); err != nil {
		return verifiedAsset{}, errors.New("invalid GitHub release asset digest")
	}
	return asset, nil
}

func (s *Service) get(ctx context.Context, address, accept string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", accept)
	request.Header.Set("User-Agent", "animenow/"+s.version)
	if address == releaseEndpoint {
		request.Header.Set("X-GitHub-Api-Version", githubAPIVersion)
	}
	response, err := s.client.Do(request)
	if err != nil {
		// Avoid logging a CDN URL with its temporary GitHub download token.
		var requestErr *url.Error
		if errors.As(err, &requestErr) {
			err = requestErr.Err
		}
		return nil, fmt.Errorf("request GitHub release: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fmt.Errorf("GitHub release request returned HTTP %d", response.StatusCode)
	}
	return response, nil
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

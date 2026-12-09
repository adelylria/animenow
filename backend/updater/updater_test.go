package updater

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"
)

const (
	testAsset   = "animenow-windows-amd64.exe"
	testCurrent = "v1.2.0"
	testLatest  = "v1.10.0"
)

type testTransport func(*http.Request) (*http.Response, error)

func (transport testTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return transport(req)
}

func testService(transport testTransport) *Service {
	return &Service{
		client:  &http.Client{Transport: transport, CheckRedirect: checkRedirect},
		version: testCurrent,
		asset:   testAsset,
	}
}

func fixtureRelease(tag, body string) githubRelease {
	return githubRelease{
		Tag:         tag,
		PublishedAt: "2026-12-09T12:00:00Z",
		Assets: []githubAsset{{
			Name:    testAsset,
			Address: assetBaseURL + tag + "/" + testAsset,
			State:   "uploaded",
			Digest:  fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(body))),
			Size:    int64(len(body)),
		}},
	}
}

func testResponse(body io.Reader, length int64) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(body), ContentLength: length}
}

func releaseResponse(release githubRelease) (*http.Response, error) {
	body, err := json.Marshal(release)
	if err != nil {
		return nil, err
	}
	return testResponse(bytes.NewReader(body), int64(len(body))), nil
}

func testCheckRequest() wailsupdater.CheckRequest {
	return wailsupdater.CheckRequest{CurrentVersion: testCurrent, Platform: "windows", Arch: "amd64"}
}

func TestDevelopmentBuildStaysOffline(t *testing.T) {
	service := testService(func(req *http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("unexpected network request: %s", req.URL)
	})
	service.version = "dev"
	status, err := service.Check(t.Context())
	if err != nil || status.CurrentVersion != "dev" || status.Supported || status.Available {
		t.Fatalf("Check = %+v, %v", status, err)
	}
}

func TestCheckCachesAndSuppliesLatestVerifiedPackage(t *testing.T) {
	const payload = "animenow package"
	const cdn = "https://release-assets.githubusercontent.com/package"
	release := fixtureRelease(testLatest, payload)
	var checks, downloads atomic.Int32
	service := testService(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case releaseEndpoint:
			checks.Add(1)
			return releaseResponse(release)
		case release.Assets[0].Address:
			return &http.Response{
				StatusCode: http.StatusFound,
				Header:     http.Header{"Location": {cdn}},
				Body:       http.NoBody,
			}, nil
		case cdn:
			downloads.Add(1)
			return testResponse(strings.NewReader(payload), int64(len(payload))), nil
		default:
			return nil, fmt.Errorf("unexpected address %s", req.URL)
		}
	})
	status, err := service.Check(t.Context())
	if err != nil || !status.Supported || !status.Available || status.LatestVersion != testLatest {
		t.Fatalf("Check = %+v, %v", status, err)
	}
	provider := service.Provider()
	selected, err := provider.Check(t.Context(), testCheckRequest())
	if err != nil || selected == nil || selected.Version != testLatest || selected.Artifact.Filename != testAsset {
		t.Fatalf("Provider.Check = %+v, %v", selected, err)
	}
	hash := sha256.Sum256([]byte(payload))
	if selected.Verification == nil || selected.Verification.DigestAlgo != "sha256" || !bytes.Equal(selected.Verification.Digest, hash[:]) {
		t.Fatalf("Wails did not receive the GitHub digest: %+v", selected.Verification)
	}
	if count := checks.Load(); count != 1 {
		t.Fatalf("release requests = %d, want the cached check", count)
	}
	var dst strings.Builder
	err = provider.Download(t.Context(), selected, &dst, func(_, _ int64) {})
	if err != nil || dst.String() != payload || checks.Load() != 2 || downloads.Load() != 1 {
		t.Fatalf("Download = %q, %v; checks = %d; downloads = %d", dst.String(), err, checks.Load(), downloads.Load())
	}
}

func TestReleaseRejectsUnsafePackageMetadata(t *testing.T) {
	cases := map[string]func(*githubRelease){
		"missing digest": func(r *githubRelease) { r.Assets[0].Digest = "" },
		"bad digest":     func(r *githubRelease) { r.Assets[0].Digest = "sha256:" + strings.Repeat("x", 64) },
		"wrong repo": func(r *githubRelease) {
			r.Assets[0].Address = strings.Replace(r.Assets[0].Address, repository, "others/animenow", 1)
		},
		"over maximum": func(r *githubRelease) { r.Assets[0].Size = maxAssetBytes + 1 },
		"duplicate":    func(r *githubRelease) { r.Assets = append(r.Assets, r.Assets[0]) },
		"unpublished":  func(r *githubRelease) { r.PublishedAt = "" },
		"prerelease":   func(r *githubRelease) { r.Prerelease = true },
	}
	for name, modify := range cases {
		t.Run(name, func(t *testing.T) {
			release := fixtureRelease(testLatest, "animenow package")
			modify(&release)
			service := testService(func(*http.Request) (*http.Response, error) {
				return releaseResponse(release)
			})
			if status, err := service.Check(t.Context()); err == nil || status.Available {
				t.Fatalf("Check = %+v, %v", status, err)
			}
		})
	}
}

func TestDownloadRejectsChangedVersionAndDigest(t *testing.T) {
	cases := map[string]githubRelease{
		"superseded": fixtureRelease("v1.11.0", "new package"),
		"downgrade":  fixtureRelease("v1.1.9", "old package"),
		"retagged":   fixtureRelease(testLatest, "other package"),
	}
	for name, changed := range cases {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			service := testService(func(req *http.Request) (*http.Response, error) {
				if req.URL.String() != releaseEndpoint {
					return nil, fmt.Errorf("incorrectly started an asset download: %s", req.URL)
				}
				if calls.Add(1) == 1 {
					return releaseResponse(fixtureRelease(testLatest, "first package"))
				}
				return releaseResponse(changed)
			})
			provider := service.Provider()
			selected, err := provider.Check(t.Context(), testCheckRequest())
			if err != nil {
				t.Fatal(err)
			}
			err = provider.Download(t.Context(), selected, io.Discard, func(_, _ int64) {})
			if !errors.Is(err, ErrChanged) {
				t.Fatalf("Download = %v, want %v", err, ErrChanged)
			}
		})
	}
}

func TestPackageDownloadRejectsUnexpectedRedirect(t *testing.T) {
	release := fixtureRelease(testLatest, "animenow package")
	service := testService(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case releaseEndpoint:
			return releaseResponse(release)
		case release.Assets[0].Address:
			return &http.Response{
				StatusCode: http.StatusFound,
				Header:     http.Header{"Location": {"https://downloads.invalid/animenow.exe"}},
				Body:       http.NoBody,
			}, nil
		default:
			return nil, fmt.Errorf("followed the unexpected URL %s", req.URL)
		}
	})
	provider := service.Provider()
	selected, err := provider.Check(t.Context(), testCheckRequest())
	if err != nil {
		t.Fatal(err)
	}
	err = provider.Download(t.Context(), selected, io.Discard, func(_, _ int64) {})
	if err == nil || !strings.Contains(err.Error(), "untrusted target") {
		t.Fatalf("Download = %v, want redirect rejection", err)
	}
}

func TestWailsRejectsAssetWithWrongDigest(t *testing.T) {
	const wanted, corrupted = "safe package", "evil package"
	release := fixtureRelease(testLatest, wanted)
	service := testService(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case releaseEndpoint:
			return releaseResponse(release)
		case release.Assets[0].Address:
			return testResponse(strings.NewReader(corrupted), int64(len(corrupted))), nil
		default:
			return nil, fmt.Errorf("unexpected address %s", req.URL)
		}
	})
	engine := wailsupdater.New(noUpdateHost{})
	if err := engine.Init(wailsupdater.Config{
		CurrentVersion: testCurrent, Platform: "windows", Arch: "amd64",
		Providers: []wailsupdater.Provider{service.Provider()}, Window: wailsupdater.WindowNone,
	}); err != nil {
		t.Fatal(err)
	}
	if selected, err := engine.Check(t.Context()); err != nil || selected == nil {
		t.Fatalf("Check = %+v, %v", selected, err)
	}
	err := engine.DownloadAndInstall(t.Context())
	if err == nil || !strings.Contains(err.Error(), "digest mismatch") {
		t.Fatalf("DownloadAndInstall = %v, want digest mismatch", err)
	}
}

type noUpdateHost struct{}

func (noUpdateHost) Emit(string, ...any) bool { return false }
func (noUpdateHost) Quit()                    {}
func (noUpdateHost) OnEvent(string, func(any)) func() {
	return func() {}
}
func (noUpdateHost) OpenWindow(wailsupdater.WindowOptions) wailsupdater.WindowHandle {
	return nil
}

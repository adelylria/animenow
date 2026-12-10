package updater

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"
)

const (
	testAsset   = "animenow-windows-amd64.exe"
	testCurrent = "v1.2.0"
	testLatest  = "v1.10.0"
)

type testTransport func(*http.Request) (*http.Response, error)

func (transport testTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet || req.URL.Host == "api.github.com" || req.Header.Get("Authorization") != "" {
		return nil, fmt.Errorf("unexpected authenticated, REST or non-GET request: %s %s", req.Method, req.URL)
	}
	response, err := transport(req)
	if response != nil {
		response.Request = req
	}
	return response, err
}

func testService(transport testTransport) *Service {
	service := New()
	service.client.Transport = transport
	service.version = testCurrent
	service.asset = testAsset
	return service
}

func testResponse(body io.Reader, length int64) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(body), ContentLength: length}
}

func testText(body string) *http.Response {
	return testResponse(strings.NewReader(body), int64(len(body)))
}

func testRedirect(location string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusFound,
		Header:     http.Header{"Location": {location}},
		Body:       http.NoBody,
	}
}

func testTaggedChecksum(tag string) string {
	return assetBaseURL + tag + "/" + checksumsName
}

func testChecksum(payload string) string {
	return fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(payload)), testAsset)
}

func testCheckRequest() wailsupdater.CheckRequest {
	return wailsupdater.CheckRequest{CurrentVersion: testCurrent, Platform: "windows", Arch: "amd64"}
}

// testSelect returns the release that Wails selects through the provider.
func testSelect(t *testing.T, service *Service) (wailsupdater.Provider, *wailsupdater.Release) {
	t.Helper()
	provider := service.Provider()
	selected, err := provider.Check(t.Context(), testCheckRequest())
	if err != nil || selected == nil {
		t.Fatalf("Provider.Check = %+v, %v", selected, err)
	}
	return provider, selected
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
	const checksumCDN = "https://release-assets.githubusercontent.com/checksums"
	const packageCDN = "https://objects.githubusercontent.com/package"
	var checks, manifests, downloads atomic.Int32
	service := testService(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case releaseEndpoint:
			checks.Add(1)
			return testRedirect(strings.TrimPrefix(testTaggedChecksum(testLatest), "https://github.com")), nil
		case testTaggedChecksum(testLatest):
			return testRedirect(checksumCDN), nil
		case checksumCDN:
			manifests.Add(1)
			return testText(testChecksum(payload)), nil
		case assetBaseURL + testLatest + "/" + testAsset:
			return testRedirect(packageCDN), nil
		case packageCDN:
			downloads.Add(1)
			return testResponse(strings.NewReader(payload), -1), nil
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
		t.Fatalf("Wails did not receive the published digest: %+v", selected.Verification)
	}
	if selected.Artifact.Size != 0 {
		t.Fatalf("artifact size = %d, want unknown", selected.Artifact.Size)
	}
	if checks.Load() != 1 || manifests.Load() != 1 {
		t.Fatalf("initial requests = %d release and %d checksum, want one of each", checks.Load(), manifests.Load())
	}
	var dst strings.Builder
	err = provider.Download(t.Context(), selected, &dst, func(_, _ int64) {})
	if err != nil || dst.String() != payload || checks.Load() != 2 || manifests.Load() != 2 || downloads.Load() != 1 {
		t.Fatalf("Download = %q, %v; checks = %d; manifests = %d; downloads = %d",
			dst.String(), err, checks.Load(), manifests.Load(), downloads.Load())
	}
}

func TestCurrentOrOlderReleaseSkipsChecksumDownload(t *testing.T) {
	for _, tag := range []string{testCurrent, "v1.1.9"} {
		t.Run(tag, func(t *testing.T) {
			service := testService(func(req *http.Request) (*http.Response, error) {
				if req.URL.String() != releaseEndpoint {
					return nil, fmt.Errorf("fetched a checksum without an update: %s", req.URL)
				}
				return testRedirect(testTaggedChecksum(tag)), nil
			})
			status, err := service.Check(t.Context())
			if err != nil || status.Available || status.LatestVersion != tag {
				t.Fatalf("Check = %+v, %v", status, err)
			}
		})
	}
}

func TestReleaseCheckCachesGitHubBackoff(t *testing.T) {
	before := time.Now()
	var calls atomic.Int32
	service := testService(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != releaseEndpoint {
			return nil, fmt.Errorf("unexpected address %s", req.URL)
		}
		calls.Add(1)
		return &http.Response{
			StatusCode: http.StatusTooManyRequests,
			Header:     http.Header{"Retry-After": {"120"}},
			Body:       http.NoBody,
		}, nil
	})
	for range 2 {
		status, err := service.Check(t.Context())
		if err == nil || status.Available {
			t.Fatalf("Check = %+v, %v", status, err)
		}
	}
	if count := calls.Load(); count != 1 {
		t.Fatalf("release requests = %d, want one while GitHub is throttling", count)
	}
	if service.expires.Before(before.Add(2 * time.Minute)) {
		t.Fatal("the failed check was not cached for the Retry-After interval")
	}
	if result := service.lookup(t.Context(), true); result.err == nil || calls.Load() != 1 {
		t.Fatal("a refresh bypassed the cached GitHub backoff")
	}
}

func TestReleaseRejectsUnsafeDiscoveryRedirects(t *testing.T) {
	cases := map[string]string{
		"wrong host":     "https://downloads.invalid/checksums.txt",
		"wrong repo":     strings.Replace(testTaggedChecksum(testLatest), repository, "others/animenow", 1),
		"prerelease":     testTaggedChecksum(testLatest + "-rc.1"),
		"wrong filename": assetBaseURL + testLatest + "/" + testAsset,
		"insecure URL":   strings.Replace(testTaggedChecksum(testLatest), "https:", "http:", 1),
		"query":          testTaggedChecksum(testLatest) + "?untrusted=1",
		"CDN skips tag":  "https://release-assets.githubusercontent.com/checksums",
	}
	for name, location := range cases {
		t.Run(name, func(t *testing.T) {
			var followups atomic.Int32
			service := testService(func(req *http.Request) (*http.Response, error) {
				if req.URL.String() != releaseEndpoint {
					followups.Add(1)
					return nil, fmt.Errorf("followed the unexpected URL %s", req.URL)
				}
				return testRedirect(location), nil
			})
			status, err := service.Check(t.Context())
			if err == nil || status.Available || followups.Load() != 0 {
				t.Fatalf("Check = %+v, %v; followed %d unexpected redirects", status, err, followups.Load())
			}
		})
	}
}

func TestReleaseRejectsInvalidChecksums(t *testing.T) {
	checksum := testChecksum("animenow package")
	cases := map[string]string{
		"no package":    strings.Replace(checksum, testAsset, "checksums.txt", 1),
		"short digest":  checksum[1:],
		"invalid hex":   "x" + checksum[1:],
		"duplicate":     checksum + checksum,
		"oversized":     checksum + strings.Repeat("x", maxChecksumBytes),
		"untrusted URL": strings.Replace(checksum, testAsset, "https://downloads.invalid/"+testAsset, 1),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			service := testService(func(req *http.Request) (*http.Response, error) {
				switch req.URL.String() {
				case releaseEndpoint:
					return testRedirect(testTaggedChecksum(testLatest)), nil
				case testTaggedChecksum(testLatest):
					return testText(body), nil
				default:
					return nil, fmt.Errorf("unexpected address %s", req.URL)
				}
			})
			if status, err := service.Check(t.Context()); err == nil || status.Available {
				t.Fatalf("Check = %+v, %v", status, err)
			}
		})
	}
}

func TestDownloadRejectsChangedVersionAndDigest(t *testing.T) {
	cases := map[string]struct{ tag, body string }{
		"superseded": {"v1.11.0", "new package"},
		"downgrade":  {"v1.1.9", "old package"},
		"retagged":   {testLatest, "other package"},
	}
	for name, changed := range cases {
		t.Run(name, func(t *testing.T) {
			provider, selected := testSelect(t, testService(testChangedRelease(changed.tag, changed.body)))
			err := provider.Download(t.Context(), selected, io.Discard, func(_, _ int64) {})
			if !errors.Is(err, ErrChanged) {
				t.Fatalf("Download = %v, want %v", err, ErrChanged)
			}
		})
	}
}

// testChangedRelease publishes testLatest on the first release check and the
// given tag and package afterwards, as if the release moved before the download.
func testChangedRelease(tag, body string) testTransport {
	var calls atomic.Int32
	return func(req *http.Request) (*http.Response, error) {
		address := req.URL.String()
		if address == releaseEndpoint {
			if calls.Add(1) == 1 {
				return testRedirect(testTaggedChecksum(testLatest)), nil
			}
			return testRedirect(testTaggedChecksum(tag)), nil
		}
		if calls.Load() == 1 && address == testTaggedChecksum(testLatest) {
			return testText(testChecksum("first package")), nil
		}
		if calls.Load() == 2 && address == testTaggedChecksum(tag) {
			return testText(testChecksum(body)), nil
		}
		return nil, fmt.Errorf("incorrectly started an asset download: %s", req.URL)
	}
}

func TestReleaseAssetsRejectUnexpectedCDN(t *testing.T) {
	for _, name := range []string{checksumsName, testAsset} {
		t.Run(name, func(t *testing.T) {
			unsafeURL := assetBaseURL + testLatest + "/" + name
			var followed atomic.Bool
			service := testService(func(req *http.Request) (*http.Response, error) {
				switch req.URL.String() {
				case releaseEndpoint:
					return testRedirect(testTaggedChecksum(testLatest)), nil
				case unsafeURL:
					return testRedirect("https://downloads.invalid/" + name), nil
				case testTaggedChecksum(testLatest):
					return testText(testChecksum("animenow package")), nil
				default:
					followed.Store(true)
					return nil, fmt.Errorf("followed the unexpected URL %s", req.URL)
				}
			})
			var err error
			if name == testAsset {
				provider, selected := testSelect(t, service)
				err = provider.Download(t.Context(), selected, io.Discard, func(_, _ int64) {})
			} else {
				_, err = service.Provider().Check(t.Context(), testCheckRequest())
			}
			if err == nil || followed.Load() {
				t.Fatalf("expected rejection before contacting the untrusted CDN; error = %v, followed = %v", err, followed.Load())
			}
		})
	}
}

func TestDownloadRejectsInvalidLength(t *testing.T) {
	const payload = "safe package"
	cases := map[string]int64{
		"exceeds limit": maxAssetBytes + 1,
		"short body":    int64(len(payload) + 1),
		"long body":     int64(len(payload) - 1),
	}
	for name, contentLength := range cases {
		t.Run(name, func(t *testing.T) {
			service := testService(func(req *http.Request) (*http.Response, error) {
				switch req.URL.String() {
				case releaseEndpoint:
					return testRedirect(testTaggedChecksum(testLatest)), nil
				case testTaggedChecksum(testLatest):
					return testText(testChecksum(payload)), nil
				case assetBaseURL + testLatest + "/" + testAsset:
					return testResponse(strings.NewReader(payload), contentLength), nil
				default:
					return nil, fmt.Errorf("unexpected address %s", req.URL)
				}
			})
			provider, selected := testSelect(t, service)
			var dst strings.Builder
			if err := provider.Download(t.Context(), selected, &dst, func(_, _ int64) {}); err == nil {
				t.Fatal("accepted a package that did not match its Content-Length")
			}
			if contentLength > maxAssetBytes && dst.Len() != 0 {
				t.Fatal("wrote an oversized package to disk")
			}
		})
	}
}

func TestWailsRejectsAssetWithWrongDigest(t *testing.T) {
	const wanted, corrupted = "safe package", "evil package"
	service := testService(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case releaseEndpoint:
			return testRedirect(testTaggedChecksum(testLatest)), nil
		case testTaggedChecksum(testLatest):
			return testText(testChecksum(wanted)), nil
		case assetBaseURL + testLatest + "/" + testAsset:
			return testText(corrupted), nil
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

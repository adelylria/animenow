package providerhttp

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestMEGAPrefixRejectsForeignURLsAndQuota(t *testing.T) {
	var calls int
	client := withTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if strings.HasSuffix(r.URL.Path, "/failed/0-15") {
			return httpResult(509, ""), nil
		}
		return httpResult(200, "excess bytes are not a valid prefix"), nil
	})
	for _, invalid := range []string{"https://example.org/copy", "https://gfs1.userstorage.mega.co.nz.example.org/token", "https://gfs.userstorage.mega.co.nz:9000/file", "http://gfs.userstorage.mega.co.nz/file"} {
		if _, err := client.MEGAPrefix(t.Context(), invalid); err == nil {
			t.Fatalf("accepted %s", invalid)
		}
	}
	if calls != 0 {
		t.Fatal("untrusted URL reached transport")
	}
	if _, err := client.MEGAPrefix(t.Context(), "https://gfs.userstorage.mega.co.nz/ignored-range"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unbounded response accepted, err=%v", err)
	}
	for _, address := range []string{"https://gfs.userstorage.mega.co.nz/failed", "https://gfs2.userstorage.mega.co.nz/second"} {
		if _, err := client.MEGAPrefix(t.Context(), address); !errors.Is(err, ErrRateLimited) {
			t.Fatalf("quota ignored, err=%v", err)
		}
	}
	if calls != 2 {
		t.Fatal("sent new transfer during quota cooldown")
	}
}

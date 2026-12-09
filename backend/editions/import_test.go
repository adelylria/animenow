package editions

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

const (
	page18 = "https://jkanime.net/black-clover-tv/18/"
	file18 = "https://mega.nz/embed/TEST0018#AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (r roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return r(req) }

func response(req *http.Request, code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: req}
}

func fetchHTML(page, html string) ([]Edition, error) {
	return importPage(context.Background(), page, roundTrip(func(req *http.Request) (*http.Response, error) {
		return response(req, 200, html), nil
	}))
}

// Minimal selector in the format served on JKAnime's Black Clover episode page.
// The labels and their numeric IDs must be joined for this specific page.
const jkFixture = `<div id="marcar_visto" data-title="Black Clover (TV)" data-anime="black-clover-tv" data-numero="18"></div>
<select id="deflang"><option value="1">Español latino</option><option value="3">Japones Sub. Español</option></select>
<script>
var servers = [
 {"server":"Mega","lang":1,"remote":"%s"},
 {"server":"Mega","lang":3,"remote":"%s"},
 {"server":"Mega","lang":3,"remote":"%s"}
];
</script>`

func TestJKPlaybackRejectsConflictingAudioForOneFile(t *testing.T) {
	value := base64.StdEncoding.EncodeToString([]byte(file18))
	doc, err := html.Parse(strings.NewReader(fmt.Sprintf(jkFixture, value, value, value)))
	if err != nil {
		t.Fatal(err)
	}
	items, err := JKEpisodeEditions(doc, "Black Clover", "black-clover-tv", "18")
	if err != nil || len(items) != 0 {
		t.Fatalf("ambiguous audio yielded %d editions, err=%v", len(items), err)
	}
}

func TestJKSelectorAndManualIdentity(t *testing.T) {
	other := base64.StdEncoding.EncodeToString([]byte(strings.Replace(file18, "TEST0018", "OTHER123", 1)))
	right := base64.StdEncoding.EncodeToString([]byte(file18 + "\n"))
	fixture := fmt.Sprintf(jkFixture, other, right, right)
	got, err := fetchHTML(page18, fixture)
	if err != nil || len(got) != 1 {
		t.Fatalf("import got %d candidates, err %v", len(got), err)
	}
	e := got[0]
	if e.Series != "Black Clover" || e.Episode != "18" || e.Audio != "ja" || e.Language != "es" ||
		e.Host.URL != strings.Replace(file18, "/embed/", "/file/", 1) || e.PageURL != page18 {
		t.Fatal("incorrect edition or host")
	}
	again, err := fetchHTML(strings.TrimSuffix(page18, "/"), fixture)
	if err != nil || len(again) != 1 || again[0] != e {
		t.Fatalf("reimport changed edition: %v", err)
	}
	m, err := Manual(" Black   Clover ", "18", "ca", file18)
	if err != nil || m.SeriesID != e.SeriesID || m.SeriesID != "black-clover" || m.ID == e.ID {
		t.Fatalf("manual series/episode identity: %v", err)
	}
	_, err = fetchHTML(page18, strings.Replace(fixture, "Japones Sub. Español", "Español", 1))
	if err == nil || !strings.Contains(err.Error(), "no identifica") {
		t.Fatalf("unlabeled audio accepted: %v", err)
	}
	_, err = fetchHTML(page18, strings.ReplaceAll(fixture, right, "INVALID"))
	if err == nil || !strings.Contains(err.Error(), "no ofrece") {
		t.Fatalf("removed link accepted: %v", err)
	}
}

func TestFansubsVersionAndDecimalNumber(t *testing.T) {
	const html = `<div data-version-slug="one-piece/yohoho-scanlation" data-version-id="4219"></div>
<div id="version-content-4000"><div data-file-id="9999" data-title-short="Capítol 1162: Una altra versió"></div></div>
<div id="version-content-4219">
  <div data-file-id="16461" data-title-short="Capítol 1092,5: Projecció"></div>
  <div data-file-id="20856" data-title-short="Capítol 1162: Una onada"></div>
</div>`
	const list = fansubsOrigin + fansubsPath
	all, err := fetchHTML(list, html)
	if err != nil || len(all) != 2 || all[0].Episode != "1092.5" || all[1].Episode != "1162" ||
		all[1].Host.URL != fansubsOrigin+"/embed/20856" || all[1].Language != "ca" {
		t.Fatalf("wrong version, file or numbering: %v", err)
	}
	one, err := fetchHTML(list+"?f=20856", html)
	if err != nil || len(one) != 1 || one[0].ID != all[1].ID || one[0].ID == all[0].ID {
		t.Fatalf("incorrect copy identity: %v", err)
	}
	if _, err := fetchHTML(list+"?f=9999", html); err == nil {
		t.Fatal("foreign fansub accepted")
	}
}

func TestImportsRestrictPageAndRedirects(t *testing.T) {
	for _, page := range []string{
		"http://jkanime.net/black-clover-tv/18/", "https://jkanime.net.example.com/anime/1",
		"https://user@jkanime.net/anime/1", "https://jkanime.net:8443/anime/1",
		"https://jkanime.net/anime/1/?url=abc", "https://jkanime.net/anime/%31", "https://jkanime.net/anime/1#fragment",
		fansubsOrigin + fansubsPath + "?f=333&f=334", fansubsOrigin + "/embed/20856",
	} {
		_, err := importPage(t.Context(), page, roundTrip(func(req *http.Request) (*http.Response, error) {
			t.Fatal("unexpected network request")
			return nil, nil
		}))
		if err == nil {
			t.Fatalf("accepted invalid page %s", page)
		}
	}
	for _, location := range []string{"https://example.com/", "http://127.0.0.1/", "/black-clover-tv/19/", "/admin"} {
		count := 0
		_, err := importPage(t.Context(), page18, roundTrip(func(req *http.Request) (*http.Response, error) {
			count++
			res := response(req, 302, "")
			res.Header.Set("Location", location)
			return res, nil
		}))
		if err == nil || count != 1 {
			t.Fatalf("followed redirect to %s", location)
		}
	}
	seen := 0
	_, err := importPage(t.Context(), page18, roundTrip(func(req *http.Request) (*http.Response, error) {
		seen++
		if seen == 1 {
			res := response(req, 301, "")
			res.Header.Set("Location", strings.TrimSuffix(req.URL.Path, "/"))
			return res, nil
		}
		return response(req, 403, ""), nil
	}))
	if seen != 2 || err == nil || !strings.Contains(err.Error(), "403") || !strings.Contains(err.Error(), "manual") {
		t.Fatalf("canonical redirect and manual fallback: %v", err)
	}
}

func TestManualValidatesHostAndFragment(t *testing.T) {
	for _, host := range []string{
		strings.Replace(file18, "mega.nz", "mega.nz.example.org", 1),
		strings.Replace(file18, "mega.nz", "mega.nz:443", 1),
		strings.Replace(file18, "mega.nz", "test@mega.nz", 1),
		strings.Replace(file18, "/embed/", "/folder/", 1),
		strings.Replace(file18, "#", "?x=1#", 1), file18[:len(file18)-1],
	} {
		if _, err := Manual("One Piece", "1", "es", host); err == nil || strings.Contains(err.Error(), "#") {
			t.Fatal("invalid public file accepted or link leaked in error")
		}
	}
}

// Run with ANIMENOW_LIVE=1 to check current external selectors. A change at the
// provider fails this opt-in check without making the offline suite flaky.
func TestPublicListings(t *testing.T) {
	if os.Getenv("ANIMENOW_LIVE") != "1" {
		t.Skip("set ANIMENOW_LIVE=1 to connect to public catalog pages")
	}
	for _, tc := range []struct{ page, kind, number string }{
		{"https://jkanime.net/one-piece/1162", "mega", "1162"},
		{"https://jkanime.net/black-clover-tv/17/", "mega", "17"},
		{page18, "mega", "18"},
		{"https://jkanime.net/black-clover-tv/19/", "mega", "19"},
		{"https://jkanime.net/one-piece/1160", "mega", "1160"},
		{"https://jkanime.net/one-piece/1164", "mega", "1164"},
		{fansubsOrigin + fansubsPath + "?f=20856", "iframe", "1162"},
		{fansubsOrigin + fansubsPath + "?f=16457", "iframe", "1089"},
	} {
		t.Run(tc.kind+"/"+tc.number, func(t *testing.T) {
			rows, err := Import(t.Context(), tc.page)
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range rows {
				if row.Host.Kind == tc.kind && row.Episode == tc.number {
					return
				}
			}
			t.Fatal("expected episode and host missing from public selector")
		})
	}
}

package playback

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

func TestLookupChecksTitleDateLanguageAndMEGA(t *testing.T) {
	key := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	attributes := append([]byte(`MEGA{"n":"Episode 1.mp4"}`), make([]byte, 7)...)
	block, _ := aes.NewCipher(make([]byte, 16))
	cipher.NewCBCEncrypter(block, make([]byte, 16)).CryptBlocks(attributes, attributes)
	prefix := []byte("\x00\x00\x00\x20ftypisom\x00\x00\x00\x01")
	cipher.NewCTR(block, make([]byte, 16)).XORKeyStream(prefix, prefix)
	remote := func(id string) string {
		return base64.StdEncoding.EncodeToString([]byte("https://mega.nz/embed/" + id + "#" + key))
	}
	series := `<div class="anime_info"><h3>Example (TV)</h3></div><li rel="tipo"><span>Tipo:</span> Serie</li><li><span> Emitido: </span> Martes, 03 de Octubre de 2017</li>`
	ep := fmt.Sprintf(`<div id="marcar_visto" data-anime="example-tv" data-numero="1" data-title="Example (TV)"></div>
		<select id="deflang"><option value="1">Español latino</option><option value="2">Japones Sub. Español</option><option value="3">Inglés</option></select>
		<script>var servers = [{"server":"Mega","lang":1,"remote":"%s"},{"server":"Mega","lang":2,"remote":"%s"},{"server":"Mega","lang":3,"remote":"%s"}];</script>`,
		remote("DUBLADO1"), remote("VOSUBS01"), remote("OTHER000"))
	var calls int
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		calls++
		switch r.URL.Path {
		case "/example/":
			return 404, ""
		case "/example-tv/":
			return 200, series
		case "/example-tv/1/":
			return 200, ep
		case "/cs":
			body, _ := io.ReadAll(r.Body)
			if r.Method != "POST" || bytes.Contains(body, []byte(key)) || bytes.Contains(body, []byte("OTHER000")) {
				t.Error("metadata request exposed key or selected wrong language")
			}
			return 200, fmt.Sprintf(`[{"s":100,"at":"%s","g":"https://gfs1.userstorage.mega.co.nz/test"}]`, base64.RawURLEncoding.EncodeToString(attributes))
		case "/test/0-15":
			return 200, string(prefix)
		default:
			t.Errorf("unexpected request %s", r.URL)
			return 404, ""
		}
	}))
	anime := catalog.Anime{Title: "Example", StartDate: "2017-10-03", Format: "TV"}
	for range 2 {
		entries, err := Lookup(t.Context(), client, anime, "1")
		if err != nil || len(entries) != 2 || entries[0].Audio != "es-419" || entries[0].Language != "" || entries[1].Language != "es" || entries[1].Audio != "ja" {
			t.Fatalf("unexpected editions: count=%d, err=%v", len(entries), err)
		}
	}
	// The same title a year apart names another series.
	anime.StartDate = "2018-10-03"
	found, err := Lookup(t.Context(), client, anime, "1")
	if err != nil || len(found) != 0 || calls != 6 {
		t.Fatalf("mismatched series or repeated request: %d editions, %d calls, %v", len(found), calls, err)
	}
	foreign, _, _ := fileKey(base64.RawURLEncoding.EncodeToString(append(bytes.Repeat([]byte{1}, 16), make([]byte, 16)...)))
	if mp4Attributes(base64.RawURLEncoding.EncodeToString(attributes), foreign) {
		t.Fatal("foreign key accepted")
	}
}

func TestPublishedMatchesDemonCrestAcrossCatalogs(t *testing.T) {
	const form = `<div class="anime_info"><h3>Demons&#039; Crest</h3></div><li rel="tipo">Tipo: ONA</li>
		<li>Emitido: Viernes, 06 de Noviembre de 2026</li><meta name="csrf-token" content="form">
		<script>const url='https://jkanime.net/ajax/episodes/42/'</script>
		<a id="uep" href="https://jkanime.net/demons-crest/6/">Latest</a>`
	const first = `{"current_page":1,"last_page":1,"per_page":16,"total":6,"data":[
		{"id":11,"number":1},{"id":12,"number":2},{"id":13,"number":3},
		{"id":14,"number":4},{"id":15,"number":5},{"id":16,"number":6}]}`
	remote := base64.StdEncoding.EncodeToString([]byte("https://mega.nz/embed/VOSUBS01#" + strings.Repeat("A", 43)))
	episode := fmt.Sprintf(`<div id="marcar_visto" data-anime="demons-crest" data-numero="1" data-title="Demons&#039; Crest"></div>
		<select id="deflang"><option value="1">Japones Sub. Español</option></select>
		<script>var servers = [{"server":"Mega","lang":1,"remote":"%s"}];</script>`, remote)
	anime := catalog.Anime{ID: "50851", Title: "Demon's Crest", StartDate: "2026-11-06", Format: "TV"}
	requests := map[string]int{}
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		requests[r.URL.Path]++
		switch r.URL.Path {
		case "/demons-crest/":
			return http.StatusOK, form
		case "/ajax/episodes/42/1":
			return http.StatusOK, first
		case "/demons-crest/1/":
			return http.StatusOK, episode
		default:
			return http.StatusNotFound, ""
		}
	}))
	total, err := PublishedTotal(t.Context(), client, anime)
	if err != nil || !total.IndexKnown || total.Total != 6 || total.SeriesMissing {
		t.Fatalf("published total %+v, %v", total, err)
	}
	page, err := Published(t.Context(), client, anime, 1, "")
	if err != nil || len(page.Episodes) != 6 || page.Latest != "6" || requests["/ajax/episodes/42/1"] != 1 {
		t.Fatalf("published page %+v, %v, requests %v", page, err, requests)
	}
	items, err := Advertised(t.Context(), client, anime, "1")
	if err != nil || len(items) != 1 || items[0].Series != "Demons' Crest" || items[0].Language != "es" {
		t.Fatalf("published editions: %d, %v", len(items), err)
	}

	for _, tc := range []struct {
		name        string
		replacement string
		text        string
	}{
		{name: "sequel", replacement: "Crest 2</h3>", text: "Crest</h3>"},
		{name: "different-year", replacement: "06 de Noviembre de 2027", text: "06 de Noviembre de 2026"},
		{name: "different-format", replacement: "Tipo: Película", text: "Tipo: ONA"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkDemonCrestMismatch(t, anime, strings.Replace(form, tc.text, tc.replacement, 1))
		})
	}
}

func checkDemonCrestMismatch(t *testing.T, anime catalog.Anime, form string) {
	t.Helper()
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		if r.URL.Path == "/demons-crest/" {
			return http.StatusOK, form
		}
		if strings.HasPrefix(r.URL.Path, "/ajax/") {
			t.Errorf("unmatched series queried its index at %s", r.URL.Path)
		}
		return http.StatusNotFound, ""
	}))
	total, err := PublishedTotal(t.Context(), client, anime)
	if err != nil || !total.SeriesMissing || total.IndexKnown {
		t.Fatalf("unexpected match %+v, %v", total, err)
	}
}

func TestLiveJKPlayback(t *testing.T) {
	if os.Getenv("ANIMENOW_LIVE") != "1" {
		t.Skip("live provider")
	}
	for _, test := range []struct{ title, date, number, id string }{
		{"One Piece", "1999-10-20", "1162", "uzZBTZib"},
		{"Black Clover", "2017-10-03", "17", "oKlijLLZ"},
	} {
		found, err := Lookup(t.Context(), providerhttp.New(nil), catalog.Anime{Title: test.title, StartDate: test.date, Format: "TV"}, test.number)
		ok := false
		for _, e := range found {
			if e.Audio == "ja" && e.Language == "es" && strings.Contains(e.Host.URL, "/"+test.id+"#") {
				ok = true
			}
		}
		if err != nil || !ok {
			t.Errorf("%s %s, editions=%d, err=%v", test.title, test.number, len(found), err)
		}
	}
}

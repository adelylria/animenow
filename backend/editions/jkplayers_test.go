package editions

import (
	"fmt"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

const embedRoot = "https://jkanime.net/jkplayer/"
const testParams = "?e=a.b_C-D&t=0123456789abcdef0123456789abcdef"
const tenguParams = "?u=MTIzX19jb3B5X19maW5pc2hlZA==&t=0123456789abcdef0123456789abcdef&op=MTIzNA=="

func TestJKPlayerURL(t *testing.T) {
	tests := []struct {
		kind, url string
		valid     bool
	}{
		{"jk-magi", embedRoot + "umv" + testParams, true},
		{"jk-desu", embedRoot + "um" + testParams + "&op=MTIzNA==", true},
		{"jk-tengu", embedRoot + "tengu" + tenguParams, true},
		{"jk-tengu", embedRoot + "tengu" + testParams + "&op=MTIzNA==", false},
		{"jk-tengu", embedRoot + "um" + tenguParams, false},
		{"jk-desu", embedRoot + "tengu" + tenguParams, false},
		{"jk-tengu", embedRoot + "tengu" + strings.TrimSuffix(tenguParams, "&op=MTIzNA=="), false},
		{"jk-tengu", embedRoot + "tengu" + tenguParams + "&u=extra", false},
		{"jk-tengu", embedRoot + "tengu" + strings.Replace(tenguParams, "MTIz", "MT%49z", 1), false},
		{"jk-desu", embedRoot + "umv" + testParams, false},
		{"jk-magi", embedRoot + "um" + testParams + "&op=MTIzNA==", false},
		{"jk-desu", embedRoot + "um" + testParams, false},
		{"jk-magi", embedRoot + "umv" + testParams + "#fragment", false},
		{"jk-magi", embedRoot + "umv" + testParams + "&t=extra", false},
		{"jk-magi", "https://jkanime.net@evil.test/jkplayer/umv" + testParams, false},
		{"jk-magi", "https://jkanime.net/jkplayer/../umv" + testParams, false},
	}
	for _, tt := range tests {
		if got := JKPlayerURL(tt.kind, tt.url); got != tt.valid {
			t.Errorf("%s %q: got %t, want %t", tt.kind, tt.url, got, tt.valid)
		}
	}
}

func TestPlayerControlsUseSelectedIndexAndLanguage(t *testing.T) {
	const episode = `<div id="marcar_visto" data-anime="serie" data-numero="1" data-title="Serie"></div>
<select id="deflang"><option value="1">Japones Sub. Español</option><option value="2">Español latino</option><option value="3">Inglés</option></select>`
	button := func(i, lang, name string) string {
		return fmt.Sprintf(`<a id="btn-show-%s" data-id="%s" class="servers btn-show mode_normal lg_%s" href="#option%s">%s</a>`, i, i, lang, i, name)
	}
	frame := func(i, src string) string {
		return fmt.Sprintf(`<script>video[%s] = '<iframe class="player_conte" src="%s"></iframe>';</script>`, i, src)
	}
	magi := embedRoot + "umv" + testParams
	desu := embedRoot + "um" + testParams + "&op=MTIzNA=="
	source := episode + button("0", "1", "Desu") + button("1", "2", "Magi") +
		button("2", "3", "Magi") + button("3", "1", "Magi") + frame("3", desu) +
		frame("1", magi) + frame("0", desu) + frame("2", strings.Replace(magi, "a.b_C-D", "otro", 1))
	read := func(body string) []Edition {
		t.Helper()
		doc, err := html.Parse(strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		items, err := JKEpisodeEditions(doc, "Serie", "serie", "1")
		if err != nil {
			t.Fatal(err)
		}
		return items
	}
	got := read(source)
	if len(got) != 2 || got[0].Host.URL != desu || got[0].Audio != "ja" || got[0].Language != "es" ||
		got[1].Host.URL != magi || got[1].Audio != LatinAmericanSpanish || got[1].Language != "" || got[0].ID == got[1].ID {
		t.Fatalf("wrong player mapping: %+v", got)
	}
	renewed := read(strings.ReplaceAll(source, "a.b_C-D", "new.signature"))
	if len(renewed) != 2 || renewed[0].ID != got[0].ID || renewed[1].ID != got[1].ID {
		t.Fatal("rotating a player signature broke the edition identity")
	}
	ambiguous := read(source + button("0", "2", "Desu"))
	if len(ambiguous) != 1 || ambiguous[0].Host.Kind != "jk-magi" {
		t.Fatal("the same player URL was offered in conflicting languages")
	}
	for _, mode := range []string{"", "mode_other", "mode_normal mode_other"} {
		items := read(strings.ReplaceAll(source, "mode_normal", mode))
		if len(items) != 0 {
			t.Errorf("offered players in unverified mode %q", mode)
		}
	}
}

func TestTenguControlPublishesItsFrame(t *testing.T) {
	tengu := embedRoot + "tengu" + tenguParams
	const page = `<div id="marcar_visto" data-anime="serie" data-numero="1" data-title="Serie"></div>
<select id="deflang"><option value="1">Japones Sub. Español</option></select>
<a id="btn-show-0" data-id="0" class="servers btn-show lg_1 mode_normal" href="#option0">Tengu</a>
<script>video[0] = '<iframe class="player_conte" src="%s"></iframe>';</script>`
	doc, err := html.Parse(strings.NewReader(fmt.Sprintf(page, tengu)))
	if err != nil {
		t.Fatal(err)
	}
	items, err := JKEpisodeEditions(doc, "Serie", "serie", "1")
	if err != nil || len(items) != 1 || items[0].Host.Kind != "jk-tengu" || items[0].Host.URL != tengu || !IsJKPlayer(items[0].Host.Kind) {
		t.Fatalf("Tengu editions %+v, %v", items, err)
	}
}

func TestSpanishDubsKeepTheirRegion(t *testing.T) {
	for label, want := range map[string]string{
		"Castellano": "es", "Español de España": "es", "Español Castellano": "es",
		"Español latino": LatinAmericanSpanish, "Latino": LatinAmericanSpanish, "español  Latino.": LatinAmericanSpanish,
		"Inglés": "", "Japones Sub. Español": "",
	} {
		if got := spanishDubAudio(label); got != want {
			t.Errorf("%q = %q, want %q", label, got, want)
		}
	}
}

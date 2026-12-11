package characters

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

const picturePrefix = "https://cdn.jkdesa.com/assets/images/animes/personajes/"

func TestCharactersPutsTheMainOnesFirst(t *testing.T) {
	biography := "<b>Edad:</b> 15 años,  <br> <b>Altura:</b> 170 cm -&gt; 176 cm <br>  <br> Amiga de la infancia de Eren." +
		"<script>alert(1)</script><p>Otra línea</p>"
	rows := []row{
		{Name: "Blouse,  Sasha", Role: "Secundario", Image: picturePrefix + "45887.jpg"},
		{Name: "Ackerman, Mikasa", Role: "Principal", Info: &biography, Image: picturePrefix + "40881.jpg"},
		{Name: "Levi", Role: "Secundario", Image: "https://example.org/45627.jpg"},
		{Name: "ackerman, mikasa", Role: "Principal"},
		{Name: "  ", Role: "Principal"},
		{Name: "Smith, John, Jr.", Role: "Extra"},
	}
	want := []catalog.Character{
		{Name: "Mikasa Ackerman", Role: "main", Image: picturePrefix + "40881.jpg",
			Description: "Edad: 15 años,\nAltura: 170 cm -> 176 cm\nAmiga de la infancia de Eren.\nOtra línea"},
		{Name: "Sasha Blouse", Role: "supporting", Image: picturePrefix + "45887.jpg"},
		{Name: "Levi", Role: "supporting"},
		{Name: "Smith, John, Jr."},
	}
	if got := characters(rows); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestPlainTextCutsLongBiographies(t *testing.T) {
	got := []rune(plainText(strings.Repeat("a", maxDescription+10)))
	if len(got) != maxDescription+1 || got[len(got)-1] != '…' {
		t.Errorf("got %d runes ending in %q", len(got), got[len(got)-1])
	}
}

// seriesPage is a series page with the form its tabs send.
func seriesPage(slug, number string) string {
	return `<meta property="og:url" content="https://jkanime.net/` + slug + `/">
		<meta name="csrf-token" content="form"><script>const url='https://jkanime.net/ajax/episodes/` + number + `/'</script>`
}

// castSite plays the provider: two series pages and their characters forms.
type castSite struct {
	t           *testing.T
	calls       map[string]int
	expiredOnce bool
}

func (s *castSite) serve(r *http.Request) (int, string) {
	key := r.Method + " " + r.URL.String()
	s.calls[key]++
	switch key {
	case "GET https://jkanime.net/una-serie/":
		return http.StatusOK, seriesPage("una-serie", "42")
	case "GET https://jkanime.net/sin-reparto/":
		return http.StatusOK, seriesPage("sin-reparto", "43")
	case "POST https://jkanime.net/ajax/personajes?42":
		return s.cast(r)
	case "POST https://jkanime.net/ajax/personajes?43":
		return http.StatusOK, ""
	default:
		s.t.Errorf("unexpected request %s", key)
		return http.StatusNotFound, ""
	}
}

// cast answers the form of una-serie. The provider expires the anonymous
// form once before it answers.
func (s *castSite) cast(r *http.Request) (int, string) {
	if err := r.ParseForm(); err != nil || r.PostForm.Get("anime") != "42" || r.PostForm.Get("_token") != "form" ||
		r.Header.Get("Referer") != "https://jkanime.net/una-serie/" {
		s.t.Errorf("unexpected form %v %v", r.PostForm, r.Header)
	}
	if !s.expiredOnce {
		s.expiredOnce = true
		return 419, ""
	}
	return http.StatusOK, `[{"nombre":"Yeager, Eren","rol":"Principal","info":null,"imagen":"` + picturePrefix + `40882.jpg"}]`
}

func TestCastSendsTheTabFormOfTheSeriesPage(t *testing.T) {
	site := &castSite{t: t, calls: make(map[string]int)}
	client := providerhttp.New(providertest.Client(site.serve))
	want := catalog.Cast{
		Characters: []catalog.Character{{Name: "Eren Yeager", Role: "main", Image: picturePrefix + "40882.jpg"}},
		URL:        "https://jkanime.net/una-serie/personajes",
	}
	for range 2 {
		got, err := Cast(t.Context(), client, catalog.Anime{ID: "jk:una-serie"})
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, %v", got, err)
		}
	}
	// The expired form makes the series page load again, once.
	if site.calls["GET https://jkanime.net/una-serie/"] != 2 || site.calls["POST https://jkanime.net/ajax/personajes?42"] != 2 {
		t.Errorf("unexpected traffic %v", site.calls)
	}

	// The provider answers with an empty body when it has no characters.
	got, err := Cast(t.Context(), client, catalog.Anime{ID: "jk:sin-reparto"})
	if err != nil || got.Characters == nil || len(got.Characters) != 0 || got.URL != "https://jkanime.net/sin-reparto/personajes" {
		t.Errorf("an empty cast: %+v, %v", got, err)
	}
}

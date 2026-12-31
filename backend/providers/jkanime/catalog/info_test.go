package catalog

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"golang.org/x/net/html"
)

// seriesPage is a series page with the banner, the facts, the alternative titles
// and the related entries as JKAnime lays them out.
const seriesPage = `<section class="anime-hero"><ol><li class="breadcrumb-item active">Una serie 2</li></ol>
<h1 class="anime-title mb-1 tlimit" data-limit="2">Una serie 2</h1>
<div class="anime-alt-title mb-3 tlimit" data-limit="1">US2</div>
<p class="anime-synopsis mb-4" rel="sinopsis">
 La historia<br>continúa.
</p></section>
<div class="anime-white anime_info d-bg"><strong class="d-lg-none tlimit">Una serie 2</strong>
<span class="anime-score-value t-dark">8.55</span>
<dl class="row anime-meta-list">
<dt class="col-5">Tipo</dt> <dd class="col-7">Serie</dd>
<dt class="col-5">Generos</dt> <dd class="col-7"><a href="https://jkanime.net/genero/militar/">Militar</a>,
 <a href="https://jkanime.net/genero/fantasia/">Fantasia</a>,
 <a href="https://jkanime.net/genero/latino/">Español Latino</a>,
 <a href="https://jkanime.net/genero/nuevo/">Nuevo</a></dd>
<dt class="col-5">Estudio</dt> <dd class="col-7"> <a href="https://jkanime.net/studio/858/">Wit Studio</a>
 <a href="https://jkanime.net/studio/1/">Otro estudio</a></dd>
<dt class="col-5">Año</dt> <dd class="col-7">2017</dd>
<dt class="col-5">Temporada</dt> <dd class="col-7"><a href="https://jkanime.net/temporada/oto%C3%B1o-2017">Otoño 2017</a></dd>
<dt class="col-5">Demografia</dt> <dd class="col-7"> <a href="https://jkanime.net/genero/shounen/">Shounen</a></dd>
<dt class="col-5">Idiomas</dt> <dd class="col-7"> <a href="1">Japones</a>, </dd>
<dt class="col-5">Episodios</dt> <dd class="col-7">12</dd>
<dt class="col-5">Duracion</dt> <dd class="col-7">1 hr. 5 min.</dd>
<dt class="col-5"> Emitido </dt> <dd class="col-7"> Sabado, 01 de Abril de 2017</dd>
<dt class="col-5">Estado</dt> <dd class="col-7"><div class="enemision finished">Concluido</div></dd>
</dl></div>` + seriesTabs

// cardSeriesPage is the same series as JKAnime laid it out before December 2026.
const cardSeriesPage = `<div class="anime_info"><h3>Una serie 2</h3><span>US2</span>
<p class="scroll">La historia<br>continúa.</p></div>
<div class="card mt-3 anime_data pc"><div class="card-bod"><ul>
<li rel="tipo"><span>Tipo:</span> Serie</li>
<li><span>Generos:</span> <a href="https://jkanime.net/genero/militar/">Militar</a>,
 <a href="https://jkanime.net/genero/fantasia/">Fantasia</a>,
 <a href="https://jkanime.net/genero/latino/">Español Latino</a>,
 <a href="https://jkanime.net/genero/nuevo/">Nuevo</a></li>
<li><span>Studios:</span>
 <a href="https://jkanime.net/studio/858/">Wit Studio</a>
 <a href="https://jkanime.net/studio/1/">Otro estudio</a></li>
<li><span>Temporada:</span> <a href="https://jkanime.net/temporada/otono-2017">Otoño 2017</a></li>
<li><span>Demografia:</span> <a href="https://jkanime.net/genero/shounen/">Shounen</a></li>
<li><span>Idiomas:</span> <a href="https://jkanime.net/idioma/japones">Japones</a></li>
<li><span>Episodios:</span> 12</li>
<li><span>Duracion:</span> 1 hr 5 min per ep</li>
<li><span> Emitido: </span> Sabado, 01 de Abril de 2017</li>
<li><span>Estado:</span> <div class="enemision finished">Concluido</div></li>
<li><span>Puntuación:</span> 8.55</li>
</ul></div></div>` + seriesTabs

const seriesTabs = `
<div class="card anime_data mt-2"><div class="rounded bg-dark mt-2 altert alternativost">
<h5 class="font-weight-bold">Titulos Alternativos </h5>
<div id="c" class="related_div">
 <b class="t">Ingles</b>
 Attack on Titan Season 2
 <b class="t">Japones</b>
 進撃の巨人 Season2
 <b class="t">Sinonimos</b>
 Una serie 2
 <b class="t">Coreano</b>
 진격의 거인
 <b class="t">Vacio</b>
</div></div></div>
<div class="col col-lg-6">
<h3 class="mb-3">Temporadas y relacionados</h3>
 <h5 id="aditional" class="font-weight-bold">Precuela</h5>
 <a href="https://jkanime.net/una-serie/">Una serie (Serie) </a> <br>
 <h5 id="aditional" class="font-weight-bold">Secuela</h5>
 <a href="https://jkanime.net/una-serie-3/">Una serie 3 (Serie) </a> <br>
 <a href="https://jkanime.net/una-serie-movie/">Una serie Movie (Pelicula)</a> <br>
 <h5 id="aditional" class="font-weight-bold">Adicional</h5>
 <a href="https://jkanime.net/una-serie-ova/">Una serie: Especial (OVA)</a> <br>
 <a href="https://jkanime.net/una-serie-2/">Una serie 2 (Serie)</a> <br>
 <a href="https://jkanime.net/una-serie/5/">Episodio 5</a> <br>
 <a href="https://example.org/fuera/">Fuera (Serie)</a> <br>
 <h5 id="aditional" class="font-weight-bold">Ruta nueva</h5>
 <a href="/una-serie-extra/">Una serie extra</a> <br>
 <h5 id="aditional" class="font-weight-bold">Predecesor</h5>
 <a href="https://jkanime.net/una-saga/">Una saga (Serie)</a> <br>
 <h5 id="aditional" class="font-weight-bold">Derivado</h5>
 <a href="https://jkanime.net/una-serie-chibi/">Una serie Chibi (ONA)</a> <br>
 <h5 id="aditional" class="font-weight-bold">Version completa</h5>
 <a href="https://jkanime.net/una-serie/">Una serie (Serie)</a>
 <a href="https://jkanime.net/una-serie-entera/">Una serie entera (Serie)</a>
</div>`

var seriesLayouts = map[string]string{"banner": seriesPage, "card": cardSeriesPage}

func parsedSeries(t *testing.T, page string) SeriesPage {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	return SeriesPage{Doc: doc, URL: "https://jkanime.net/una-serie-2/", Slug: "una-serie-2"}
}

func TestInfoReadsTheFactsInBothLayouts(t *testing.T) {
	want := catalog.SeriesInfo{
		Genres: []catalog.Genre{
			{Key: "military", Name: "Militar"}, {Key: "fantasy", Name: "Fantasia"}, {Name: "Nuevo"},
		},
		Studios: []string{"Wit Studio", "Otro estudio"}, Season: "fall", Year: 2017, Demographic: "shounen",
		Episodes: 12, Minutes: 65, Premiere: "2017-04-01", Status: "finished", Score: 8.55,
		Titles: []catalog.AlternateTitle{
			{Language: "en", Title: "Attack on Titan Season 2"}, {Language: "ja", Title: "進撃の巨人 Season2"},
			{Language: "Coreano", Title: "진격의 거인"},
		},
		URL: "https://jkanime.net/una-serie-2/",
	}
	for name, page := range seriesLayouts {
		if got := parsedSeries(t, page).Info(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v\nwant %+v", name, got, want)
		}
	}
	if got := parsedSeries(t, "<p>Sin ficha</p>").Info(); !reflect.DeepEqual(got, catalog.SeriesInfo{URL: want.URL}) {
		t.Errorf("a page without a card: %+v", got)
	}
}

func TestInfoKeepsOnlyReadableValues(t *testing.T) {
	page := `<ul><li><span>Episodios:</span> Desconocido</li><li><span>Duracion:</span> Desconocido</li>
		<li><span>Temporada:</span> Monzón 2017</li><li><span>Emitido:</span> Pronto</li>
		<li><span>Estado:</span> En emisión</li><li><span>Puntuación:</span> 11</li></ul>`
	want := catalog.SeriesInfo{Status: "current", URL: "https://jkanime.net/una-serie-2/"}
	if got := parsedSeries(t, page).Info(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestRelatedReadsEachEntryUnderItsRelation(t *testing.T) {
	want := []catalog.RelatedSeries{
		{Relation: catalog.Prequel, ID: "jk:una-serie", Title: "Una serie", Format: "tv"},
		{Relation: catalog.Sequel, ID: "jk:una-serie-3", Title: "Una serie 3", Format: "tv"},
		{Relation: catalog.Sequel, ID: "jk:una-serie-movie", Title: "Una serie Movie", Format: "movie"},
		{Relation: catalog.SideStory, ID: "jk:una-serie-ova", Title: "Una serie: Especial", Format: "ova"},
		{Relation: catalog.OtherRelation, ID: "jk:una-serie-extra", Title: "Una serie extra"},
		{Relation: catalog.ParentStory, ID: "jk:una-saga", Title: "Una saga", Format: "tv"},
		{Relation: catalog.SpinOff, ID: "jk:una-serie-chibi", Title: "Una serie Chibi", Format: "ona"},
		{Relation: catalog.FullStory, ID: "jk:una-serie-entera", Title: "Una serie entera", Format: "tv"},
	}
	if got := parsedSeries(t, seriesPage).Related(); !slices.Equal(got, want) {
		t.Errorf("got %+v", got)
	}
	if got := parsedSeries(t, "<p>Sin relacionados</p>").Related(); got == nil || len(got) != 0 {
		t.Errorf("a page without related entries: %#v", got)
	}
}

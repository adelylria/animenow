package catalog

import (
	"strings"
	"testing"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"golang.org/x/net/html"
)

func TestDragonBallSuperPublisherPremiere(t *testing.T) {
	const serie = `<div class="anime_info"><h3>Dragon Ball Super</h3></div><li rel="tipo">Tipo: Serie</li><li>Emitido: Sabado, 04 de Julio de 2015</li>`
	doc, err := html.Parse(strings.NewReader(serie))
	if err != nil {
		t.Fatal(err)
	}
	anime := catalog.Anime{ID: "10879", Title: "Dragon Ball Super", Format: "TV"}
	premiere := time.Date(2015, 7, 5, 0, 0, 0, 0, time.UTC)
	series := SeriesPage{Doc: doc}
	keys := animeTitleKeys(anime, "2015")
	if series.matchingTitle(anime, premiere, keys, false) == "" ||
		series.matchingTitle(anime, premiere.AddDate(0, 0, 1), keys, false) != "" {
		t.Fatal("only the confirmed Kitsu premiere should map to July 4")
	}
	anime.ID = "41046"
	if series.matchingTitle(anime, premiere, keys, false) != "" {
		t.Fatal("a different adaptation used the premiere exception")
	}
}

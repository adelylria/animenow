package catalog

import (
	"slices"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
)

func TestMetadataReadsBothLayouts(t *testing.T) {
	want := catalog.Anime{
		ID: "jk:una-serie-2", Title: "Una serie 2", Description: "La historia continúa.",
		Format: "tv", StartDate: "2017-04-01",
	}
	for name, page := range seriesLayouts {
		series := parsedSeries(t, page)
		got, err := series.metadata()
		if err != nil || got.ID != want.ID || got.Title != want.Title || got.Description != want.Description ||
			got.Format != want.Format || got.StartDate != want.StartDate {
			t.Errorf("%s: got %+v, %v", name, got, err)
		}
		if aliases := series.aliases(); !slices.Equal(aliases, []string{"US2"}) {
			t.Errorf("%s: aliases %q", name, aliases)
		}
	}
}

func TestAPageInAnotherLayoutIsUnavailable(t *testing.T) {
	series := parsedSeries(t, `<h1>Una serie 2</h1><dl><dt>Tipo</dt><dt>Emitido</dt></dl>`)
	if _, err := series.metadata(); err != catalog.ErrUnavailable {
		t.Errorf("got %v", err)
	}
	if synopsis := series.Synopsis(); synopsis != nil || series.aliases() != nil {
		t.Errorf("got %+v and %q", synopsis, series.aliases())
	}
	for fact := range series.facts() {
		t.Errorf("a label without a value: %+v", fact)
	}
}

package playback

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
)

func TestLookupKeepsVerifiedLanguagesAndEpisode(t *testing.T) {
	calls := 0
	service := New(nil, func(context.Context, string) (catalog.Anime, error) {
		calls++
		return catalog.Anime{ID: "12"}, nil
	})
	item := func(id, audio, sub, episode string) editions.Edition {
		return editions.Edition{ID: id, Episode: episode, Audio: audio, Language: sub,
			Host: editions.Host{Kind: "iframe", URL: "https://anime.fansubs.cat/embed/12"}}
	}
	service.providers = []provider{
		{id: "working", name: "working", lookup: func(context.Context, *providerhttp.Client, catalog.Anime, string) ([]editions.Edition, error) {
			return []editions.Edition{
				item("d", "ca", "", "2"), item("c", "es", "", "2"), item("b", "ja", "ca", "2"),
				item("a", "ja", "es", "2"), item("a", "ja", "es", "2"), item("x", "en", "es", "2"),
				item("y", "ja", "en", "2"), item("z", "und", "ca", "2"), item("wrong", "es", "", "20"),
			}, nil
		}},
		{id: "unavailable", name: "unavailable", lookup: func(context.Context, *providerhttp.Client, catalog.Anime, string) ([]editions.Edition, error) {
			return nil, errors.New("provider offline")
		}},
	}
	for range 2 {
		got, err := service.Lookup(t.Context(), "12", "2")
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, edition := range got.Editions {
			ids = append(ids, edition.ID)
		}
		if !reflect.DeepEqual(ids, []string{"a", "b", "c", "d"}) || !reflect.DeepEqual(got.Unavailable, []string{"unavailable"}) {
			t.Fatalf("unexpected IDs %q, unavailable %q", ids, got.Unavailable)
		}
	}
	if calls != 1 {
		t.Errorf("repeated lookup made %d anime requests", calls)
	}
	if _, err := service.Lookup(t.Context(), "12", "1/2"); !errors.Is(err, catalog.ErrInvalidInput) || calls != 1 {
		t.Fatal("invalid episode reached a provider")
	}
}

package trescat

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

const (
	fixturePage = "https://www.3cat.cat/tv3/sx3/episodi-de-prova/video/99999999/"
	embedURL    = "https://www.3cat.cat/video/embed/sx3/99999999/"
)

func shareCode(code string) string {
	return `<div class="F-insereixCodi"><p>Copia aquest codi per afegir-lo a la teva pàgina:</p>
    <div class="F-codiEmbed"><input class='embed' id='codiEmbed' value='` + code + `'></div></div>`
}

func embedFixture() editions.Edition {
	return officialEdition(catalog.Anime{ID: "1", Title: "Sèrie de prova"}, "1", 99999999, fixturePage)
}

func TestOfficialPlayerUsesPublishedEmbedAndCachesHTML(t *testing.T) {
	requests := 0
	client := providerhttp.New(providertest.Client(func(req *http.Request) (int, string) {
		requests++
		if req.URL.String() != fixturePage || req.Header.Get("Accept") != "text/html" {
			t.Errorf("unexpected request: %s (%s)", req.URL, req.Header.Get("Accept"))
		}
		return http.StatusOK, shareCode(`<iframe src="` + embedURL + `" allowfullscreen scrolling="no" frameborder="0" width="500px" height="281px"></iframe>`)
	}))
	original := embedFixture()
	for range 2 {
		got, err := withSharedPlayer(t.Context(), client, original)
		want := original
		want.Host = editions.Host{Kind: EmbedKind, URL: embedURL}
		if err != nil || got != want || !ValidEmbed(got) {
			t.Fatalf("edition = %+v, error = %v", got, err)
		}
	}
	if requests != 1 {
		t.Errorf("HTML requests = %d, want one across both openings", requests)
	}
}

func TestOfficialPlayerLeavesUnauthorisedOrUnavailableCopiesExternal(t *testing.T) {
	iframe := `<iframe src="` + embedURL + `"></iframe>`
	validShareCode := shareCode(iframe)
	for _, tt := range []struct {
		name string
		html string
		code int
	}{
		{"standalone iframe", iframe, http.StatusOK},
		{"search metadata only", `<script type="application/ld+json">{"embedUrl":"` + embedURL + `"}</script>`, http.StatusOK},
		{"wrong wrapper", strings.Replace(validShareCode, "F-insereixCodi", "other", 1), http.StatusOK},
		{"other origin", shareCode(strings.Replace(iframe, ".cat/", ".cat.example/", 1)), http.StatusOK},
		{"other episode", shareCode(strings.Replace(iframe, "99999999", "99999998", 1)), http.StatusOK},
		{"noncanonical query", shareCode(strings.Replace(iframe, embedURL, embedURL+"?tipus_embed=google", 1)), http.StatusOK},
		{"srcdoc", shareCode(`<iframe src="` + embedURL + `" srcdoc=""></iframe>`), http.StatusOK},
		{"ambiguous share", validShareCode + validShareCode, http.StatusOK},
		{"oversized share", shareCode(strings.Repeat("x", 1025) + iframe), http.StatusOK},
		{"page unavailable", validShareCode, http.StatusServiceUnavailable},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := providerhttp.New(providertest.Client(func(*http.Request) (int, string) {
				return tt.code, tt.html
			}))
			original := embedFixture()
			got, err := withSharedPlayer(t.Context(), client, original)
			if err != nil || got != original || ValidEmbed(got) {
				t.Fatalf("edition = %+v, error = %v; want the original external player", got, err)
			}
		})
	}
}

func TestOfficialPlayerDoesNotFetchMismatchedPage(t *testing.T) {
	original := embedFixture()
	original.PageURL = playerOrigin + "/tv3/sx3/other/video/99999998/"
	original.Host.URL = original.PageURL
	got, err := withSharedPlayer(t.Context(), nil, original)
	if err != nil || got != original {
		t.Fatalf("edition = %+v, error = %v", got, err)
	}
}

func TestOfficialPlayerRequiresCatalanDub(t *testing.T) {
	original := embedFixture()
	original.Audio, original.Language = "ja", "ca"
	got, err := withSharedPlayer(t.Context(), nil, original)
	if err != nil || got != original {
		t.Fatalf("edition = %+v, error = %v; want the original external player", got, err)
	}
	got.Host = editions.Host{Kind: EmbedKind, URL: embedURL}
	if ValidEmbed(got) {
		t.Fatal("accepted a player for a subtitled edition")
	}
}

func TestOfficialPlayerPropagatesCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	client := providerhttp.New(providertest.Client(func(*http.Request) (int, string) {
		cancel()
		return http.StatusServiceUnavailable, ""
	}))
	if _, err := withSharedPlayer(ctx, client, embedFixture()); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context cancellation", err)
	}
}

func TestOfficialPlayerSkipsPagesWithoutShareControl(t *testing.T) {
	const page = playerOrigin + "/3cat/episodi-de-prova/video/99999999/"
	original := officialEdition(catalog.Anime{ID: "1", Title: "Sèrie de prova"}, "1", 99999999, page)
	got, err := withSharedPlayer(t.Context(), nil, original)
	if err != nil || got != original {
		t.Fatalf("edition = %+v, error = %v; want no request and the external page", got, err)
	}
}

package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

const (
	fixtureID = "w57XU6mTD64"
	pageURL   = WatchPrefix + fixtureID
	embedURL  = playerPrefix + fixtureID
	shareHTML = `<iframe width="200" height="113" src="` + embedURL + `?feature=oembed" allowfullscreen></iframe>`
)

func sx3Edition() editions.Edition {
	return editions.Edition{
		ID: "3cat-youtube-" + fixtureID, Episode: "1", Series: "Valentina de Montblanc",
		Audio: "ca", Provider: "3cat", Group: "SX3", PageURL: pageURL,
		Host: editions.Host{Kind: "external", URL: pageURL},
	}
}

func oEmbedBody(author, markup string) string {
	data, _ := json.Marshal(map[string]string{"type": "video", "author_url": author, "html": markup})
	return string(data)
}

func TestOfficialPlayerUsesCachedSX3OEmbed(t *testing.T) {
	requests := 0
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		requests++
		query := r.URL.Query()
		if r.URL.Host != "www.youtube.com" || r.URL.Path != "/oembed" || query.Get("format") != "json" || query.Get("url") != pageURL {
			t.Errorf("unexpected lookup %s", r.URL)
		}
		return http.StatusOK, oEmbedBody(channels[0].author, shareHTML)
	}))
	want := sx3Edition()
	want.Host = editions.Host{Kind: EmbedKind, URL: embedURL}
	for range 2 {
		got, err := WithOfficialPlayer(t.Context(), client, sx3Edition())
		if err != nil || got != want || !ValidEmbed(got) {
			t.Fatalf("got %+v, error %v", got, err)
		}
	}
	if requests != 1 {
		t.Errorf("got %d upstream requests for two visits", requests)
	}
}

func TestOfficialPlayerKeepsExternalEdition(t *testing.T) {
	for _, tt := range []struct {
		name string
		code int
		body string
	}{
		{"embedding disabled", http.StatusUnauthorized, ""},
		{"private video", http.StatusNotFound, ""},
		{"unexpected owner", http.StatusOK, oEmbedBody(channels[0].author+"extra", shareHTML)},
		{"missing iframe", http.StatusOK, oEmbedBody(channels[0].author, "")},
		{"other video", http.StatusOK, oEmbedBody(channels[0].author, strings.Replace(shareHTML, fixtureID, "o7wupOSavcY", 1))},
		{"different host", http.StatusOK, oEmbedBody(channels[0].author, strings.Replace(shareHTML, "youtube.com", "youtube.com.example", 1))},
		{"conflicting src", http.StatusOK, oEmbedBody(channels[0].author, strings.Replace(shareHTML, "allowfullscreen", `src="https://example.org/"`, 1))},
		{"srcdoc", http.StatusOK, oEmbedBody(channels[0].author, strings.Replace(shareHTML, "allowfullscreen", `srcdoc="hello"`, 1))},
		{"extra query", http.StatusOK, oEmbedBody(channels[0].author, strings.Replace(shareHTML, "?feature=oembed", "?other=1", 1))},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := providerhttp.New(providertest.Client(func(*http.Request) (int, string) {
				return tt.code, tt.body
			}))
			original := sx3Edition()
			got, err := WithOfficialPlayer(t.Context(), client, original)
			if err != nil || got != original || ValidEmbed(got) {
				t.Fatalf("got %+v, error %v", got, err)
			}
		})
	}
}

func TestExactEditionIdentityBeforeAnyRequest(t *testing.T) {
	for name, modify := range map[string]func(*editions.Edition){
		"other provider": func(e *editions.Edition) { e.Provider = "pokemon" },
		"other audio":    func(e *editions.Edition) { e.Audio = "ja" },
		"subtitled":      func(e *editions.Edition) { e.Language = "es" },
		"different id":   func(e *editions.Edition) { e.ID = "3cat-youtube-o7wupOSavcY" },
		"invalid id":     func(e *editions.Edition) { e.ID = "3cat-youtube-bad/episode" },
		"other host":     func(e *editions.Edition) { e.PageURL = "https://youtu.be/" + fixtureID },
		"watch query":    func(e *editions.Edition) { e.PageURL += "&list=another" },
	} {
		t.Run(name, func(t *testing.T) {
			e := sx3Edition()
			modify(&e)
			e.Host.URL = e.PageURL
			got, err := WithOfficialPlayer(t.Context(), nil, e)
			if err != nil || got != e {
				t.Fatalf("got %+v, error %v", got, err)
			}
			e.Host = editions.Host{Kind: EmbedKind, URL: embedURL}
			if ValidEmbed(e) {
				t.Fatal("accepted mismatched embedded edition")
			}
		})
	}
}

func TestWithOfficialPlayerHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	client := providerhttp.New(providertest.Client(func(*http.Request) (int, string) {
		cancel()
		return http.StatusOK, oEmbedBody(channels[0].author, shareHTML)
	}))
	if _, err := WithOfficialPlayer(ctx, client, sx3Edition()); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want parent cancellation", err)
	}
}

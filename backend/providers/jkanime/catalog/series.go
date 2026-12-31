package catalog

import (
	"context"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/htmlnode"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/jkanime/site"
	"golang.org/x/net/html"
)

// Series reads the series linked by a JKAnime programming or weekly schedule card.
func Series(ctx context.Context, client *providerhttp.Client, slug string) (catalog.Anime, error) {
	page, err := scheduledSeries(ctx, client, slug)
	if err != nil {
		return catalog.Anime{}, err
	}
	return page.metadata()
}

func scheduledSeries(ctx context.Context, client *providerhttp.Client, slug string) (SeriesPage, error) {
	if !catalog.ValidJKAnimeSlug(slug) {
		return SeriesPage{}, catalog.ErrInvalidInput
	}
	page, err := fetchSeries(ctx, client, slug)
	if err != nil {
		return SeriesPage{}, err
	}
	canonical := openGraphTag(page.Doc, "og:url")
	if canonical == nil || htmlnode.Attribute(canonical, "content") == "" {
		return SeriesPage{}, catalog.ErrUnavailable
	}
	if strings.TrimSuffix(htmlnode.Attribute(canonical, "content"), "/") != strings.TrimSuffix(page.URL, "/") {
		return SeriesPage{}, catalog.ErrNotFound
	}
	return page, nil
}

func openGraphTag(doc *html.Node, property string) *html.Node {
	for node := range doc.Descendants() {
		if node.Data == "meta" && htmlnode.Attribute(node, "property") == property {
			return node
		}
	}
	return nil
}

// Synopsis returns the description on the matched publisher page.
func (s SeriesPage) Synopsis() *catalog.Introduction {
	text := s.description()
	if text == "" {
		return nil
	}
	return &catalog.Introduction{Text: text, URL: s.URL}
}

func (s SeriesPage) metadata() (catalog.Anime, error) {
	anime := catalog.Anime{
		ID:          catalog.JKAnimeID(s.Slug),
		Title:       s.title(),
		Description: s.description(),
		Cover:       site.Poster(openGraphTag(s.Doc, "og:image"), "content"),
	}
	if anime.Title == "" {
		return catalog.Anime{}, catalog.ErrUnavailable
	}
	for fact := range s.facts() {
		switch fact.key {
		case "tipo":
			anime.Format = publisherFormat(fact.value)
		case "emitido":
			if date := premiereDate(fact.value); !date.IsZero() {
				anime.StartDate = date.Format(time.DateOnly)
			}
		}
	}
	return anime, nil
}

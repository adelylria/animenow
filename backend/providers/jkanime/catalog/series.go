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

func seriesDescription(info *html.Node) string {
	paragraph := site.FirstElement(info, "p", "scroll")
	if paragraph == nil {
		return ""
	}
	var text strings.Builder
	for node := range paragraph.Descendants() {
		if node.Type == html.TextNode {
			text.WriteString(node.Data)
		} else if node.Data == "br" {
			text.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(text.String()), " ")
}

// Synopsis returns the description on the matched publisher page.
func (s SeriesPage) Synopsis() *catalog.Introduction {
	text := seriesDescription(site.FirstElement(s.Doc, "div", "anime_info"))
	if text == "" {
		return nil
	}
	return &catalog.Introduction{Text: text, URL: s.URL}
}

func (s SeriesPage) metadata() (catalog.Anime, error) {
	info := site.FirstElement(s.Doc, "div", "anime_info")
	anime := catalog.Anime{
		ID:          catalog.JKAnimeID(s.Slug),
		Title:       site.ElementText(site.FirstElement(info, "h3", "")),
		Description: seriesDescription(info),
		Cover:       site.Poster(openGraphTag(s.Doc, "og:image"), "content"),
	}
	if anime.Title == "" {
		return catalog.Anime{}, catalog.ErrUnavailable
	}
	for node := range s.Doc.Descendants() {
		if node.Data != "li" {
			continue
		}
		text := strings.ToLower(site.ElementText(node))
		if htmlnode.Attribute(node, "rel") == "tipo" {
			anime.Format = publisherFormat(text)
		}
		if strings.HasPrefix(text, "emitido:") {
			if date := premiereDate(text); !date.IsZero() {
				anime.StartDate = date.Format(time.DateOnly)
			}
		}
	}
	return anime, nil
}

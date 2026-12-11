package catalog

import (
	"context"
	"errors"
	"regexp"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/htmlnode"
	"github.com/adelylria/animenow/backend/providerhttp"
)

// The page sends its episode index form here. The number names the series in
// every read-only form of the page.
var formRoute = regexp.MustCompile(`['"]https://jkanime\.net/ajax/episodes/([1-9][0-9]*)/['"]`)

// Form is a series page with what its read-only forms send: the publisher's
// number for the series and the page's anonymous token.
type Form struct {
	SeriesPage
	ID, Token string
}

// ReadForm reads the form fields of a series page.
func ReadForm(series SeriesPage) (Form, error) {
	form := Form{SeriesPage: series}
	for node := range series.Doc.Descendants() {
		switch {
		case node.Data == "meta" && htmlnode.Attribute(node, "name") == "csrf-token":
			form.Token = htmlnode.Attribute(node, "content")
		case node.Data == "script":
			if m := formRoute.FindStringSubmatch(htmlnode.TextContent(node)); m != nil {
				form.ID = m[1]
			}
		}
	}
	if form.ID == "" || form.Token == "" {
		return form, providerhttp.ErrUnavailable
	}
	return form, nil
}

// WithForm opens the publisher's series for a catalog entry and gives its form
// to use. Without a publisher series it returns empty.
func WithForm[T any](ctx context.Context, client *providerhttp.Client, anime catalog.Anime, empty T, use func(Form) (T, error)) (T, error) {
	for range 2 {
		series, err := Open(ctx, client, anime)
		if err != nil || series.Doc == nil {
			return empty, err
		}
		form, err := ReadForm(series)
		if err != nil {
			return empty, err
		}
		result, err := use(form)
		if !errors.Is(err, providerhttp.ErrFormExpired) {
			return result, err
		}
		// The provider expired the anonymous form; its cached series page was
		// invalidated by the HTTP client. Obtain a fresh form exactly once.
	}
	return empty, providerhttp.ErrUnavailable
}

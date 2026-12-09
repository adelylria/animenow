package wikipedia

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
)

// Extract returns the lead from a linked Spanish Wikipedia article.
func Extract(ctx context.Context, client *providerhttp.Client, articleURL string) (catalog.Introduction, error) {
	article, err := url.Parse(articleURL)
	if err != nil || article.Scheme != "https" || article.Host != "es.wikipedia.org" || !strings.HasPrefix(article.Path, "/wiki/") {
		return catalog.Introduction{}, nil
	}
	params := url.Values{
		"action": {"query"}, "prop": {"extracts"}, "exintro": {"1"},
		"explaintext": {"1"}, "exsentences": {"4"}, "format": {"json"},
		"formatversion": {"2"}, "titles": {strings.TrimPrefix(article.Path, "/wiki/")},
	}
	var response struct {
		Query struct{ Pages []struct{ Extract string } }
	}
	if err := client.GetJSON(ctx, "https://es.wikipedia.org/w/api.php?"+params.Encode(), 24*time.Hour, &response); err != nil {
		return catalog.Introduction{}, err
	}
	if len(response.Query.Pages) != 1 || strings.TrimSpace(response.Query.Pages[0].Extract) == "" {
		return catalog.Introduction{}, nil
	}
	return catalog.Introduction{Text: strings.TrimSpace(response.Query.Pages[0].Extract), URL: articleURL}, nil
}

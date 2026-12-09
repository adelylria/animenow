package wikidata

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
)

// ErrLookup identifies failures to resolve other providers' IDs through Wikidata.
var ErrLookup = errors.New("no se pudo consultar la correspondencia en Wikidata")

type Links struct {
	Bangumi        string
	TMDB           string
	TVmaze         string
	SpanishArticle string
}

type binding struct{ Value string }
type resultRow struct{ Item, Bangumi, Tmdb, Tvmaze, Article binding }

// Resolve an exact MAL identifier, keeping ambiguous or missing properties
// empty. Every caller shares the same query URL and its cached response.
func ForMAL(ctx context.Context, client *providerhttp.Client, mal string) (Links, error) {
	if !catalog.ValidID(mal) {
		return Links{}, nil
	}
	query := fmt.Sprintf(`PREFIX wdt: <http://www.wikidata.org/prop/direct/>
PREFIX schema: <http://schema.org/>
SELECT DISTINCT ?item ?bangumi ?tmdb ?tvmaze ?article WHERE {
  ?item wdt:P4086 "%s".
  OPTIONAL { ?item wdt:P5732 ?bangumi }
  OPTIONAL { ?item wdt:P4983 ?tmdb }
  OPTIONAL { ?item wdt:P8600 ?tvmaze }
  OPTIONAL { ?article schema:about ?item; schema:isPartOf <https://es.wikipedia.org/> }
} LIMIT 8`, mal)
	params := url.Values{"format": {"json"}, "query": {query}}
	var reply struct {
		Results struct {
			Bindings []resultRow
		}
	}
	err := client.GetJSON(ctx, "https://query-next.wikidata.org/sparql?"+params.Encode(), catalog.MappingTTL, &reply)
	if err == nil && reply.Results.Bindings == nil {
		err = providerhttp.ErrUnavailable
	}
	if err != nil {
		return Links{}, fmt.Errorf("%w: %w", ErrLookup, err)
	}
	return uniqueLinks(reply.Results.Bindings), nil
}

func uniqueLinks(rows []resultRow) Links {
	// Conservative resolution if a response was truncated or contains more
	// than one work. Several identifiers for one property are also ambiguous.
	if len(rows) == 0 || len(rows) == 8 || rows[0].Item.Value == "" {
		return Links{}
	}
	first := rows[0]
	ids := Links{Bangumi: first.Bangumi.Value, TMDB: first.Tmdb.Value, TVmaze: first.Tvmaze.Value, SpanishArticle: first.Article.Value}
	for _, row := range rows[1:] {
		if row.Item != first.Item {
			return Links{}
		}
		if row.Bangumi != first.Bangumi {
			ids.Bangumi = ""
		}
		if row.Tmdb != first.Tmdb {
			ids.TMDB = ""
		}
		if row.Tvmaze != first.Tvmaze {
			ids.TVmaze = ""
		}
		if row.Article != first.Article {
			ids.SpanishArticle = ""
		}
	}
	ids.Bangumi = validatedID(ids.Bangumi)
	ids.TMDB = validatedID(ids.TMDB)
	ids.TVmaze = validatedID(ids.TVmaze)
	if !strings.HasPrefix(ids.SpanishArticle, "https://es.wikipedia.org/wiki/") {
		ids.SpanishArticle = ""
	}
	return ids
}

func validatedID(id string) string {
	if catalog.ValidID(id) {
		return id
	}
	return ""
}

package kitsu

import (
	"context"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/parallel"
)

// Kitsu's order for each directory order. The popularity rank orders the
// titles that premiered on the same day.
var catalogOrders = map[string]string{
	catalog.SortRecent:  "-startDate,popularityRank",
	catalog.SortOldest:  "startDate,popularityRank",
	catalog.SortPopular: "popularityRank",
	catalog.SortRated:   "ratingRank",
}

// Kitsu dates a few titles to year zero. The oldest real one is from 1907.
const earliestPremiere = 1900

const statusFilter = "filter[status]"

// The statuses that place a format's premiered titles in Kitsu's newest-first
// order: the titles still to premiere come before them.
var premiereStatuses = []string{"upcoming", "unreleased", "current", "finished"}

// subtype spells a catalog format the way Kitsu's filter expects it.
func subtype(format string) string {
	switch format {
	case "tv", "ova", "ona":
		return strings.ToUpper(format)
	}
	return format
}

// Catalog lists one page of the directory.
func (s *Provider) Catalog(ctx context.Context, q string, filter catalog.Filter, page int) (catalog.CatalogPage, error) {
	if _, err := pageParams(page); err != nil || utf8.RuneCountInString(q) > 200 {
		return catalog.CatalogPage{}, catalog.ErrInvalidInput
	}
	params, cutOut := listing(q, filter)
	if cutOut {
		return s.premieredPage(ctx, params, page)
	}
	return s.catalogPage(ctx, params, page)
}

// listing translates a directory listing into Kitsu's filters and order,
// without its page. It also reports whether the premiered titles have to be
// cut out of Kitsu's order, which happens when Kitsu cannot keep them alone.
func listing(q string, filter catalog.Filter) (url.Values, bool) {
	params := url.Values{"fields[anime]": {animeFields}}
	order := filter.Sort
	query := strings.ToLower(strings.Join(strings.Fields(q), " "))
	if query != "" {
		params.Set("filter[text]", query)
	} else if order == "" {
		order = catalog.SortRecent
	}
	if sort := catalogOrders[order]; sort != "" {
		params.Set("sort", sort)
	}
	narrow(params, filter, order)
	// Browsing the latest premieres leaves out the titles that are only
	// announced. A search keeps them, because a status filter makes Kitsu's
	// search match unrelated titles when few related ones have that status.
	if query != "" || order != catalog.SortRecent || filter.Status != "" {
		return params, false
	}
	// Kitsu applies a format filter to only the first value of a status list.
	if filter.Format != "" {
		return params, true
	}
	params.Set(statusFilter, "current,finished")
	return params, false
}

func narrow(params url.Values, filter catalog.Filter, order string) {
	for key, value := range map[string]string{
		statusFilter:      filter.Status,
		"filter[subtype]": subtype(filter.Format),
		// Kitsu keeps the titles that have every category listed.
		"filter[categories]": strings.Trim(filter.Genre+","+filter.Demographic, ","),
		"filter[season]":     filter.Season,
	} {
		if value != "" {
			params.Set(key, value)
		}
	}
	switch {
	case filter.Year != 0 && filter.Season != "":
		// Winter starts in December, so a season can begin the year before its own.
		params.Set("filter[seasonYear]", strconv.Itoa(filter.Year))
	case filter.Year != 0:
		params.Set("filter[year]", strconv.Itoa(filter.Year))
	case order == catalog.SortOldest:
		// Leave out the misdated titles, and the undated ones that no date orders.
		params.Set("filter[year]", fmt.Sprintf("%d..%d", earliestPremiere, catalog.LastYear(time.Now())))
	}
}

func (s *Provider) catalogPage(ctx context.Context, params url.Values, page int) (catalog.CatalogPage, error) {
	data, err := s.listingPage(ctx, params, page-1)
	if err != nil {
		return catalog.CatalogPage{}, err
	}
	entries, err := s.entries(data.Data)
	if err != nil {
		return catalog.CatalogPage{}, err
	}
	return catalog.CatalogPage{Entries: entries, Page: page, Total: data.Meta.Count, HasNext: data.Links.Next != ""}, nil
}

// premieredPage lists the premiered titles of a format, newest first. Kitsu
// orders the titles still to premiere ahead of them and the undated ones after
// them, so counting each status locates the requested page in that order.
func (s *Provider) premieredPage(ctx context.Context, params url.Values, page int) (catalog.CatalogPage, error) {
	counts, err := parallel.Map(ctx, premiereStatuses, func(ctx context.Context, status string) (int, error) {
		return s.count(ctx, params, status)
	})
	if err != nil {
		return catalog.CatalogPage{}, err
	}
	ahead, total := counts[0]+counts[1], counts[2]+counts[3]
	start := (page - 1) * catalog.PageSize
	if start >= total {
		return catalog.CatalogPage{Entries: []catalog.Anime{}, Page: page, Total: total}, nil
	}
	end := min(start+catalog.PageSize, total)
	resources, err := s.listingRange(ctx, params, ahead+start, ahead+end)
	if err != nil {
		return catalog.CatalogPage{}, err
	}
	// A title can premiere between the counts and the pages.
	resources = slices.DeleteFunc(resources, func(resource kitsuResource[kitsuAnime]) bool {
		return resource.Attributes.Status != "current" && resource.Attributes.Status != "finished"
	})
	entries, err := s.entries(resources)
	if err != nil {
		return catalog.CatalogPage{}, err
	}
	return catalog.CatalogPage{Entries: entries, Page: page, Total: total, HasNext: end < total}, nil
}

// count asks Kitsu how many titles of a listing have one status.
func (s *Provider) count(ctx context.Context, params url.Values, status string) (int, error) {
	query := url.Values{"fields[anime]": {"status"}, "page[limit]": {"1"}}
	for key, values := range params {
		if strings.HasPrefix(key, "filter[") {
			query[key] = values
		}
	}
	query.Set(statusFilter, status)
	var data kitsuPage[struct{}]
	if err := s.http.GetJSON(ctx, kitsuBase+"?"+query.Encode(), catalogTTL, &data); err != nil {
		return 0, err
	}
	if data.Data == nil {
		return 0, catalog.ErrUnavailable
	}
	return data.Meta.Count, nil
}

// listingPage reads one page of a listing. Every request has the directory's
// page size and starts at a multiple of it, because Kitsu orders the titles
// that tie differently for other sizes.
func (s *Provider) listingPage(ctx context.Context, params url.Values, index int) (kitsuPage[kitsuAnime], error) {
	query := maps.Clone(params)
	query.Set("page[limit]", strconv.Itoa(catalog.PageSize))
	query.Set("page[offset]", strconv.Itoa(index*catalog.PageSize))
	var data kitsuPage[kitsuAnime]
	if err := s.http.GetJSON(ctx, kitsuBase+"?"+query.Encode(), catalogTTL, &data); err != nil {
		return data, err
	}
	if data.Data == nil {
		return data, catalog.ErrUnavailable
	}
	return data, nil
}

// listingRange reads the titles of a listing from position from up to, but
// not including, position to, from the pages that hold them.
func (s *Provider) listingRange(ctx context.Context, params url.Values, from, to int) ([]kitsuResource[kitsuAnime], error) {
	first := from / catalog.PageSize
	indexes := make([]int, (to-1)/catalog.PageSize-first+1)
	for i := range indexes {
		indexes[i] = first + i
	}
	pages, err := parallel.Map(ctx, indexes, func(ctx context.Context, index int) (kitsuPage[kitsuAnime], error) {
		return s.listingPage(ctx, params, index)
	})
	if err != nil {
		return nil, err
	}
	var resources []kitsuResource[kitsuAnime]
	for _, page := range pages {
		resources = append(resources, page.Data...)
	}
	offset := first * catalog.PageSize
	return resources[min(from-offset, len(resources)):min(to-offset, len(resources))], nil
}

// entries turns Kitsu's resources into directory cards, keeping each resource
// for the detail page that its card opens.
func (s *Provider) entries(resources []kitsuResource[kitsuAnime]) ([]catalog.Anime, error) {
	entries := make([]catalog.Anime, 0, len(resources))
	for _, resource := range resources {
		if !catalog.ValidID(resource.ID) {
			return nil, catalog.ErrUnavailable
		}
		entries = append(entries, resource.Attributes.anime(resource.ID, false))
		s.rememberAnime(resource)
	}
	return entries, nil
}

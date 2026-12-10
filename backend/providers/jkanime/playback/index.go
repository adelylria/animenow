package playback

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/htmlnode"
	"github.com/adelylria/animenow/backend/providerhttp"
	jkcatalog "github.com/adelylria/animenow/backend/providers/jkanime/catalog"
)

var indexRoute = regexp.MustCompile(`['"]https://jkanime\.net/ajax/episodes/([1-9][0-9]*)/['"]`)
var imageName = regexp.MustCompile(`(?i)^[a-z0-9][a-z0-9_-]{0,150}\.(?:jpg|jpeg|webp|png)$`)

type chapterRow struct {
	ID     json.Number `json:"id"`
	Number json.Number `json:"number"`
	Title  string      `json:"title"`
	Image  string      `json:"image"`
}

type chapterIndex struct {
	Page    int          `json:"current_page"`
	Last    int          `json:"last_page"`
	PerPage int          `json:"per_page"`
	Total   *int         `json:"total"`
	Data    []chapterRow `json:"data"`

	scopedRows []chapterRow
}

// IndexPage describes published chapters. Audio, subtitles and playable copies
// are reported separately by the selected episode's language/server selector.
type IndexPage struct {
	PublisherID string                `json:"publisherId,omitempty"`
	Slug        string                `json:"slug,omitempty"` // Publisher slug used by its schedule.
	Page        int                   `json:"page"`
	Pages       int                   `json:"pages"`
	PageSize    int                   `json:"pageSize"`
	Total       int                   `json:"total"`
	Latest      string                `json:"latest"`
	Episodes    []Chapter             `json:"episodes"`
	Synopsis    *catalog.Introduction `json:"synopsis,omitempty"`
}

type Chapter struct {
	Number    string `json:"number"`
	Title     string `json:"title,omitempty"`
	Thumbnail string `json:"thumbnail,omitempty"`
}

type chapterForm struct {
	jkcatalog.SeriesPage
	id, token, latest string
}

func readChapterForm(series jkcatalog.SeriesPage) (chapterForm, error) {
	form := chapterForm{SeriesPage: series}
	for node := range series.Doc.Descendants() {
		switch {
		case node.Data == "meta" && htmlnode.Attribute(node, "name") == "csrf-token":
			form.token = htmlnode.Attribute(node, "content")
		case node.Data == "script":
			if m := indexRoute.FindStringSubmatch(htmlnode.TextContent(node)); m != nil {
				form.id = m[1]
			}
		case node.Data == "a" && htmlnode.Attribute(node, "id") == "uep":
			suffix, ok := strings.CutPrefix(htmlnode.Attribute(node, "href"), series.URL)
			if number := strings.TrimSuffix(suffix, "/"); ok && editions.ValidEpisode(number) {
				form.latest = number
			}
		}
	}
	if form.id == "" || form.token == "" {
		return form, providerhttp.ErrUnavailable
	}
	if series.Episodes.First > 0 {
		form.latest = ""
	}
	return form, nil
}

func withChapterForm[T any](ctx context.Context, client *providerhttp.Client, anime catalog.Anime, empty T, use func(chapterForm) (T, error)) (T, error) {
	for range 2 {
		series, err := jkcatalog.Open(ctx, client, anime)
		if err != nil || series.Doc == nil {
			return empty, err
		}
		form, err := readChapterForm(series)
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

func (f chapterForm) page(ctx context.Context, client *providerhttp.Client, page int) (chapterIndex, error) {
	if f.Episodes.First > 0 {
		return f.scopedPage(ctx, client, page)
	}
	return f.rawPage(ctx, client, page)
}

func (f chapterForm) rawPage(ctx context.Context, client *providerhttp.Client, page int) (chapterIndex, error) {
	var data chapterIndex
	if err := client.JKChapterIndex(ctx, f.URL, f.id, f.token, page, &data); err != nil {
		return data, err
	}
	if data.Page != page || data.Last < 1 || data.Last > 100000 || len(data.Data) > 100 || data.Data == nil {
		return data, providerhttp.ErrUnavailable
	}
	return data, nil
}

// SeriesTotal summarizes the publisher's first index page.
type SeriesTotal struct {
	Total         int
	IndexKnown    bool
	SeriesMissing bool
}

// PublishedTotal reads the same cached first page the edition listing uses.
// It does not resolve players or load the last page to find the newest chapter.
func PublishedTotal(ctx context.Context, client *providerhttp.Client, anime catalog.Anime) (SeriesTotal, error) {
	return withChapterForm(ctx, client, anime, SeriesTotal{SeriesMissing: true}, func(form chapterForm) (SeriesTotal, error) {
		data, err := form.page(ctx, client, 1)
		if err != nil || !data.validTotals() {
			return SeriesTotal{}, err
		}
		return SeriesTotal{Total: *data.Total, IndexKnown: true}, nil
	})
}

// Published fetches one page of the publicly listed catalogue, or a single
// exact match when number is provided. Neither operation visits an episode.
func Published(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, page int, number string) (IndexPage, error) {
	empty := IndexPage{Episodes: []Chapter{}}
	if page < 1 || page > 100000 || number != "" && !editions.ValidEpisode(number) {
		return empty, catalog.ErrInvalidInput
	}
	return withChapterForm(ctx, client, anime, empty, func(form chapterForm) (IndexPage, error) {
		data, err := form.page(ctx, client, page)
		if err != nil {
			return empty, err
		}
		if !data.validTotals() {
			return empty, providerhttp.ErrUnavailable
		}
		if page > data.Last {
			return empty, catalog.ErrInvalidInput
		}
		result := IndexPage{
			Page: page, Pages: data.Last, PageSize: data.PerPage, Total: *data.Total, PublisherID: form.id,
			Slug: form.Slug, Latest: form.latest, Episodes: []Chapter{}, Synopsis: form.Synopsis(),
		}
		if result.Total == 0 {
			result.Pages, result.Page = 0, 0
			return result, nil
		}
		result.Latest, err = form.latestNumber(ctx, client, data)
		if err != nil {
			return empty, err
		}
		if number != "" {
			result.Page, result.Episodes, err = form.find(ctx, client, data, anime.Title, number)
			return result, err
		}
		result.Episodes = chapters(anime.Title, data.Data, "")
		return result, nil
	})
}

func (d chapterIndex) validTotals() bool {
	if d.Total == nil || d.PerPage < 1 || d.PerPage > 100 {
		return false
	}
	total := *d.Total
	return total >= len(d.Data) && total <= d.Last*d.PerPage && d.Last == max(1, (total+d.PerPage-1)/d.PerPage)
}

func (f chapterForm) latestNumber(ctx context.Context, client *providerhttp.Client, data chapterIndex) (string, error) {
	if f.Episodes.First > 0 && len(data.scopedRows) > 0 {
		return data.scopedRows[len(data.scopedRows)-1].Number.String(), nil
	}
	if data.Page != data.Last {
		if f.latest != "" {
			return f.latest, nil
		}
		var err error
		data, err = f.page(ctx, client, data.Last)
		if err != nil {
			return "", err
		}
	}
	for i := len(data.Data) - 1; i >= 0; i-- {
		row := data.Data[i]
		if catalog.ValidID(row.ID.String()) && editions.ValidEpisode(row.Number.String()) {
			return row.Number.String(), nil
		}
	}
	return f.latest, nil
}

func (f chapterForm) find(ctx context.Context, client *providerhttp.Client, data chapterIndex, title, number string) (int, []Chapter, error) {
	if f.Episodes.First > 0 {
		for i, row := range data.scopedRows {
			if row.Number.String() == number {
				return chapterPage(i + 1), chapters(title, data.scopedRows[i:i+1], number), nil
			}
		}
		return 0, []Chapter{}, nil
	}
	// Number and position can differ (specials, missing numbers). Confirm the
	// chapter on the likely page; use the publisher's search for sparse series.
	integerPart, _, _ := strings.Cut(number, ".")
	n, _ := strconv.Atoi(integerPart)
	candidate := min(data.Last, (max(1, n)-1)/data.PerPage+1)
	if candidate != data.Page {
		var err error
		data, err = f.page(ctx, client, candidate)
		if err != nil {
			return 0, nil, err
		}
	}
	if found := chapters(title, data.Data, number); len(found) != 0 {
		return candidate, found, nil
	}
	var rows []chapterRow
	if err := client.JKChapterSearch(ctx, f.URL, f.id, f.token, number, &rows); err != nil {
		return 0, nil, err
	}
	if rows == nil {
		return 0, nil, providerhttp.ErrUnavailable
	}
	return 0, chapters(title, rows, number), nil
}

func chapters(title string, rows []chapterRow, number string) []Chapter {
	episodes := make([]Chapter, 0, len(rows))
	seen := make(map[string]bool)
	for _, row := range rows {
		n := row.Number.String()
		if !catalog.ValidID(row.ID.String()) || !editions.ValidEpisode(n) || seen[n] || (number != "" && n != number) {
			continue
		}
		seen[n] = true
		chapter := Chapter{Number: n, Title: strings.TrimSpace(row.Title)}
		if chapter.Title == n || chapter.Title == title+" "+n || chapter.Title == title+" - "+n {
			chapter.Title = ""
		}
		if imageName.MatchString(row.Image) {
			chapter.Thumbnail = "https://cdn.jkdesa.com/assets/images/animes/video/image_thumb/" + row.Image
		}
		episodes = append(episodes, chapter)
	}
	return episodes
}

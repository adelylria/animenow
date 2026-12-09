package playback

import (
	"context"
	"strconv"
	"strings"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
)

const listWindow = 4 // Each candidate requires reading its own language/server selector.

type position struct {
	page, index int
	descending  bool
}

func (p position) encode() string {
	order := "a"
	if p.descending {
		order = "d"
	}
	return order + ":" + strconv.Itoa(p.page) + ":" + strconv.Itoa(p.index)
}

func readPosition(cursor string) (position, error) {
	if cursor == "" {
		return position{page: 1}, nil
	}
	fields := strings.Split(cursor, ":")
	if len(fields) != 3 {
		return position{}, catalog.ErrInvalidInput
	}
	page, err1 := strconv.Atoi(fields[1])
	index, err2 := strconv.Atoi(fields[2])
	p := position{page: page, index: index, descending: fields[0] == "d"}
	if err1 != nil || err2 != nil || page < 1 || page > 100000 || index < -1 || index >= 100 || (!p.descending && index < 0) || p.encode() != cursor {
		return position{}, catalog.ErrInvalidInput
	}
	return p, nil
}

// List reads the languages and players advertised in each chapter's selector.
// Resolve checks the chosen player or MEGA file when the viewer starts playback.
func List(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, cursor string) (editions.ListPage, error) {
	return ListChapters(ctx, client, anime, cursor, nil)
}

// ListChapters returns the same window as List and can deliver each chapter's
// editions as soon as its selector has been read.
func ListChapters(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, cursor string, onChapter func([]editions.Edition)) (editions.ListPage, error) {
	p, err := readPosition(cursor)
	if err != nil {
		return editions.ListPage{}, err
	}
	return withChapterForm(ctx, client, anime, editions.ListPage{SeriesMissing: true}, func(form chapterForm) (editions.ListPage, error) {
		return form.list(ctx, client, p, cursor == "", onChapter)
	})
}

func (s chapterForm) list(ctx context.Context, client *providerhttp.Client, p position, initial bool, onChapter func([]editions.Edition)) (editions.ListPage, error) {
	data, err := s.page(ctx, client, p.page)
	if err != nil {
		return editions.ListPage{}, err
	}
	if initial && (s.latest != "" || s.Episodes.First > 0) {
		p.descending, p.index = true, -1
		if data.Last != p.page {
			p.page = data.Last
			data, err = s.page(ctx, client, p.page)
			if err != nil {
				return editions.ListPage{}, err
			}
		}
	}
	if p.index == -1 {
		p.index = len(data.Data) - 1
	}
	return s.listWindow(ctx, client, p, data, onChapter)
}

func (s chapterForm) listWindow(ctx context.Context, client *providerhttp.Client, p position, data chapterIndex, onChapter func([]editions.Edition)) (editions.ListPage, error) {
	step := 1
	if p.descending {
		step = -1
	}
	result := editions.ListPage{}
	for range listWindow {
		if p.index < 0 || p.index >= len(data.Data) {
			break
		}
		row := data.Data[p.index]
		p.index += step
		items, err := s.rowEditions(ctx, client, row)
		if err != nil {
			return result, err
		}
		result.Editions = append(result.Editions, items...)
		if onChapter != nil && len(items) != 0 {
			onChapter(items)
		}
	}
	switch {
	case p.index >= 0 && p.index < len(data.Data):
		result.Next = p.encode()
	case p.descending && p.page > 1:
		result.Next = position{page: p.page - 1, index: -1, descending: true}.encode()
	case !p.descending && p.page < data.Last:
		result.Next = position{page: p.page + 1}.encode()
	}
	return result, nil
}

func (s chapterForm) rowEditions(ctx context.Context, client *providerhttp.Client, row chapterRow) ([]editions.Edition, error) {
	number := row.Number.String()
	if !catalog.ValidID(row.ID.String()) || !editions.ValidEpisode(number) {
		return nil, nil
	}
	items, err := episodeEditions(ctx, client, s.SeriesPage, number)
	if err != nil {
		return nil, err
	}
	label := strings.TrimSpace(row.Title)
	if label != number && !strings.HasSuffix(label, " - "+number) {
		for i := range items {
			items[i].EpisodeTitle = label
		}
	}
	return items, nil
}

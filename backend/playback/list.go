package playback

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
)

// A list row identifies an edition. The full playback URL, including any
// private file key, is only needed when the user chooses the edition.
type ListedEdition struct {
	ID           string `json:"id"`
	Episode      string `json:"episode"`
	EpisodeTitle string `json:"episodeTitle,omitempty"`
	Provider     string `json:"provider"`
	Group        string `json:"group,omitempty"`
	Audio        string `json:"audio"`
	Language     string `json:"language"`
	Host         struct {
		Kind string `json:"kind"`
	} `json:"host"`
}

type Page struct {
	Editions      []ListedEdition `json:"editions"`
	Next          string          `json:"next,omitempty"`
	Partial       bool            `json:"partial,omitempty"`
	seriesMissing bool
}

func (s *Service) ListEpisode(ctx context.Context, id, number, sourceID string) (Page, error) {
	options, err := s.episodeOptions(ctx, id, number, sourceID, "", true)
	if err != nil {
		return Page{}, err
	}
	return Page{Editions: listed(options.Editions), Partial: len(options.Unavailable) > 0}, nil
}

func (s *Service) List(ctx context.Context, id, sourceID, cursor string) (Page, error) {
	return s.list(ctx, id, providerID(sourceID), cursor, nil)
}

func (s *Service) list(ctx context.Context, id string, sourceID providerID, cursor string, onChapter func([]ListedEdition)) (Page, error) {
	sourceID, valid := playbackSource(id, sourceID)
	p, ok := s.source(sourceID)
	if !ok || !valid || len(cursor) > 160 || strings.ContainsAny(cursor, "\r\n\x00") {
		return Page{}, catalog.ErrInvalidInput
	}
	key := id + "/" + string(sourceID) + "/" + cursor
	if cached, ok := s.pages.Get(key); ok {
		if onChapter != nil {
			onChapter(cached.Editions)
		}
		return cached, nil
	}
	anime, err := s.anime(ctx, id)
	if err != nil {
		return Page{}, err
	}
	data, err := s.providerPage(ctx, p, anime, cursor, onChapter)
	partial := err != nil && !errors.Is(err, providerhttp.ErrNotFound)
	if partial && len(data.Editions) == 0 {
		return Page{}, err
	}
	page := Page{Editions: listed(data.Editions), Next: data.Next, Partial: partial, seriesMissing: data.SeriesMissing}
	if page.Next != "" && page.Next == cursor {
		page.Next = ""
		page.Partial = true
	}
	if err := ctx.Err(); err != nil {
		return Page{}, err
	}
	if !page.Partial {
		s.pages.Put(key, page, 5*time.Minute)
	}
	return page, nil
}

func (s *Service) providerPage(ctx context.Context, p provider, anime catalog.Anime, cursor string, onChapter func([]ListedEdition)) (editions.ListPage, error) {
	if onChapter == nil {
		return p.list(ctx, s.http, anime, cursor)
	}
	return p.listChapters(ctx, s.http, anime, cursor, func(rows []editions.Edition) {
		onChapter(listed(rows))
	})
}

// Overlap verification with the next selector read. A single buffered chapter
// keeps the listing close to the verifier, and both use the same host queues.
func (s *Service) listWhileChecking(ctx context.Context, id string, source providerID, cursor string, verify func([]ListedEdition)) (Page, error) {
	chapters := make(chan []ListedEdition, 1)
	var page Page
	var err error
	go func() {
		defer close(chapters)
		page, err = s.list(ctx, id, source, cursor, func(rows []ListedEdition) {
			select {
			case chapters <- rows:
			case <-ctx.Done():
			}
		})
	}()
	for rows := range chapters {
		verify(rows)
	}
	return page, err
}

func listed(items []editions.Edition) []ListedEdition {
	rows := make([]ListedEdition, 0, len(items))
	seen := make(map[string]bool)
	for _, e := range items {
		if !playable(e) || seen[e.ID] {
			continue
		}
		seen[e.ID] = true
		row := ListedEdition{ID: e.ID, Episode: e.Episode, EpisodeTitle: e.EpisodeTitle, Provider: e.Provider, Group: e.Group, Audio: e.Audio, Language: e.Language}
		row.Host.Kind = e.Host.Kind
		rows = append(rows, row)
	}
	return rows
}

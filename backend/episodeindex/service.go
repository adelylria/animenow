// Package episodeindex reads published episodes and totals from the provider's index.
package episodeindex

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/cache"
	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
	jkplayback "github.com/adelylria/animenow/backend/providers/jkanime/playback"
	"github.com/adelylria/animenow/backend/providers/trescat"
)

type Status string

const (
	Complete Status = "complete"
	Unknown  Status = "unknown"
)

type Count struct {
	Count  int    `json:"count"`
	Status Status `json:"status"`
	// Stale marks a remembered total that is due to be read again.
	Stale bool `json:"stale,omitempty"`
}

type Service struct {
	client *providerhttp.Client
	anime  func(context.Context, string) (catalog.Anime, error)
	counts cache.Cache[remembered]
}

func New(client *providerhttp.Client, anime func(context.Context, string) (catalog.Anime, error)) *Service {
	return &Service{client: client, anime: anime, counts: cache.Cache[remembered]{Limit: rememberedLimit}}
}

// Count reads the first chapter index without opening any episode. A total
// read recently enough is not read again.
func (s *Service) Count(ctx context.Context, id string) (Count, error) {
	if !catalog.ValidID(id) {
		return Count{}, catalog.ErrInvalidInput
	}
	anime, err := s.anime(ctx, id)
	if err != nil {
		return Count{}, err
	}
	if known, ok := s.counts.Get(id); ok {
		if count := known.count(anime.Status, time.Now()); !count.Stale {
			return count, nil
		}
	}
	summary, err := jkplayback.PublishedTotal(ctx, s.client, anime)
	if err != nil {
		return Count{}, err
	}
	if !summary.IndexKnown && !summary.SeriesMissing {
		return Count{Status: Unknown}, nil
	}
	s.remember(id, summary.Total)
	return Count{Count: summary.Total, Status: Complete}, nil
}

// Page loads an index page or searches for an exact episode number.
func (s *Service) Page(ctx context.Context, id string, page int, number string) (jkplayback.IndexPage, error) {
	if !catalog.ValidAnimeID(id) || page < 1 || page > 100000 || number != "" && !editions.ValidEpisode(number) {
		return jkplayback.IndexPage{}, catalog.ErrInvalidInput
	}
	if _, ok := catalog.ThreeCatProgram(id); ok {
		return s.officialPage(ctx, id, page, number)
	}
	anime, err := s.anime(ctx, id)
	if err != nil {
		return jkplayback.IndexPage{}, err
	}
	return jkplayback.Published(ctx, s.client, anime, page, number)
}

// Upcoming is the episode that follows another one in the publisher's index.
type Upcoming struct {
	Episode *jkplayback.Chapter `json:"episode,omitempty"` // Missing when no later episode is published.
	Latest  string              `json:"latest"`
}

// Next finds the published episode after the given one, or the first episode
// when after is empty. Index pages share the provider cache with the episode list.
func (s *Service) Next(ctx context.Context, id, after string) (Upcoming, error) {
	if after != "" && !editions.ValidEpisode(after) {
		return Upcoming{}, catalog.ErrInvalidInput
	}
	if after == "" {
		first, err := s.Page(ctx, id, 1, "")
		return upcoming(first, 0), err
	}
	found, err := s.Page(ctx, id, 1, after)
	if err != nil {
		return Upcoming{}, err
	}
	if found.Page == 0 {
		return s.nextNumber(ctx, id, after, found.Latest)
	}
	block, err := s.Page(ctx, id, found.Page, "")
	if err != nil {
		return Upcoming{}, err
	}
	i := slices.IndexFunc(block.Episodes, func(c jkplayback.Chapter) bool { return c.Number == after })
	if i >= 0 && i+1 < len(block.Episodes) {
		return upcoming(block, i+1), nil
	}
	if i < 0 || block.Page >= block.Pages {
		return Upcoming{Latest: block.Latest}, nil
	}
	following, err := s.Page(ctx, id, block.Page+1, "")
	return upcoming(following, 0), err
}

// nextNumber looks for the following whole number when the index does not
// place the episode in a block, as with specials or sparse numbering.
func (s *Service) nextNumber(ctx context.Context, id, after, latest string) (Upcoming, error) {
	whole, _, _ := strings.Cut(after, ".")
	n, _ := strconv.Atoi(whole) // A valid episode starts with digits.
	guess := strconv.Itoa(n + 1)
	if !editions.ValidEpisode(guess) {
		return Upcoming{Latest: latest}, nil
	}
	found, err := s.Page(ctx, id, 1, guess)
	if err != nil {
		return Upcoming{}, err
	}
	if len(found.Episodes) == 0 {
		return Upcoming{Latest: latest}, nil
	}
	return upcoming(found, 0), nil
}

func upcoming(page jkplayback.IndexPage, i int) Upcoming {
	result := Upcoming{Latest: page.Latest}
	if i < len(page.Episodes) {
		episode := page.Episodes[i]
		result.Episode = &episode
	}
	return result
}

func (s *Service) officialPage(ctx context.Context, id string, page int, number string) (jkplayback.IndexPage, error) {
	episodes, err := trescat.OfficialEpisodes(ctx, s.client, id)
	if err != nil {
		return jkplayback.IndexPage{}, err
	}
	const size = 16
	result := jkplayback.IndexPage{
		PublisherID: id, PageSize: size, Pages: (len(episodes) + size - 1) / size, Total: len(episodes),
		Episodes: []jkplayback.Chapter{},
	}
	if len(episodes) == 0 {
		return result, nil
	}
	result.Latest = episodes[len(episodes)-1].Number
	if number != "" {
		i := slices.IndexFunc(episodes, func(e trescat.OfficialEpisode) bool { return e.Number == number })
		if i >= 0 {
			result.Page = i/size + 1
			result.Episodes = append(result.Episodes, officialChapter(episodes[i]))
		}
		return result, nil
	}
	if page > result.Pages {
		return jkplayback.IndexPage{}, catalog.ErrInvalidInput
	}
	result.Page = page
	first := (page - 1) * size
	for _, e := range episodes[first:min(first+size, len(episodes))] {
		result.Episodes = append(result.Episodes, officialChapter(e))
	}
	return result, nil
}

func officialChapter(e trescat.OfficialEpisode) jkplayback.Chapter {
	return jkplayback.Chapter{Number: e.Number, Title: e.Title, Thumbnail: e.Thumbnail}
}

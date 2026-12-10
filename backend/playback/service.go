// Package playback lists available editions of an anime and resolves a selection.
package playback

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/adelylria/animenow/backend/cache"
	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/fansubscat"
	jkplayback "github.com/adelylria/animenow/backend/providers/jkanime/playback"
	"github.com/adelylria/animenow/backend/providers/pokemon"
	"github.com/adelylria/animenow/backend/providers/trescat"
)

type Result struct {
	Editions    []editions.Edition `json:"editions"`
	Unavailable []string           `json:"unavailable"`
}

type providerID string

const (
	providerJKAnime providerID = "jkanime"
	providerFansubs providerID = "fansubscat"
	provider3Cat    providerID = "3cat"
	providerPokemon providerID = "pokemon"
)

type provider struct {
	id             providerID
	name           string
	lookup         func(context.Context, *providerhttp.Client, catalog.Anime, string) ([]editions.Edition, error)
	list           func(context.Context, *providerhttp.Client, catalog.Anime, string) (editions.ListPage, error)
	resolve        func(context.Context, *providerhttp.Client, catalog.Anime, string, string) (editions.Edition, error)
	advertised     func(context.Context, *providerhttp.Client, catalog.Anime, string) ([]editions.Edition, error)
	listChapters   func(context.Context, *providerhttp.Client, catalog.Anime, string, func([]editions.Edition)) (editions.ListPage, error)
	publishedTotal func(context.Context, *providerhttp.Client, catalog.Anime) (jkplayback.SeriesTotal, error)
	// officialPlayer can replace a selected external edition with the
	// publisher's embedded player. It is never called while listing.
	officialPlayer func(context.Context, *providerhttp.Client, editions.Edition) (editions.Edition, error)
}

type Service struct {
	http      *providerhttp.Client
	anime     func(context.Context, string) (catalog.Anime, error)
	providers []provider
	recent    cache.Cache[Result]
	pages     cache.Cache[Page]
}

func New(client *providerhttp.Client, anime func(context.Context, string) (catalog.Anime, error)) *Service {
	return &Service{http: client, anime: anime, providers: []provider{
		{id: providerJKAnime, name: "JKAnime", lookup: jkplayback.Lookup, list: jkplayback.List,
			resolve: jkplayback.Resolve, advertised: jkplayback.Advertised, listChapters: jkplayback.ListChapters,
			publishedTotal: jkplayback.PublishedTotal},
		{id: providerFansubs, name: "Fansubs.cat", lookup: fansubscat.Lookup, list: fansubscat.List,
			resolve: fansubscat.Resolve, advertised: fansubscat.Advertised},
		{id: provider3Cat, name: "3Cat", lookup: trescat.Lookup, list: trescat.List, officialPlayer: trescat.OfficialPlayer},
		{id: providerPokemon, name: "Pokémon España", lookup: pokemon.Lookup, list: pokemon.List},
	}}
}

func (s *Service) Lookup(ctx context.Context, id, number string) (Result, error) {
	return s.LookupProvider(ctx, id, number, "", "")
}

func (s *Service) source(id providerID) (provider, bool) {
	for _, p := range s.providers {
		if p.id == id {
			return p, true
		}
	}
	return provider{}, false
}

// Provider-specific series identities are resolved only by their own source.
func playbackSource(animeID string, sourceID providerID) (providerID, bool) {
	if _, ok := catalog.JKAnimeSlug(animeID); ok {
		return providerJKAnime, sourceID == "" || sourceID == providerJKAnime
	}
	if _, ok := catalog.ThreeCatProgram(animeID); ok {
		return provider3Cat, sourceID == "" || sourceID == provider3Cat
	}
	return sourceID, catalog.ValidID(animeID)
}

// LookupProvider verifies the selected episode against its source. Clients of
// the original endpoint can still omit the provider to query all sources.
func (s *Service) LookupProvider(ctx context.Context, id, number, sourceID, editionID string) (Result, error) {
	result, err := s.episodeOptions(ctx, id, number, sourceID, editionID, false)
	if err != nil || editionID == "" || len(result.Editions) != 1 {
		return result, err
	}
	source, _ := playbackSource(id, providerID(sourceID))
	p, ok := s.source(source)
	if !ok || p.officialPlayer == nil {
		return result, nil
	}
	original := result.Editions[0]
	edition, err := p.officialPlayer(ctx, s.http, original)
	if err != nil {
		return Result{}, err
	}
	if edition != original && playable(edition) {
		result.Editions = []editions.Edition{edition}
	}
	return result, nil
}

func (s *Service) episodeOptions(ctx context.Context, id, number, sourceID, editionID string, listOnly bool) (Result, error) {
	source, valid := playbackSource(id, providerID(sourceID))
	if !valid || !editions.ValidEpisode(number) || len(editionID) > 100 ||
		strings.ContainsAny(editionID, "/\r\n\x00") || (editionID != "" && source == "") {
		return Result{}, catalog.ErrInvalidInput
	}
	providers := s.providers
	if source != "" {
		p, ok := s.source(source)
		if !ok {
			return Result{}, catalog.ErrInvalidInput
		}
		providers = []provider{p}
	}
	key := episodeCacheKey(id, number, source, editionID, listOnly)
	if cached, ok := s.recent.Get(key); ok {
		return cached, nil
	}
	if editionID != "" && !listOnly {
		if verified, ok := s.verifiedListedCopy(id, number, editionID, providers[0]); ok {
			return verified, nil
		}
	}
	anime, err := s.anime(ctx, id)
	if err != nil {
		return Result{}, err
	}
	replies := s.episodeReplies(ctx, anime, providers, number, editionID, listOnly)
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	result := mergeEpisodeReplies(replies, number, editionID)
	s.recent.Put(key, result, result.cacheTTL())
	return result, nil
}

func episodeCacheKey(id, number string, source providerID, editionID string, listOnly bool) string {
	key := id + "/" + number + "/" + string(source) + "/" + editionID
	if listOnly {
		return "listed/" + key
	}
	return key
}

func (s *Service) verifiedListedCopy(id, number, editionID string, source provider) (Result, bool) {
	// A provider without an advertised-only listing uses its fully verified
	// lookup. Reuse that result without extending the listing's expiration.
	if source.advertised != nil || source.resolve != nil {
		return Result{}, false
	}
	for _, scope := range []providerID{source.id, ""} {
		key := episodeCacheKey(id, number, scope, "", true)
		list, ok := s.recent.Get(key)
		if !ok || slices.Contains(list.Unavailable, source.name) {
			continue
		}
		for _, edition := range list.Editions {
			if edition.Provider == string(source.id) && edition.ID == editionID {
				return Result{Editions: []editions.Edition{edition}, Unavailable: []string{}}, true
			}
		}
	}
	return Result{}, false
}

type episodeReply struct {
	provider string
	editions []editions.Edition
	err      error
}

func (s *Service) episodeReplies(ctx context.Context, anime catalog.Anime, providers []provider, number, editionID string, listOnly bool) []episodeReply {
	replies := make([]episodeReply, len(providers))
	slots := make(chan struct{}, 2)
	var wg sync.WaitGroup
	for i, source := range providers {
		wg.Go(func() {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				return
			}
			items, err := source.episode(ctx, s.http, anime, number, editionID, listOnly)
			replies[i] = episodeReply{source.name, items, err}
		})
	}
	wg.Wait()
	return replies
}

func (p provider) episode(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, number, editionID string, listOnly bool) ([]editions.Edition, error) {
	if editionID != "" && p.resolve != nil {
		e, err := p.resolve(ctx, client, anime, number, editionID)
		return []editions.Edition{e}, err
	}
	if listOnly && p.advertised != nil {
		return p.advertised(ctx, client, anime, number)
	}
	return p.lookup(ctx, client, anime, number)
}

func mergeEpisodeReplies(replies []episodeReply, number, editionID string) Result {
	result := Result{Editions: []editions.Edition{}, Unavailable: []string{}}
	seen := map[string]bool{}
	for _, r := range replies {
		if r.err != nil && !errors.Is(r.err, providerhttp.ErrNotFound) {
			result.Unavailable = append(result.Unavailable, r.provider)
		}
		for _, e := range r.editions {
			if seen[e.ID] || e.Episode != number || (editionID != "" && e.ID != editionID) || !playable(e) {
				continue
			}
			seen[e.ID] = true
			result.Editions = append(result.Editions, e)
		}
	}
	slices.SortStableFunc(result.Editions, func(a, b editions.Edition) int { return preference(a) - preference(b) })
	return result
}

func (result Result) cacheTTL() time.Duration {
	if len(result.Unavailable) != 0 {
		return 15 * time.Second
	}
	if slices.ContainsFunc(result.Editions, func(e editions.Edition) bool {
		return e.Host.Kind == "jk-desu" || e.Host.Kind == "jk-magi"
	}) {
		// The embedded player addresses can rotate independently of the episode.
		return time.Minute
	}
	return 5 * time.Minute
}

func preference(e editions.Edition) int {
	switch {
	case e.Audio == "ja" && e.Language == "es":
		return 0
	case e.Audio == "ja" && e.Language == "ca":
		return 1
	case e.Audio == "es":
		return 2
	case e.Audio == editions.LatinAmericanSpanish:
		// Spain's dubs come first; the Latin American one is a fallback.
		return 4
	default:
		return 3
	}
}

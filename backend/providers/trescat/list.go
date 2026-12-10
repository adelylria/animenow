package trescat

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"time"
	_ "time/tzdata" // 3Cat publishes local times without an offset, including on Windows.

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
)

var localOrdinal = regexp.MustCompile(`^T[0-9]+xC[0-9]+ +- +`)

func (s series) episodeNumber(local int) int {
	for _, seq := range s.sequences {
		if seq.localFirst <= local && local <= seq.localFirst+(seq.last-seq.first) {
			return seq.first + local - seq.localFirst
		}
	}
	return 0
}

func (video listing) publishedAt(now time.Time, zone *time.Location) bool {
	start, err := time.ParseInLocation(broadcastLayout, video.Published, zone)
	if err != nil || start.After(now) {
		return false
	}
	if video.Expires == "" {
		return true
	}
	end, err := time.ParseInLocation(broadcastLayout, video.Expires, zone)
	return err == nil && end.After(now)
}

func listingPage(cursor string) (int, error) {
	if cursor == "" {
		return 1, nil
	}
	n, err := strconv.ParseUint(cursor, 10, 31)
	if err != nil || n < 1 || strconv.FormatUint(n, 10) != cursor {
		return 0, providerhttp.ErrInvalidInput
	}
	return int(n), nil
}

// List reads a single page of full episodes advertised by 3Cat. Lookup verifies
// the selected video's media and regional availability when the viewer opens it.
func List(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, cursor string) (editions.ListPage, error) {
	if _, ok := catalog.ThreeCatProgram(anime.ID); ok {
		return listOfficial(ctx, client, anime, cursor)
	}
	s, ok := programs[anime.ID]
	if !ok {
		return editions.ListPage{}, nil
	}
	page, err := listingPage(cursor)
	if err != nil {
		return editions.ListPage{}, err
	}
	fields := url.Values{
		"items_pagina": {strconv.Itoa(catalog.PageSize)}, "pagina": {strconv.Itoa(page)}, "ordre": {"capitol"},
	}
	data, err := readListings(ctx, client, s.program, fields)
	if errors.Is(err, providerhttp.ErrNotFound) {
		return editions.ListPage{}, nil
	}
	if err != nil {
		return editions.ListPage{}, err
	}
	zone, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		return editions.ListPage{}, err
	}
	result := editions.ListPage{}
	pagination := data.Response.Pagination
	if pagination.Page == page && pagination.Page < pagination.Pages {
		result.Next = strconv.Itoa(page + 1)
	}
	now := time.Now()
	for _, video := range data.Response.Items.Videos {
		number := s.episodeNumber(video.Number)
		if number == 0 || !video.matches(chapter{s.program, video.Number}) || !video.publishedAt(now, zone) {
			continue
		}
		path := s.path + video.Slug + "/video/" + strconv.Itoa(video.ID) + "/"
		if !publicEpisodePath.MatchString(path) {
			continue
		}
		e := officialEdition(anime, strconv.Itoa(number), video.ID, "https://www.3cat.cat"+path)
		// titol_promo can advertise the whole series; titol names this episode.
		e.EpisodeTitle = localOrdinal.ReplaceAllString(video.Title, "")
		result.Editions = append(result.Editions, e)
	}
	return result, nil
}

// listOfficial returns every episode of a program in 3Cat's own catalog on a
// single page.
func listOfficial(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, cursor string) (editions.ListPage, error) {
	if cursor != "" {
		return editions.ListPage{}, providerhttp.ErrInvalidInput
	}
	items, err := officialEditions(ctx, client, anime, "")
	return editions.ListPage{Editions: items}, err
}

package trescat

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
)

// Keep a list of supported program identities; their catalogue data is live.
var officialPrograms = map[int]string{
	75816: "valentina-de-montblanc",
}

// OfficialEpisode pairs an episode number with its verified 3Cat video identity.
type OfficialEpisode struct {
	Number    string
	Title     string
	PageURL   string
	VideoID   int
	Thumbnail string
	AirDate   string
}

type programImage struct {
	URL  string `json:"text"`
	Size string `json:"mida"`
	Role string `json:"rel_name"`
}

var imageURL = regexp.MustCompile(`^https://img\.3cat\.cat/multimedia/(?:jpg|jpeg|png|webp)/[0-9]/[0-9]/[0-9]+\.(?:jpg|jpeg|png|webp)$`)

func programImageURL(images []programImage, role, size string) string {
	var fallback string
	for _, image := range images {
		if !strings.EqualFold(image.Role, role) || !imageURL.MatchString(image.URL) {
			continue
		}
		if image.Size == size {
			return image.URL
		}
		if fallback == "" {
			fallback = image.URL
		}
	}
	return fallback
}

func officialProgram(id string) (int, string, error) {
	program, ok := catalog.ThreeCatProgram(id)
	if !ok {
		return 0, "", catalog.ErrInvalidInput
	}
	slug, ok := officialPrograms[program]
	if !ok {
		return 0, "", catalog.ErrNotFound
	}
	return program, slug, nil
}

// OfficialEpisodes reads one bounded listing for the supported 3Cat programs.
// The same cached response supplies the catalogue, index and playback choices.
func OfficialEpisodes(ctx context.Context, client *providerhttp.Client, id string) ([]OfficialEpisode, error) {
	program, _, err := officialProgram(id)
	if err != nil {
		return nil, err
	}
	const batchSize = 100
	fields := url.Values{
		"items_pagina": {strconv.Itoa(batchSize)}, "pagina": {"1"}, "ordre": {"capitol"},
	}
	data, err := readListings(ctx, client, program, fields)
	if errors.Is(err, providerhttp.ErrNotFound) {
		return []OfficialEpisode{}, nil
	}
	if err != nil {
		return nil, err
	}
	rows := data.Response.Items.Videos
	if data.Response.Pagination.Total > len(rows) || len(rows) > batchSize {
		return nil, catalog.ErrUnavailable
	}
	zone, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		return nil, err
	}
	return officialEpisodes(rows, program, time.Now(), zone)
}

const broadcastLayout = "02/01/2006 15:04:05"

func officialEpisodes(rows []listing, program int, now time.Time, zone *time.Location) ([]OfficialEpisode, error) {
	byNumber := make(map[int]OfficialEpisode, len(rows))
	for _, row := range rows {
		if row.Number < 1 || !row.matches(chapter{program, row.Number}) || !row.publishedAt(now, zone) {
			continue
		}
		path := "/3cat/" + row.Slug + "/video/" + strconv.Itoa(row.ID) + "/"
		if !publicEpisodePath.MatchString(path) {
			continue
		}
		if previous, ok := byNumber[row.Number]; ok && previous.VideoID != row.ID {
			return nil, catalog.ErrUnavailable
		}
		published, err := time.ParseInLocation(broadcastLayout, row.Published, zone)
		if err != nil {
			return nil, err
		}
		byNumber[row.Number] = OfficialEpisode{
			Number: strconv.Itoa(row.Number), Title: strings.TrimSpace(localOrdinal.ReplaceAllString(row.Title, "")),
			PageURL: playerOrigin + path, VideoID: row.ID, AirDate: published.Format(time.DateOnly),
			Thumbnail: programImageURL(row.Images.Items, "KEYVIDEO", "320x180"),
		}
	}
	keys := make([]int, 0, len(byNumber))
	for number := range byNumber {
		keys = append(keys, number)
	}
	slices.Sort(keys)
	episodes := make([]OfficialEpisode, 0, len(keys))
	for _, number := range keys {
		episodes = append(episodes, byNumber[number])
	}
	return episodes, nil
}

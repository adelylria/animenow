// Package trescat resolves Catalan dubs to the broadcaster's own episode player.
package trescat

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
)

type chapter struct {
	program int
	number  int // Absolute number used by 3Cat across its seasons.
}

type sequence struct {
	first, last, localFirst int
}

type series struct {
	program   int
	path      string
	sequences []sequence
}

// 3Cat's published batch of 228 One Piece episodes begins with 517 (its
// chapter 516) and omits the crossovers 542 and 590. Both lookup directions
// use the same boundaries.
// https://contractaciopublica.cat/portal-api/descarrega-document/301148957/78688AA15C24B4A7EA1F01D0D7090671
var programs = map[string]series{
	"12":  {201374971, "/tv3/sx3/", []sequence{{517, 541, 516}, {543, 589, 541}, {591, 746, 588}}},
	"199": {48836, "/3cat/", []sequence{{1, 153, 1}}}, // Dragon Ball (1986)
}

func matchChapter(kitsuID, episode string) (chapter, bool) {
	n, err := strconv.Atoi(episode)
	if err != nil || n < 1 || strconv.Itoa(n) != episode {
		return chapter{}, false
	}
	s := programs[kitsuID]
	for _, seq := range s.sequences {
		if seq.first <= n && n <= seq.last {
			return chapter{s.program, seq.localFirst + n - seq.first}, true
		}
	}
	return chapter{}, false
}

type language struct {
	ID   string `json:"id"`
	Main bool   `json:"main"`
}

func catalanAudio(languages []language) bool {
	for _, l := range languages {
		if l.Main && l.ID == "PU_CATALA" {
			return true
		}
	}
	return false
}

type listing struct {
	ID        int        `json:"id"`
	Number    int        `json:"capitol"`
	Kind      string     `json:"tipus_contingut"`
	Audio     []language `json:"puidioma"`
	Slug      string     `json:"nom_friendly"`
	Title     string     `json:"titol"`
	Published string     `json:"data_publicacio"`
	Expires   string     `json:"data_caducitat"`
	Images    struct {
		Items []programImage `json:"imatge"`
	} `json:"imatges"`
	Programs struct {
		Program []struct {
			ID string `json:"id"`
		} `json:"programa"`
	} `json:"programes"`
}

func (l listing) matches(want chapter) bool {
	if l.ID <= 0 || l.Number != want.number || l.Kind != "PPD" || !catalanAudio(l.Audio) {
		return false
	}
	for _, program := range l.Programs.Program {
		if program.ID == strconv.Itoa(want.program) {
			return true
		}
	}
	return false
}

type listingResponse struct {
	Response struct {
		Status string `json:"status"`
		Items  struct {
			Videos []listing `json:"item"`
		} `json:"items"`
		Pagination struct {
			Total int `json:"total_items"`
			Page  int `json:"pagina_actual"`
			Pages int `json:"total_pagines"`
		} `json:"paginacio"`
	} `json:"resposta"`
}

func readListings(ctx context.Context, client *providerhttp.Client, program int, fields url.Values) (listingResponse, error) {
	fields.Set("_format", "json")
	fields.Set("perfil", "pc")
	fields.Set("tipus_contingut", "PPD")
	fields.Set("programatv_id", strconv.Itoa(program))
	var data listingResponse
	err := client.GetJSON(ctx, "https://api.3cat.cat/videos?"+fields.Encode(), 10*time.Minute, &data)
	if err == nil && data.Response.Status != "OK" {
		err = providerhttp.ErrUnavailable
	}
	return data, err
}

func findVideo(ctx context.Context, client *providerhttp.Client, want chapter) (int, error) {
	fields := url.Values{"items_pagina": {"4"}, "capitol": {strconv.Itoa(want.number)}}
	data, err := readListings(ctx, client, want.program, fields)
	if err != nil {
		return 0, err
	}
	if data.Response.Pagination.Total > len(data.Response.Items.Videos) {
		return 0, nil
	}
	id := 0
	for _, video := range data.Response.Items.Videos {
		if video.matches(want) {
			if id != 0 && id != video.ID {
				return 0, nil
			}
			id = video.ID
		}
	}
	return id, nil
}

type broadcastTime struct {
	UTC time.Time `json:"utc"`
}

type playerInfo struct {
	ID      int           `json:"id"`
	Program int           `json:"programa_id"`
	Number  int           `json:"capitol"`
	Kind    string        `json:"tipus_contingut"`
	URL     string        `json:"permalink"`
	Start   broadcastTime `json:"data_emissio"`
	End     broadcastTime `json:"data_caducitat"`
	Status  struct {
		Active bool `json:"actiu"`
	} `json:"estat"`
}

type playerResponse struct {
	Info  playerInfo `json:"informacio"`
	Audio []language `json:"idiomes"`
	Media struct {
		Files []struct {
			Active bool   `json:"active"`
			File   string `json:"file"`
		} `json:"url"`
	} `json:"media"`
}

var publicEpisodePath = regexp.MustCompile(`^/(?:3cat|tv3/sx3)/[a-z0-9-]+/video/[1-9][0-9]*/$`)

func (p playerResponse) episodePage(want chapter, id int, now time.Time) string {
	i := p.Info
	if !i.Status.Active || i.ID != id || i.Number != want.number || i.Program != want.program || i.Kind != "PPD" ||
		i.Start.UTC.After(now) || (!i.End.UTC.IsZero() && !i.End.UTC.After(now)) || !catalanAudio(p.Audio) {
		return ""
	}
	u, err := url.Parse(i.URL)
	if err != nil || u.Scheme != "https" || u.Host != "www.3cat.cat" || u.User != nil ||
		u.ForceQuery || u.RawQuery != "" || u.Fragment != "" || !publicEpisodePath.MatchString(u.EscapedPath()) ||
		!strings.HasSuffix(u.Path, "/video/"+strconv.Itoa(id)+"/") {
		return ""
	}
	// The player response reflects the caller's region. A subtitle track or
	// a catalog listing alone does not establish an available Catalan dub.
	for _, rendition := range p.Media.Files {
		file, err := url.Parse(rendition.File)
		if rendition.Active && err == nil && file.Scheme == "https" && file.Hostname() != "" {
			return i.URL
		}
	}
	return ""
}

// Lookup returns the official 3Cat page, preserving its regional and embedding restrictions.
func Lookup(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, episode string) ([]editions.Edition, error) {
	if _, ok := catalog.ThreeCatProgram(anime.ID); ok {
		return officialEditions(ctx, client, anime, episode)
	}
	want, ok := matchChapter(anime.ID, episode)
	if !ok {
		return nil, nil
	}
	id, err := findVideo(ctx, client, want)
	if errors.Is(err, providerhttp.ErrNotFound) || (err == nil && id == 0) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	address := "https://api-media.3cat.cat/pvideo/media.jsp?media=video&format=dm&profile=pc_3cat&idint=" + strconv.Itoa(id)
	var player playerResponse
	err = client.GetJSON(ctx, address, 5*time.Minute, &player)
	if errors.Is(err, providerhttp.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	page := player.episodePage(want, id, time.Now())
	if page == "" {
		return nil, nil
	}
	return []editions.Edition{officialEdition(anime, episode, id, page)}, nil
}

func officialEdition(anime catalog.Anime, episode string, id int, page string) editions.Edition {
	return editions.Edition{
		ID: "3cat-" + strconv.Itoa(id), SeriesID: anime.ID, Series: anime.Title, Episode: episode,
		Provider: "3cat", Group: "3Cat / SX3", Audio: "ca", PageURL: page,
		Host: editions.Host{Kind: "external", URL: page},
	}
}

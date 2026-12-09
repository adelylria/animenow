// Package fansubscat locates numbered editions in the publisher's Catalan anime catalogue.
package fansubscat

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/htmlnode"
	"github.com/adelylria/animenow/backend/providerhttp"
	"golang.org/x/net/html"
)

const origin = "https://anime.fansubs.cat"

var (
	versionPath = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*/[a-z0-9][a-z0-9+_-]*$`)
	chapter     = regexp.MustCompile(`^Capítol (\d{1,6}(?:[.,]\d{1,3})?)(?:\s*:|$)`)
)

func Lookup(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, episode string) ([]editions.Edition, error) {
	items, err := Advertised(ctx, client, anime, episode)
	if err != nil {
		return nil, err
	}
	return verifyEmbeds(ctx, client, items)
}

// Resolve verifies the official embed for the selected file, even when the
// publisher supplies several alternate encodings or corrections for an episode.
func Resolve(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, episode, id string) (editions.Edition, error) {
	items, err := Advertised(ctx, client, anime, episode)
	if err != nil {
		return editions.Edition{}, err
	}
	for _, item := range items {
		if item.ID == id {
			checked, err := verifyEmbeds(ctx, client, []editions.Edition{item})
			if err != nil {
				return editions.Edition{}, err
			}
			if len(checked) == 1 {
				return checked[0], nil
			}
			break
		}
	}
	return editions.Edition{}, catalog.ErrNotFound
}

// Advertised returns the editions published in the catalogue for this chapter.
func Advertised(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, episode string) ([]editions.Edition, error) {
	if !editions.ValidEpisode(episode) {
		return nil, nil
	}
	doc, err := seriesPage(ctx, client, anime)
	if err != nil || doc == nil {
		return nil, err
	}
	return versionEditions(doc, anime.Title, episode), nil
}

func seriesPage(ctx context.Context, client *providerhttp.Client, anime catalog.Anime) (*html.Node, error) {
	slug := editions.Slug(anime.Title)
	start, err := time.Parse(time.DateOnly, anime.StartDate)
	if slug == "" || err != nil {
		return nil, nil
	}
	search, err := client.GetHTML(ctx, origin+"/autocomplete.php?query="+url.QueryEscape(anime.Title), 6*time.Hour)
	if err != nil {
		return nil, err
	}
	address := seriesAddress(search, slug)
	if address == "" {
		return nil, nil
	}
	doc, err := client.GetHTML(ctx, address, time.Hour)
	if errors.Is(err, providerhttp.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !matchesSeries(doc, slug, start.Format("2006")) {
		return nil, nil
	}
	return doc, nil
}

func verifyEmbeds(ctx context.Context, client *providerhttp.Client, items []editions.Edition) ([]editions.Edition, error) {
	verified := make([]editions.Edition, 0, len(items))
	for _, item := range items[:min(len(items), 4)] {
		embed, err := client.GetHTML(ctx, item.Host.URL, 15*time.Minute)
		if errors.Is(err, providerhttp.ErrNotFound) {
			continue
		}
		if err != nil {
			if len(verified) > 0 {
				break
			}
			return nil, err
		}
		id := strings.TrimPrefix(item.Host.URL, origin+"/embed/")
		for n := range embed.Descendants() {
			if htmlnode.HasClass(n, "embed-data") && htmlnode.Attribute(n, "data-file-id") == id {
				verified = append(verified, item)
				break
			}
		}
	}
	return verified, nil
}

func hasNamedSeries(link *html.Node, title string) bool {
	for label := range link.Descendants() {
		if htmlnode.HasClass(label, "autocomplete-name") && editions.Slug(htmlnode.TextContent(label)) == title {
			return true
		}
	}
	return false
}

// Autocomplete can return several groups for one series. Refuse distinct series
// with the same title. A direct, verified series URL also handles truncated results.
func seriesAddress(doc *html.Node, title string) string {
	var selected, series string
	for n := range doc.Descendants() {
		if n.Data != "a" || !htmlnode.HasClass(n, "autocomplete-item") {
			continue
		}
		href := htmlnode.Attribute(n, "href")
		version, ok := strings.CutPrefix(href, origin+"/")
		if !ok || !versionPath.MatchString(version) || !hasNamedSeries(n, title) {
			continue
		}
		slug, _, _ := strings.Cut(version, "/")
		if selected != "" && series != slug {
			return ""
		}
		selected, series = href, slug
	}
	if selected == "" {
		return origin + "/" + url.PathEscape(title)
	}
	return selected
}

func matchesSeries(doc *html.Node, title, year string) bool {
	var hasTitle, hasYear, isCatalan bool
	for n := range doc.Descendants() {
		switch {
		case htmlnode.HasClass(n, "series-title"):
			hasTitle = editions.Slug(htmlnode.TextContent(n)) == title
		case htmlnode.HasClass(n, "series-additional-data"):
			for field := range strings.SplitSeq(htmlnode.TextContent(n), "•") {
				if strings.TrimSpace(field) == year {
					hasYear = true
				}
			}
		case n.Data == "meta" && htmlnode.Attribute(n, "property") == "og:title":
			isCatalan = strings.HasSuffix(htmlnode.Attribute(n, "content"), "| Anime en català | Fansubs.cat")
		}
	}
	return hasTitle && hasYear && isCatalan
}

type version struct {
	path   string
	dubbed bool
}

func readVersion(tab *html.Node, title string) (string, version, bool) {
	id := htmlnode.Attribute(tab, "data-version-id")
	slug := htmlnode.Attribute(tab, "data-version-slug")
	if !catalog.ValidID(id) || !versionPath.MatchString(slug) || editions.Slug(htmlnode.Attribute(tab, "data-version-title")) != editions.Slug(title) {
		return "", version{}, false
	}
	for label := range tab.Descendants() {
		if htmlnode.HasClass(label, "fa-microphone-lines") {
			return id, version{path: slug, dubbed: true}, true
		}
	}
	return id, version{path: slug}, true
}

func versionEditions(doc *html.Node, title, episode string) []editions.Edition {
	versions := make(map[string]version)
	var items []editions.Edition
	for n := range doc.Descendants() {
		if htmlnode.HasClass(n, "version-tab") {
			if id, v, ok := readVersion(n, title); ok {
				versions[id] = v
			}
		}
		if htmlnode.HasClass(n, "version-content") {
			id := strings.TrimPrefix(htmlnode.Attribute(n, "id"), "version-content-")
			if v, ok := versions[id]; ok {
				items = append(items, fileEditions(n, v, title, episode)...)
			}
		}
	}
	return items
}

type publishedFile struct{ id, episodeID, number, title string }

func readFile(n *html.Node, episode string) (publishedFile, bool) {
	if !htmlnode.HasClass(n, "file-launcher") || !htmlnode.HasClass(n, "episode") {
		return publishedFile{}, false
	}
	label := htmlnode.Attribute(n, "data-title-short")
	match := chapter.FindStringSubmatch(label)
	if match == nil {
		return publishedFile{}, false
	}
	number := strings.ReplaceAll(match[1], ",", ".")
	if !editions.ValidEpisode(number) || (episode != "" && number != episode) {
		return publishedFile{}, false
	}
	id, epID := htmlnode.Attribute(n, "data-file-id"), htmlnode.Attribute(n, "data-episode-id")
	if !catalog.ValidID(id) || !catalog.ValidID(epID) {
		return publishedFile{}, false
	}
	_, title, _ := strings.Cut(label, ":")
	return publishedFile{id, epID, number, strings.TrimSpace(title)}, true
}

func fileEditions(content *html.Node, v version, title, episode string) []editions.Edition {
	language, audio := "ca", "ja"
	if v.dubbed {
		language, audio = "", "ca"
	} else if v.path != "one-piece/yohoho-scanlation" {
		// Fansubs.cat declares the subtitle language but not the original
		// audio. Only Yohoho's Japanese edition has been verified.
		return nil
	}
	files, groups := versionFiles(content, episode)
	if len(groups) == 0 {
		return nil
	}
	items := make([]editions.Edition, 0, len(files))
	for _, file := range files {
		item := editions.Edition{Provider: "fansubscat", Series: title, SeriesID: editions.Slug(title), Episode: file.number, EpisodeTitle: file.title,
			Language: language, Audio: audio, Group: strings.Join(groups, ", "), PageURL: origin + "/" + v.path + "?f=" + file.id,
			Host: editions.Host{Kind: "iframe", URL: origin + "/embed/" + file.id}}
		items = append(items, item.WithCopyID(file.id))
	}
	return items
}

func versionFiles(content *html.Node, episode string) ([]publishedFile, []string) {
	var groups []string
	var files []publishedFile
	chapters := make(map[string]string)
	seen := make(map[string]bool)
	for n := range content.Descendants() {
		if htmlnode.HasClass(n, "version-fansub-name") {
			if group := htmlnode.TextContent(n); group != "" {
				groups = append(groups, group)
			}
		}
		file, ok := readFile(n, episode)
		if !ok {
			continue
		}
		if assigned, ok := chapters[file.number]; ok && assigned != file.episodeID {
			chapters[file.number] = "" // Two distinct episodes in the same version share a local number.
		} else {
			chapters[file.number] = file.episodeID
		}
		if !seen[file.id] {
			files = append(files, file)
			seen[file.id] = true
		}
	}
	return slices.DeleteFunc(files, func(f publishedFile) bool { return chapters[f.number] == "" }), groups
}

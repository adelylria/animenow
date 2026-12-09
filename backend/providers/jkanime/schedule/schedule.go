// Package schedule reads JKAnime's recent episodes and weekly schedule.
package schedule

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/htmlnode"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/jkanime/site"
	"golang.org/x/net/html"
)

var categories = map[string]string{"animes": "anime", "donghuas": "donghua", "ovas": "ova"}
var dayNames = []string{"lunes", "martes", "miércoles", "jueves", "viernes", "sábado", "domingo"}

func scheduleLink(link *html.Node) (slug, number string) {
	if link == nil {
		return "", ""
	}
	href := htmlnode.Attribute(link, "href")
	path, ok := strings.CutPrefix(href, site.Origin)
	if !ok {
		path, ok = strings.CutPrefix(href, "/")
	}
	slug, number, isEpisode := strings.Cut(strings.TrimSuffix(path, "/"), "/")
	if !ok || !catalog.ValidJKAnimeSlug(slug) || (isEpisode && !editions.ValidEpisode(number)) {
		return "", ""
	}
	return slug, number
}

// Programming reads the recently published episodes in the three JKAnime tabs.
func Programming(ctx context.Context, client *providerhttp.Client) (catalog.Programming, error) {
	doc, err := client.GetHTML(ctx, site.Origin, 5*time.Minute)
	if err != nil {
		return catalog.Programming{}, err
	}
	result := catalog.Programming{Entries: []catalog.ScheduleEntry{}}
	found := false
	for tab := range doc.Descendants() {
		category := categories[htmlnode.Attribute(tab, "id")]
		if category == "" || !htmlnode.HasClass(tab, "tab-pane") {
			continue
		}
		found = true
		result.Entries = append(result.Entries, recentEpisodes(tab, category)...)
	}
	if !found {
		return catalog.Programming{}, providerhttp.ErrUnavailable
	}
	return result, nil
}

func recentEpisodes(tab *html.Node, category string) []catalog.ScheduleEntry {
	var entries []catalog.ScheduleEntry
	seen := map[[2]string]bool{}
	for link := range tab.Descendants() {
		if link.Data != "a" {
			continue
		}
		slug, episode := scheduleLink(link)
		key := [2]string{slug, episode}
		title := site.ElementText(site.FirstElement(link, "h5", "card-title"))
		if category == "ova" {
			// This tab appends the episode to the series title on its cards.
			title = strings.TrimSuffix(title, " - "+episode)
		}
		if episode == "" || title == "" || seen[key] {
			continue
		}
		seen[key] = true
		entries = append(entries, catalog.ScheduleEntry{
			Slug: slug, Title: title, Episode: episode, Category: category,
			DateLabel: site.ElementText(site.FirstElement(link, "span", "badge-secondary")),
			Cover:     site.Poster(site.FirstElement(link, "img", ""), "data-animepic"),
		})
	}
	return entries
}

// WeeklySchedule reads the season's weekday assignments and latest publications.
func WeeklySchedule(ctx context.Context, client *providerhttp.Client) (catalog.WeeklySchedule, error) {
	doc, err := client.GetHTML(ctx, site.Origin+"horario/", 15*time.Minute)
	if err != nil {
		return catalog.WeeklySchedule{}, err
	}
	heading := site.ElementText(site.FirstElement(doc, "h2", "horarioh2"))
	season, _, _ := strings.Cut(strings.TrimPrefix(heading, "Horario Temporada "), "(")
	result := catalog.WeeklySchedule{Season: strings.TrimSpace(season)}
	for box := range doc.Descendants() {
		if !htmlnode.HasClass(box, "semana") {
			continue
		}
		label := site.ElementText(site.FirstElement(box, "h2", ""))
		day := 1 + slices.Index(dayNames, strings.ToLower(label))
		if day != 0 {
			result.Days = append(result.Days, catalog.ScheduleDay{Day: day, Entries: weeklyEntries(box)})
		}
	}
	if len(result.Days) == 0 {
		return catalog.WeeklySchedule{}, providerhttp.ErrUnavailable
	}
	return result, nil
}

func weeklyEntries(box *html.Node) []catalog.ScheduleEntry {
	entries := []catalog.ScheduleEntry{}
	seen := map[string]bool{}
	for card := range box.Descendants() {
		if card.Data != "div" || !htmlnode.HasClass(card, "img") {
			continue
		}
		slug, number := scheduleLink(site.FirstElement(card, "a", "shadowTitle"))
		title := strings.TrimSpace(htmlnode.Attribute(card, "title"))
		if slug == "" || title == "" || number != "" || seen[slug] {
			continue
		}
		seen[slug] = true
		last := site.FirstElement(card, "div", "last")
		entries = append(entries, catalog.ScheduleEntry{
			Slug: slug, Title: title, Episode: lastEpisode(last),
			DateLabel: site.ElementText(site.FirstElement(last, "time", "")),
			Cover:     site.Poster(site.FirstElement(card, "img", ""), "src"),
		})
	}
	return entries
}

func lastEpisode(last *html.Node) string {
	value := site.ElementText(site.FirstElement(last, "span", ""))
	number, ok := strings.CutPrefix(value, "Último capítulo: ")
	if ok && editions.ValidEpisode(number) {
		return number
	}
	return ""
}

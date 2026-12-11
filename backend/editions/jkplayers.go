package editions

import (
	"regexp"
	"slices"
	"strings"

	"github.com/adelylria/animenow/backend/htmlnode"
	"golang.org/x/net/html"
)

var (
	frameAssignment = regexp.MustCompile(`(?m)^\s*video\[([0-9]{1,3})\]\s*=\s*'(<iframe\s+[^'\r\n]*></iframe>)'\s*;`)
	playerQuery     = regexp.MustCompile(`^e=[a-zA-Z0-9._-]+&t=[a-fA-F0-9]{32}$`)
	playerOption    = regexp.MustCompile(`^[a-zA-Z0-9+/]{1,126}={0,2}$`)
	// Tengu names the prepared copy in Base64 instead of signing it.
	tenguQuery = regexp.MustCompile(`^u=[a-zA-Z0-9+/]{1,300}={0,2}&t=[a-fA-F0-9]{32}&op=[a-zA-Z0-9+/]{1,126}={0,2}$`)
)

// jkPlayerKinds maps the label of each first-party player control to its host kind.
var jkPlayerKinds = map[string]string{"desu": "jk-desu", "magi": "jk-magi", "tengu": "jk-tengu"}

// IsJKPlayer reports whether kind is one of JKAnime's first-party embeds.
func IsJKPlayer(kind string) bool {
	for _, known := range jkPlayerKinds {
		if kind == known {
			return true
		}
	}
	return false
}

// JKPlayerURL accepts only the first-party embeds that the episode selector
// publishes. Their opaque parameters are used verbatim and never sent elsewhere.
func JKPlayerURL(kind, address string) bool {
	if len(address) > 1300 {
		return false
	}
	const prefix = "https://jkanime.net/jkplayer/"
	switch kind {
	case "jk-desu":
		query, ok := strings.CutPrefix(address, prefix+"um?")
		values, option, present := strings.Cut(query, "&op=")
		return ok && present && playerQuery.MatchString(values) && playerOption.MatchString(option)
	case "jk-magi":
		query, ok := strings.CutPrefix(address, prefix+"umv?")
		return ok && playerQuery.MatchString(query)
	case "jk-tengu":
		query, ok := strings.CutPrefix(address, prefix+"tengu?")
		return ok && tenguQuery.MatchString(query)
	default:
		return false
	}
}

type jkControl struct{ index, kind, lang string }

type jkPlayers struct {
	controls []jkControl
	frames   map[string]string
}

func (p *jkPlayers) readControl(n *html.Node) {
	kind := jkPlayerKinds[strings.ToLower(htmlnode.TextContent(n))]
	if kind == "" {
		return
	}
	idx := htmlnode.Attribute(n, "data-id")
	classes := strings.Fields(htmlnode.Attribute(n, "class"))
	if idx == "" || htmlnode.Attribute(n, "id") != "btn-show-"+idx || htmlnode.Attribute(n, "href") != "#option"+idx ||
		!slices.Contains(classes, "servers") || !slices.Contains(classes, "btn-show") {
		return
	}
	if language := normalPlayerLanguage(classes); language != "" {
		p.controls = append(p.controls, jkControl{idx, kind, language})
	}
}

func normalPlayerLanguage(classes []string) string {
	var language string
	if !slices.Contains(classes, "mode_normal") {
		return ""
	}
	for _, class := range classes {
		if strings.HasPrefix(class, "mode_") && class != "mode_normal" {
			return ""
		}
		if value, ok := strings.CutPrefix(class, "lg_"); ok {
			if language != "" || value == "" {
				return ""
			}
			language = value
		}
	}
	return language
}

func (p *jkPlayers) readFrames(source string) {
	for _, m := range frameAssignment.FindAllStringSubmatch(source, -1) {
		t := html.NewTokenizer(strings.NewReader(m[2]))
		if t.Next() != html.StartTagToken {
			continue
		}
		token := t.Token()
		if token.Data != "iframe" {
			continue
		}
		address := htmlnode.Attribute(&html.Node{Attr: token.Attr}, "src")
		if p.frames == nil {
			p.frames = make(map[string]string)
		}
		if prior, exists := p.frames[m[1]]; exists && prior != address {
			address = ""
		}
		p.frames[m[1]] = address
	}
}

func (l *jkListing) playerEditions(slug, number string) []Edition {
	tracks := make(map[string]string)
	for _, control := range l.players.controls {
		address, audio := l.players.frames[control.index], l.languages[control.lang]
		if prior, exists := tracks[address]; exists && prior != audio {
			audio = ""
		}
		tracks[address] = audio
	}
	var items []Edition
	seen := make(map[string]bool)
	for _, control := range l.players.controls {
		address := l.players.frames[control.index]
		audio := tracks[address]
		if audio == "" || !JKPlayerURL(control.kind, address) {
			continue
		}
		e := jkEdition(slug, l.title, number, Host{Kind: control.kind, URL: address}, "")
		if audio != "ja" {
			e.Audio, e.Language = audio, ""
		}
		// The embed's signature changes between visits. A numbered server
		// control identifies the copy within the episode and selected language.
		e = e.WithCopyID(control.kind + ":" + audio + ":" + control.index)
		if !seen[e.ID] {
			seen[e.ID] = true
			items = append(items, e)
		}
	}
	return items
}

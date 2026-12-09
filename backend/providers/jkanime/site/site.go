// Package site defines the shared URLs and HTML conventions of JKAnime.
package site

import (
	"regexp"
	"strings"

	"github.com/adelylria/animenow/backend/htmlnode"
	"golang.org/x/net/html"
)

const (
	Origin          = "https://jkanime.net/"
	PosterBase      = "https://cdn.jkdesa.com/assets/images/animes/image/"
	ChapterPageSize = 16
)

var posterName = regexp.MustCompile(`(?i)^[a-z0-9][a-z0-9_-]*\.(?:jpg|jpeg|webp|png)$`)

// FirstElement returns the first descendant matching the tag and optional class.
func FirstElement(parent *html.Node, tag, class string) *html.Node {
	if parent == nil {
		return nil
	}
	for n := range parent.Descendants() {
		if n.Data == tag && (class == "" || htmlnode.HasClass(n, class)) {
			return n
		}
	}
	return nil
}

// ElementText returns the descendant text with its whitespace collapsed.
func ElementText(n *html.Node) string {
	if n == nil {
		return ""
	}
	return strings.Join(strings.Fields(htmlnode.TextContent(n)), " ")
}

// Poster reads a validated JKAnime poster URL from the given attribute.
func Poster(image *html.Node, key string) string {
	if image == nil {
		return ""
	}
	raw := htmlnode.Attribute(image, key)
	// Unlike episode thumbnails, poster filenames can contain the full series title.
	if name, ok := strings.CutPrefix(raw, PosterBase); ok && len(name) <= 255 && posterName.MatchString(name) {
		return raw
	}
	return ""
}

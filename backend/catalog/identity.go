package catalog

import (
	"regexp"
	"strings"
)

var jkAnimeSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,255}$`)

func ValidJKAnimeSlug(slug string) bool {
	return jkAnimeSlug.MatchString(slug)
}

// JKAnimeSlug reads the series identity carried by a programming or schedule card.
func JKAnimeSlug(id string) (string, bool) {
	slug, ok := strings.CutPrefix(id, "jk:")
	if !ok || !ValidJKAnimeSlug(slug) {
		return "", false
	}
	return slug, true
}

func ValidAnimeID(id string) bool {
	_, ok := JKAnimeSlug(id)
	return ok || ValidID(id)
}

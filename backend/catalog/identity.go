package catalog

import (
	"regexp"
	"strconv"
	"strings"
)

var jkAnimeSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,255}$`)

func ValidJKAnimeSlug(slug string) bool {
	return jkAnimeSlug.MatchString(slug)
}

const jkAnimePrefix = "jk:"

// JKAnimeID is the ID of a publisher series, which JKAnimeSlug reads back.
func JKAnimeID(slug string) string {
	return jkAnimePrefix + slug
}

// JKAnimeSlug reads the series identity carried by a programming or schedule card.
func JKAnimeSlug(id string) (string, bool) {
	slug, ok := strings.CutPrefix(id, jkAnimePrefix)
	if !ok || !ValidJKAnimeSlug(slug) {
		return "", false
	}
	return slug, true
}

// ThreeCatProgram reads the broadcaster's numeric program ID.
func ThreeCatProgram(id string) (int, bool) {
	raw, found := strings.CutPrefix(id, "3cat:")
	if !found {
		return 0, false
	}
	program, err := strconv.Atoi(raw)
	if err != nil || program < 1 || strconv.Itoa(program) != raw {
		return 0, false
	}
	return program, true
}

func ValidAnimeID(id string) bool {
	_, jk := JKAnimeSlug(id)
	_, official := ThreeCatProgram(id)
	return jk || official || ValidID(id)
}

package catalog

import (
	"regexp"
	"strconv"
	"strings"
)

// Mappings holds unambiguous external IDs for a single Kitsu entry.
type Mappings map[string]string

func ValidID(id string) bool {
	n, err := strconv.ParseUint(id, 10, 63)
	return err == nil && n > 0 && strconv.FormatUint(n, 10) == id
}

func (m Mappings) FirstID(keys ...string) string {
	for _, k := range keys {
		if id := m[k]; ValidID(id) {
			return id
		}
	}
	return ""
}

// TVDB preserves the season when Kitsu identifies a particular season of a show.
func (m Mappings) TVDB() (id, season string) {
	id, season, scoped := strings.Cut(m["thetvdb"], "/")
	if !ValidID(id) || (scoped && !ValidID(season)) {
		return "", ""
	}
	return id, season
}

var imdbID = regexp.MustCompile(`^tt[0-9]+$`)

func (m Mappings) IMDb() string {
	if id := m["imdb"]; imdbID.MatchString(id) {
		return id
	}
	return ""
}

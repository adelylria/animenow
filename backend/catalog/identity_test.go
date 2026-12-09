package catalog

import (
	"strings"
	"testing"
)

func TestCatalogAndScheduleIdentities(t *testing.T) {
	longestSlug := strings.Repeat("a", 256)
	for _, tc := range []struct {
		id, slug string
		valid    bool
	}{
		{"123", "", true},
		{"jk:123", "123", true},
		{"jk:serie_s2", "serie_s2", true},
		{"jk:" + longestSlug, longestSlug, true},
		{"jk:" + longestSlug + "a", "", false},
		{"jk:", "", false},
		{"123/2", "", false},
		{"jk:anime/2", "", false},
		{"0123", "", false},
	} {
		t.Run(tc.id, func(t *testing.T) {
			slug, native := JKAnimeSlug(tc.id)
			if slug != tc.slug || native != (tc.slug != "") || ValidAnimeID(tc.id) != tc.valid {
				t.Errorf("unexpected anime identity %q: slug=%q native=%t", tc.id, slug, native)
			}
		})
	}
}

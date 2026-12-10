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

func TestThreeCatProgramIdentity(t *testing.T) {
	for _, tt := range []struct {
		id      string
		program int
	}{
		{"3cat:75816", 75816},
		{"3cat:075816", 0},
		{"3cat:+75816", 0},
		{"3cat:-75816", 0},
		{"3cat:0", 0},
		{"3cat:75816/ep", 0},
		{"3cat:99999999999999999999", 0},
		{"3cat:", 0},
	} {
		t.Run(tt.id, func(t *testing.T) {
			got, valid := ThreeCatProgram(tt.id)
			if got != tt.program || valid != (tt.program != 0) || ValidAnimeID(tt.id) != valid {
				t.Fatalf("ThreeCatProgram(%q) = %d, %t", tt.id, got, valid)
			}
		})
	}
}

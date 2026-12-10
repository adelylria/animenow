package catalog

import (
	"errors"
	"strconv"
	"testing"
	"time"
)

func TestParseFilterAcceptsTheDirectoryValues(t *testing.T) {
	f, err := ParseFilter("ova", "science-fiction", "1988")
	if err != nil || f != (Filter{Format: "ova", Genre: "science-fiction", Year: 1988}) || f.IsZero() {
		t.Fatalf("ParseFilter = %+v (%v)", f, err)
	}
	if f, err := ParseFilter("", "", ""); err != nil || !f.IsZero() {
		t.Fatalf("empty filter = %+v (%v)", f, err)
	}
	next := strconv.Itoa(time.Now().Year() + 1)
	if f, err := ParseFilter("", "", next); err != nil || f.Year == 0 {
		t.Fatalf("next year = %+v (%v)", f, err)
	}
}

func TestParseFilterRejectsUnknownValues(t *testing.T) {
	for _, values := range [][3]string{
		{"TV", "", ""}, {"music", "", ""}, {"", "Romance", ""}, {"", "slice--of-life", ""}, {"", "-action", ""},
		{"", "a-very-long-category-slug-that-kitsu-never-uses", ""}, {"", "", "1916"}, {"", "", "02020"},
		{"", "", "2020.5"}, {"", "", strconv.Itoa(time.Now().Year() + 3)},
	} {
		if _, err := ParseFilter(values[0], values[1], values[2]); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("ParseFilter(%q) = %v", values, err)
		}
	}
}

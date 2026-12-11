package catalog

import (
	"errors"
	"net/url"
	"strconv"
	"testing"
	"time"
)

func parse(query string) (Filter, error) {
	values, err := url.ParseQuery(query)
	if err != nil {
		panic(err)
	}
	return ParseFilter(values.Get)
}

func TestParseFilterAcceptsTheDirectoryValues(t *testing.T) {
	f, err := parse("format=ova&genre=science-fiction&demographic=seinen&status=finished&season=spring&year=1988&sort=rated")
	want := Filter{Format: "ova", Genre: "science-fiction", Demographic: "seinen", Status: "finished", Season: "spring", Year: 1988, Sort: SortRated}
	if err != nil || f != want || !f.Narrows() {
		t.Fatalf("ParseFilter = %+v (%v)", f, err)
	}
	if f, err := parse(""); err != nil || f != (Filter{}) || f.Narrows() {
		t.Fatalf("empty filter = %+v (%v)", f, err)
	}
	next := strconv.Itoa(time.Now().Year() + 1)
	if f, err := parse("year=" + next); err != nil || f.Year == 0 || !f.Narrows() {
		t.Fatalf("next year = %+v (%v)", f, err)
	}
	for _, sort := range []string{SortRecent, SortOldest, SortPopular, SortRated} {
		if f, err := parse("sort=" + sort); err != nil || f.Sort != sort || f.Narrows() {
			t.Errorf("an order alone = %+v (%v), want it accepted without narrowing", f, err)
		}
	}
}

func TestParseFilterRejectsUnknownValues(t *testing.T) {
	for _, query := range []string{
		"format=TV", "format=music", "genre=Romance", "genre=slice--of-life", "genre=-action",
		"genre=a-very-long-category-slug-that-kitsu-never-uses", "demographic=action", "demographic=Shounen",
		"status=tba", "status=unreleased", "status=current,finished", "season=autumn", "sort=title", "sort=-startDate",
		"year=1916", "year=02020", "year=2020.5", "year=" + strconv.Itoa(time.Now().Year()+3),
	} {
		if _, err := parse(query); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("ParseFilter(%q) = %v", query, err)
		}
	}
}

func TestLastYearIsTwoYearsAhead(t *testing.T) {
	if got := LastYear(time.Date(2026, time.December, 31, 23, 0, 0, 0, time.UTC)); got != 2028 {
		t.Fatalf("LastYear = %d", got)
	}
}

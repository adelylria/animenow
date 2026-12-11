package catalog

import (
	"regexp"
	"strconv"
	"time"
)

// Filter narrows and orders the directory. Every field is optional.
type Filter struct {
	Format      string // tv, movie, ova, ona or special.
	Genre       string // Category slug, such as "slice-of-life".
	Demographic string // Audience category: shounen, shoujo, seinen, josei or kids.
	Status      string // current, finished or upcoming.
	Season      string // winter, spring, summer or fall. With Year, that year's season.
	Year        int
	// Sort is one of the Sort values. Without it, a search lists the best
	// matches first and the directory its latest premieres.
	Sort string
}

// The directory's orders.
const (
	SortRecent  = "recent" // Newest first. Browsing leaves out the titles that are only announced.
	SortOldest  = "oldest"
	SortPopular = "popular"
	SortRated   = "rated"
)

// FirstYear is the earliest year the directory offers: the earliest surviving
// Japanese animation dates from 1917.
const FirstYear = 1917

var (
	filterFormats = choices("tv", "movie", "ova", "ona", "special")
	demographics  = choices("shounen", "shoujo", "seinen", "josei", "kids")
	statuses      = choices("current", "finished", "upcoming")
	seasons       = choices("winter", "spring", "summer", "fall")
	sorts         = choices(SortRecent, SortOldest, SortPopular, SortRated)
	genreSlug     = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
)

func choices(values ...string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, value := range values {
		set[value] = true
	}
	return set
}

// LastYear is the latest year the directory offers. Studios announce titles
// up to two years ahead.
func LastYear(now time.Time) int {
	return now.Year() + 2
}

// ParseFilter validates the directory's filter, reading each value by its
// name in the directory's address. Empty values apply no filter.
func ParseFilter(value func(name string) string) (Filter, error) {
	f := Filter{
		Format: value("format"), Genre: value("genre"), Demographic: value("demographic"),
		Status: value("status"), Season: value("season"), Sort: value("sort"),
	}
	year, ok := parseYear(value("year"))
	if !ok || !f.valid() {
		return Filter{}, ErrInvalidInput
	}
	f.Year = year
	return f, nil
}

func (f Filter) valid() bool {
	return offered(filterFormats, f.Format) && offered(demographics, f.Demographic) && offered(statuses, f.Status) &&
		offered(seasons, f.Season) && offered(sorts, f.Sort) && (f.Genre == "" || (len(f.Genre) <= 40 && genreSlug.MatchString(f.Genre)))
}

func offered(values map[string]bool, value string) bool {
	return value == "" || values[value]
}

func parseYear(year string) (int, bool) {
	if year == "" {
		return 0, true
	}
	n, err := strconv.Atoi(year)
	return n, err == nil && strconv.Itoa(n) == year && n >= FirstYear && n <= LastYear(time.Now())
}

// Narrows reports whether the filter leaves titles out. An order alone does not.
func (f Filter) Narrows() bool {
	f.Sort = ""
	return f != Filter{}
}

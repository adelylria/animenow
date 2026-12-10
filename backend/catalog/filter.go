package catalog

import (
	"regexp"
	"strconv"
	"time"
)

// Filter narrows the catalog by format, genre and year of release.
type Filter struct {
	Format string // tv, movie, ova, ona or special.
	Genre  string // Category slug, such as "slice-of-life".
	Year   int
}

var (
	filterFormats = map[string]bool{"tv": true, "movie": true, "ova": true, "ona": true, "special": true}
	genreSlug     = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
)

// The earliest surviving Japanese animation dates from 1917.
const firstAnimeYear = 1917

// ParseFilter validates the directory's filter values. Empty values apply no filter.
func ParseFilter(format, genre, year string) (Filter, error) {
	f := Filter{Format: format, Genre: genre}
	if (format != "" && !filterFormats[format]) || (genre != "" && (len(genre) > 40 || !genreSlug.MatchString(genre))) {
		return Filter{}, ErrInvalidInput
	}
	if year != "" {
		n, err := strconv.Atoi(year)
		if err != nil || strconv.Itoa(n) != year || n < firstAnimeYear || n > time.Now().Year()+2 {
			return Filter{}, ErrInvalidInput
		}
		f.Year = n
	}
	return f, nil
}

func (f Filter) IsZero() bool {
	return f == Filter{}
}

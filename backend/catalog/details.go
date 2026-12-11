package catalog

import (
	"cmp"
	"slices"
)

// How a related entry follows from the series that lists it.
const (
	Prequel            = "prequel"
	Sequel             = "sequel"
	SideStory          = "side_story"
	ParentStory        = "parent_story"
	Summary            = "summary"
	FullStory          = "full_story"
	AlternativeVersion = "alternative_version"
	AlternativeSetting = "alternative_setting"
	SpinOff            = "spinoff"
	SharedCharacters   = "character"
	OtherRelation      = "other"
)

// The relations from the closest to the loosest.
var relations = []string{
	Prequel, Sequel, ParentStory, FullStory, SideStory, SpinOff,
	AlternativeVersion, AlternativeSetting, Summary, SharedCharacters, OtherRelation,
}

// Relation keeps a known relation and files any other one as OtherRelation.
func Relation(name string) string {
	if slices.Contains(relations, name) {
		return name
	}
	return OtherRelation
}

// SortRelated puts the closest relations first and, within a relation, the
// earliest premieres. Entries without a date keep their order after the rest.
func SortRelated(entries []RelatedSeries) {
	slices.SortStableFunc(entries, func(a, b RelatedSeries) int {
		return cmp.Or(
			cmp.Compare(slices.Index(relations, a.Relation), slices.Index(relations, b.Relation)),
			cmp.Compare(premiereOrder(a.StartDate), premiereOrder(b.StartDate)),
		)
	})
}

func premiereOrder(date string) string {
	if date == "" {
		return "9999"
	}
	return date
}

// RelatedSeries is another entry of the franchise, under the ID that opens its
// ficha.
type RelatedSeries struct {
	Relation  string `json:"relation"`
	ID        string `json:"id"`
	Title     string `json:"title"`
	Format    string `json:"format,omitempty"`
	StartDate string `json:"startDate,omitempty"`
}

// Related lists the related entries in the order their source gives.
type Related struct {
	Entries []RelatedSeries `json:"entries"`
}

// Genre names a genre by the key the interface translates. Name is the
// source's own name, for the keys the interface does not know.
type Genre struct {
	Key  string `json:"key,omitempty"`
	Name string `json:"name"`
}

// AlternateTitle is another title of the series. Language is "en", "ja",
// "es" or "synonyms", or the source's own label for any other.
type AlternateTitle struct {
	Language string `json:"language"`
	Title    string `json:"title"`
}

// SeriesInfo describes how a series was made and broadcast, as its publisher
// lists it. URL is the publisher's page; it is empty when no publisher lists
// the series.
type SeriesInfo struct {
	Genres      []Genre          `json:"genres,omitempty"`
	Studios     []string         `json:"studios,omitempty"`
	Season      string           `json:"season,omitempty"` // winter, spring, summer or fall
	Year        int              `json:"year,omitempty"`
	Demographic string           `json:"demographic,omitempty"`
	Episodes    int              `json:"episodes,omitempty"`
	Minutes     int              `json:"minutes,omitempty"` // The length of an episode.
	Premiere    string           `json:"premiere,omitempty"`
	Status      string           `json:"status,omitempty"`
	Score       float64          `json:"score,omitempty"`
	Titles      []AlternateTitle `json:"titles,omitempty"`
	URL         string           `json:"url,omitempty"`
}

// Character is someone in a series, as its publisher presents them.
type Character struct {
	Name string `json:"name"`
	// Role is "main" or "supporting", or empty when the source does not say.
	Role  string `json:"role,omitempty"`
	Image string `json:"image,omitempty"`
	// Description is plain text. Its lines are separated by "\n".
	Description string `json:"description,omitempty"`
}

// Cast lists the characters of a series, the main ones first. URL is the
// publisher's list; it is empty when no publisher lists the series.
type Cast struct {
	Characters []Character `json:"characters"`
	URL        string      `json:"url,omitempty"`
}

package catalog

// RankedSeries is a series in a publisher's ranking of what its users watch.
type RankedSeries struct {
	Title string `json:"title"`
	Slug  string `json:"slug"`
	Cover string `json:"cover,omitempty"`
	// Watching counts the users who have saved the series as being watched.
	Watching int `json:"watching,omitempty"`
}

// Ranking lists series from the most watched down.
type Ranking struct {
	Entries []RankedSeries `json:"entries"`
}

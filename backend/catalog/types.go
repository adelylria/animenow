// Package catalog defines the metadata shared by anime and episode providers.
package catalog

const PageSize = 20

type Anime struct {
	ID              string   `json:"id"`
	Title           string   `json:"title"`
	Cover           string   `json:"cover"`
	Description     string   `json:"description"`
	Format          string   `json:"format"`
	StartDate       string   `json:"startDate"`
	Status          string   `json:"status,omitempty"`
	AlternateTitles []string `json:"-"`
	EpisodeCount    int      `json:"episodeCount,omitempty"`
	CatalogSlug     string   `json:"-"`
}

type CatalogPage struct {
	Entries         []Anime `json:"entries"`
	OfficialEntries []Anime `json:"officialEntries,omitempty"`
	Page            int     `json:"page"`
	Total           int     `json:"total"`
	HasNext         bool    `json:"hasNext"`
}

type Source struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Episode struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Number      string `json:"number"`
	SourceOrder string `json:"sourceOrder,omitempty"`
	Season      string `json:"season"`
	Kind        string `json:"kind"`
	AirDate     string `json:"airDate"`
}

type EpisodePage struct {
	Episodes  []Episode `json:"episodes"`
	Page      int       `json:"page"`
	Total     int       `json:"total"`
	HasNext   bool      `json:"hasNext"`
	Message   string    `json:"message,omitempty"`
	MessageCa string    `json:"messageCa,omitempty"`
	URL       string    `json:"url,omitempty"`
}

type Introduction struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

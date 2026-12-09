package catalog

// ScheduleEntry describes a publication or weekly series listing from JKAnime.
// Relative date labels refer to the publisher's day, without a broadcast time.
type ScheduleEntry struct {
	Title     string `json:"title"`
	Slug      string `json:"slug"`
	Cover     string `json:"cover,omitempty"`
	Episode   string `json:"episode,omitempty"`
	DateLabel string `json:"dateLabel,omitempty"`
	Category  string `json:"category,omitempty"`
}

type Programming struct {
	Entries []ScheduleEntry `json:"entries"`
}

type ScheduleDay struct {
	Day     int             `json:"day"` // ISO weekday, Monday = 1.
	Entries []ScheduleEntry `json:"entries"`
}

type WeeklySchedule struct {
	Season string        `json:"season"`
	Days   []ScheduleDay `json:"days"`
}

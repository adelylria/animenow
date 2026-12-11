package catalog

import (
	"slices"
	"testing"
)

func TestSortRelatedPutsTheClosestAndEarliestFirst(t *testing.T) {
	entries := []RelatedSeries{
		{Relation: Summary, ID: "5", StartDate: "2020-01-01"},
		{Relation: Sequel, ID: "3", StartDate: "2021-01-01"},
		{Relation: Summary, ID: "4", StartDate: "2018-01-01"},
		{Relation: Relation("recap"), ID: "8"},
		{Relation: Sequel, ID: "2"},
		{Relation: Sequel, ID: "1", StartDate: "2019-01-01"},
		{Relation: Prequel, ID: "0"},
	}
	SortRelated(entries)
	var order []string
	for _, entry := range entries {
		order = append(order, entry.ID)
	}
	if want := []string{"0", "1", "3", "2", "4", "5", "8"}; !slices.Equal(order, want) {
		t.Errorf("got %v, want %v", order, want)
	}
	if entries[6].Relation != OtherRelation {
		t.Errorf("an unknown relation is %q", entries[6].Relation)
	}
}

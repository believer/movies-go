package main

import (
	"believer/movies/services/owncompany"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDescribe(t *testing.T) {
	assert.Equal(t, "3 pairs checked: unchanged", describe(owncompany.Report{Checked: 3}, "changed"))

	report := owncompany.Report{
		Checked: 5, Added: 1, Updated: 1, Removed: 1,
		Changes: []owncompany.Change{
			{Kind: owncompany.Added, Person: "Steven Spielberg", Company: "DreamWorks Pictures", Now: "owned"},
			{Kind: owncompany.Updated, Person: "Kathleen Kennedy", Company: "Amblin Entertainment", Was: "founded", Now: "founded,owned"},
			{Kind: owncompany.Removed, Person: "person 1", Company: "company 1", Was: "founded"},
		},
	}

	assert.Equal(t,
		"5 pairs checked: would change 1 added, 1 updated, 1 removed"+
			"\n  Added:\n    - Steven Spielberg, DreamWorks Pictures (owned)"+
			"\n  Updated:\n    - Kathleen Kennedy, Amblin Entertainment\n      - founded → founded,owned"+
			"\n  Removed:\n    - person 1, company 1 (founded)",
		describe(report, "would change"),
	)
}

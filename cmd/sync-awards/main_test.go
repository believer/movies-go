package main

import (
	"believer/movies/services/awards"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseOnly(t *testing.T) {
	assert.Empty(t, parseOnly(""))
	assert.Equal(t, []string{"oscars", "baftas"}, parseOnly("oscars, baftas,"))
}

func TestDescribe(t *testing.T) {
	assert.Equal(t,
		"BAFTAs: skipped",
		describe(awards.Report{Ceremony: "BAFTAs", Skipped: true}, "changed"),
	)

	assert.Equal(t,
		"BAFTAs: 5 nominations checked: unchanged",
		describe(awards.Report{Ceremony: "BAFTAs", Checked: 5}, "changed"),
	)

	report := awards.Report{
		Ceremony: "Academy Awards", Checked: 14, Added: 3, Updated: 2,
		Changes: []awards.Change{
			{Added: true, Movie: "Barbie", Award: "2023 Best Picture"},
			{Movie: "The Dark Knight", Award: "2008 Actor in a Supporting Role: Heath Ledger", Updates: []string{"winner: no → yes", "person: linked to the movie's person"}},
			{Added: true, Movie: "Barbie", Award: "2023 Music (Original Song): What Was I Made For?", Winner: true},
			{Added: true, Movie: "Love Actually", Award: "2003 Costume Design"},
			{Movie: "Barbie", Award: "2023 Art Direction", Updates: []string{"winner: yes → no"}},
		},
	}

	assert.Equal(t,
		"Academy Awards: 14 nominations checked: would change 3 added, 2 updated"+
			"\n  Added:"+
			"\n    - Barbie"+
			"\n      - 2023 Best Picture"+
			"\n      - 2023 Music (Original Song): What Was I Made For? (winner)"+
			"\n    - Love Actually"+
			"\n      - 2003 Costume Design"+
			"\n  Updated:"+
			"\n    - The Dark Knight"+
			"\n      - 2008 Actor in a Supporting Role: Heath Ledger (winner: no → yes; person: linked to the movie's person)"+
			"\n    - Barbie"+
			"\n      - 2023 Art Direction (winner: yes → no)",
		describe(report, "would change"),
	)
}

package main

import (
	"believer/movies/services/lists"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDescribe(t *testing.T) {
	assert.Equal(t,
		"imdb-top-250: unchanged (250 movies, all in the database)",
		describe(lists.Report{Slug: "imdb-top-250", Checked: 250}),
	)

	assert.Equal(t,
		"best-of: new list; 3 movies added, 0 removed, 0 reranked",
		describe(lists.Report{Slug: "best-of", Checked: 3, Created: true, NewMovies: []string{"tt0113277"}, Added: 3}),
	)

	assert.Equal(t,
		"best-of: 1 movies added, 1 removed, 2 reranked\n  not on TMDB, left out (1): tt9999999",
		describe(lists.Report{Slug: "best-of", Checked: 4, Added: 1, Removed: 1, Reranked: 2, Unresolved: []string{"tt9999999"}}),
	)
}

func TestDescribeMovies(t *testing.T) {
	assert.Equal(t,
		"best-of: name, description or source changed; 2 movies added, 1 removed, 1 reranked"+
			"\n  List changed:\n    - name: Old → Best of"+
			"\n  Added:\n    - Heat (#1)\n    - tt0078748"+
			"\n  Removed:\n    - Vertigo (#3)"+
			"\n  Reranked:\n    - Alien: #2 → unranked",
		describe(lists.Report{
			Slug: "best-of", Checked: 3, Updated: true, Added: 2, Removed: 1, Reranked: 1,
			Edits:          []string{"name: Old → Best of"},
			AddedMovies:    []lists.Placed{{Name: "Heat", Now: 1}, {Name: "tt0078748"}},
			RemovedMovies:  []lists.Placed{{Name: "Vertigo", Was: 3}},
			RerankedMovies: []lists.Placed{{Name: "Alien", Was: 2}},
		}),
	)
}

func TestSummary(t *testing.T) {
	reports := []lists.Report{
		{Slug: "a", Checked: 1},
		{Slug: "b", Checked: 1, Added: 1},
		{Slug: "c", Checked: 1, Unresolved: []string{"tt9999999"}},
	}

	assert.Equal(t, "3 lists checked: 2 unchanged, 1 changed, 1 with IDs not on TMDB", summary(reports, false))
	assert.Equal(t, "3 lists checked: 2 unchanged, 1 would change, 1 with IDs not on TMDB", summary(reports, true))
	assert.Equal(t, "1 list checked: 1 unchanged", summary(reports[:1], false))
}

package db

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWatchlistOrder(t *testing.T) {
	ts := setupStats(t)
	ts.exec(t, `TRUNCATE watchlist RESTART IDENTITY CASCADE`)

	// Three movies of each section, tied on their release date and the
	// date they were added
	sections := map[string][]int{
		"released":   ts.tiedMovies(t, "Released", 3),
		"unreleased": ts.tiedMovies(t, "Unreleased", 3),
		"tbd":        ts.tiedMovies(t, "TBD", 3),
	}
	ts.exec(t, `UPDATE movie SET release_date = '2020-01-01' WHERE title = 'Released'`)
	ts.exec(t, `UPDATE movie SET release_date = CURRENT_DATE + 365 WHERE title = 'Unreleased'`)

	// Added with IDs in reverse order of the movies', so the order of the
	// rows doesn't pass for the tiebreak, nor does the movie's ID
	id := 9

	for _, movies := range sections {
		for _, movie := range movies {
			ts.exec(t, `INSERT INTO watchlist (id, user_id, movie_id, created_at) VALUES ($1, 1, $2, '2024-01-01')`, id, movie)
			id--
		}
	}

	repo := NewWatchlistRepository(ts.db)

	// reversed returns the movies in the order of their entries' IDs
	reversed := func(movies []int) []int {
		return []int{movies[2], movies[1], movies[0]}
	}

	for _, sortOrder := range []string{"Date added", "Release date"} {
		t.Run("released by "+sortOrder+" break ties by ID", func(t *testing.T) {
			movies, err := repo.GetReleasedMovies("1", sortOrder)

			require.NoError(t, err)
			assert.Equal(t, reversed(sections["released"]), movieIDs(movies))
		})

		t.Run("unreleased by "+sortOrder+" break ties by ID", func(t *testing.T) {
			movies, err := repo.GetUnreleasedMovies("1", sortOrder)

			require.NoError(t, err)
			assert.Equal(t, reversed(sections["unreleased"]), movieIDs(movies))
		})
	}

	t.Run("TBD by date added, ties by ID", func(t *testing.T) {
		tbd := sections["tbd"]
		ts.exec(t, `UPDATE watchlist SET created_at = '2023-01-01' WHERE movie_id = $1`, tbd[0])

		movies, err := repo.GetTBDMovies("1")

		require.NoError(t, err)
		assert.Equal(t, []int{tbd[0], tbd[2], tbd[1]}, movieIDs(movies))
	})
}

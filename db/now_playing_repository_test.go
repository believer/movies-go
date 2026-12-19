package db

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetNowPlaying(t *testing.T) {
	t.Run("lists the furthest along first, ties by ID", func(t *testing.T) {
		ts := setupStats(t)
		ts.exec(t, `TRUNCATE now_playing`)

		tied := ts.tiedMovies(t, "Tied", 3)
		ahead := ts.movie(t, "Ahead")
		ts.exec(t, `UPDATE movie SET runtime = 100`)

		// Halfway through each, started in reverse ID order, so the order of
		// the rows doesn't pass for the tiebreak
		for _, id := range []int{tied[2], tied[1], tied[0]} {
			ts.exec(t, `INSERT INTO now_playing (user_id, movie_id, position) VALUES (1, $1, 50)`, id)
		}

		ts.exec(t, `INSERT INTO now_playing (user_id, movie_id, position) VALUES (1, $1, 90)`, ahead)

		// With statistics the planner reads now_playing first, as it does on
		// production data. Unanalyzed, it reads movie first, in ID order.
		ts.exec(t, `ANALYZE movie, now_playing`)

		movies, err := NewNowPlayingRepository(ts.db).GetNowPlaying("1")

		require.NoError(t, err)
		assert.Equal(t, []int{ahead, tied[0], tied[1], tied[2]}, movieIDs(movies))
	})
}

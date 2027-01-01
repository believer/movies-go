package db

import (
	"believer/movies/db/dbtest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWatchlistAndNowPlayingRequireMovieAndUser(t *testing.T) {
	ts := setupStats(t)
	heat := ts.movie(t, "Heat")

	tests := []struct {
		name  string
		query string
	}{
		{"Watchlist", `INSERT INTO watchlist (movie_id, user_id) VALUES ($1, $2)`},
		{"Now playing", `INSERT INTO now_playing (movie_id, user_id, position) VALUES ($1, $2, 0)`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dbtest.Truncate(t, ts.db, "watchlist", "now_playing")

			_, err := ts.db.Exec(tc.query, 999, 1)
			assert.True(t, isPQError(err, foreignKeyViolation), "unknown movie: %v", err)

			_, err = ts.db.Exec(tc.query, heat, 999)
			assert.True(t, isPQError(err, foreignKeyViolation), "unknown user: %v", err)

			_, err = ts.db.Exec(tc.query, heat, 1)
			assert.NoError(t, err, "the movie and user exist")
		})
	}
}

func TestMovieImdbIDPartialUniqueness(t *testing.T) {
	ts := setupStats(t)

	_, err := ts.db.Exec(`INSERT INTO movie (title, imdb_id) VALUES ('First Without IMDb', '')`)
	assert.NoError(t, err)

	_, err = ts.db.Exec(`INSERT INTO movie (title, imdb_id) VALUES ('Second Without IMDb', '')`)
	assert.NoError(t, err, "multiple movies without an IMDb ID are allowed")

	_, err = ts.db.Exec(`INSERT INTO movie (title, imdb_id) VALUES ('Heat', 'tt0113277')`)
	assert.NoError(t, err)

	_, err = ts.db.Exec(`INSERT INTO movie (title, imdb_id) VALUES ('Heat Duplicate', 'tt0113277')`)
	assert.True(t, isPQError(err, uniqueViolation), "duplicate non-empty IMDb ID: %v", err)
}

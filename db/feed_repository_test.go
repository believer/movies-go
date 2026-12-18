package db

import (
	"believer/movies/db/dbtest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetFeedMovies(t *testing.T) {
	t.Run("returns the Watch's time in UTC", func(t *testing.T) {
		ts := setupStats(t)
		ts.watch(t, 1, ts.movie(t, "Heat"), "2026-01-02 23:30")

		movies, err := NewFeedRepository(ts.db).GetFeedMovies("1", 0)

		require.NoError(t, err)
		require.Len(t, movies, 1)
		assert.True(t, movies[0].WatchedAt.Valid)
		assertUTC(t, "2026-01-02 23:30", movies[0].WatchedAt.Time)
	})

	t.Run("lists a Watch of a movie in two series once", func(t *testing.T) {
		ts := setupStats(t)
		homecoming := ts.movie(t, "Spider-Man: Homecoming")
		heat := ts.movie(t, "Heat")
		inTwoSeries(t, ts, homecoming)
		ts.watch(t, 1, heat, "2026-01-01 20:00")
		ts.watch(t, 1, homecoming, "2026-01-02 20:00")

		movies, err := NewFeedRepository(ts.db).GetFeedMovies("1", 0)

		require.NoError(t, err)
		assert.Equal(t, []int{homecoming, heat}, movieIDs(movies))
		assert.Len(t, movies[0].AllSeries, 2)
	})
}

// inTwoSeries puts the movie in two series, as the MCU's Spider-Man movies
// are in their phase and in Spider-Man: MCU Series
func inTwoSeries(t *testing.T, ts testStats, movieID int) {
	t.Helper()

	dbtest.Truncate(t, ts.db, "series")

	for _, name := range []string{"MCU: Phase Three", "Spider-Man: MCU Series"} {
		var id int
		require.NoError(t, ts.db.Get(&id, `INSERT INTO series (name) VALUES ($1) RETURNING id`, name))
		ts.exec(t, `INSERT INTO movie_series (series_id, movie_id, number_in_series) VALUES ($1, $2, 1)`, id, movieID)
	}
}

func TestSearchMovies(t *testing.T) {
	ts := setupStats(t)
	homecoming := ts.movie(t, "Spider-Man: Homecoming")
	ts.movie(t, "Heat")
	inTwoSeries(t, ts, homecoming)

	t.Run("lists a movie in two series once", func(t *testing.T) {
		movies, err := NewFeedRepository(ts.db).SearchMovies("homecoming")

		require.NoError(t, err)
		assert.Equal(t, []int{homecoming}, movieIDs(movies))
	})

	t.Run("finds a movie by its series' name", func(t *testing.T) {
		movies, err := NewFeedRepository(ts.db).SearchMovies("mcu")

		require.NoError(t, err)
		assert.Equal(t, []int{homecoming}, movieIDs(movies))
	})
}

package db

import (
	"believer/movies/db/dbtest"
	"believer/movies/types"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupMostWatchedSeries returns a series fixture with users 1 and 2 and no
// series.
func setupMostWatchedSeries(t *testing.T) testSeries {
	t.Helper()

	ts := setupStats(t)
	dbtest.Truncate(t, ts.db, "series")

	return testSeries{ts, nil}
}

// seriesWatchedTimes adds a series of movies, watching each as many times
// as its number in watches says: 0 leaves the movie unwatched.
func (ts testSeries) seriesWatchedTimes(t *testing.T, name string, watches ...int) int {
	t.Helper()

	id := ts.series(t, name)

	for i, n := range watches {
		movie := ts.movie(t, fmt.Sprintf("%s %d", name, i+1))
		ts.inSeries(t, id, movie, float64(i+1))

		for range n {
			ts.watch(t, 1, movie, "2024-01-01")
		}
	}

	return id
}

func TestGetMostWatchedSeries(t *testing.T) {
	t.Run("ranks by Watches per movie, padded with 3 unwatched movies", func(t *testing.T) {
		ts := setupMostWatchedSeries(t)

		// Scores 12/10, 4/4, 4/5 and 10/13. A plain average ranks one,
		// pair, long, short (4, 2, 1.71, 1), and total Watches long, short,
		// one, pair (12, 10, 4, 4).
		long := ts.seriesWatchedTimes(t, "Long", 2, 2, 2, 2, 2, 2, 0)
		short := ts.seriesWatchedTimes(t, "Short", 1, 1, 1, 1, 1, 1, 1, 1, 1, 1)
		one := ts.seriesWatchedTimes(t, "One", 4)
		pair := ts.seriesWatchedTimes(t, "Pair", 2, 2)
		ts.seriesWatchedTimes(t, "Unwatched", 0, 0)

		series, err := NewStatsRepository(ts.db).GetMostWatchedSeries("1")

		require.NoError(t, err)
		assert.Equal(t, []types.SeriesStat{
			{ID: long, Name: "Long", Watches: 12, Movies: 7},
			{ID: one, Name: "One", Watches: 4, Movies: 1},
			{ID: pair, Name: "Pair", Watches: 4, Movies: 2},
			{ID: short, Name: "Short", Watches: 10, Movies: 10},
		}, series)
	})

	t.Run("ranks top-level series with the movies of their child series", func(t *testing.T) {
		ts := setupMostWatchedSeries(t)

		franchise := ts.seriesWatchedTimes(t, "Franchise", 1)
		trilogy := ts.seriesWatchedTimes(t, "Trilogy", 3, 3)
		spinoffs := ts.series(t, "Spin-offs")
		standalone := ts.series(t, "Standalone")
		ts.parent(t, trilogy, franchise)
		ts.parent(t, spinoffs, franchise)
		ts.parent(t, standalone, spinoffs)

		// In two of the franchise's series, so it counts once
		both := ts.movie(t, "Both")
		ts.inSeries(t, trilogy, both, 3)
		ts.inSeries(t, standalone, both, 1)
		ts.watch(t, 1, both, "2024-01-01")

		// Only user 2 watched it
		theirs := ts.movie(t, "Theirs")
		ts.inSeries(t, standalone, theirs, 2)
		ts.watch(t, 2, theirs, "2024-01-01")

		series, err := NewStatsRepository(ts.db).GetMostWatchedSeries("1")

		require.NoError(t, err)
		assert.Equal(t, []types.SeriesStat{
			{ID: franchise, Name: "Franchise", Watches: 8, Movies: 5},
		}, series)
	})

	t.Run("breaks a tied score by more Watches, then by ID", func(t *testing.T) {
		ts := setupMostWatchedSeries(t)

		// Tied on score and Watches, more than twice the limit, inserted
		// in reverse ID order
		for id := 120; id >= 100; id-- {
			ts.exec(t, `INSERT INTO series (id, name) VALUES ($1, $2)`, id, fmt.Sprintf("Tied %d", id))
			movie := ts.movie(t, fmt.Sprintf("Tied %d", id))
			ts.inSeries(t, id, movie, 1)
			ts.watch(t, 1, movie, "2024-01-01")
		}

		// 2/8 ties 1/4, ahead on Watches with a higher ID
		ts.exec(t, `SELECT setval(pg_get_serial_sequence('series', 'id'), 200)`)
		ahead := ts.seriesWatchedTimes(t, "Ahead", 1, 1, 0, 0, 0)

		series, err := NewStatsRepository(ts.db).GetMostWatchedSeries("1")

		require.NoError(t, err)

		ids := []int{}

		for _, s := range series {
			ids = append(ids, s.ID)
		}

		assert.Equal(t, []int{ahead, 100, 101, 102, 103, 104, 105, 106, 107, 108}, ids)
	})
}

package db

import (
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
}

package db

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFirstWatchYear(t *testing.T) {
	t.Run("is the year of the user's earliest exact Watch", func(t *testing.T) {
		ts := setupStats(t)
		id := ts.movie(t, "Movie")

		ts.watch(t, 1, id, "2024-01-02 20:00")
		ts.watch(t, 1, id, "2009-05-06 20:00")
		ts.watch(t, 1, id, "2015-01-02 20:00")
		// Earlier, but a stand-in date or another user's
		ts.approximateWatch(t, 1, id, "2001-07-12 12:00")
		ts.watch(t, 2, id, "2003-03-03 20:00")

		year, err := NewWatchYears(ts.db).FirstWatchYear("1")
		require.NoError(t, err)

		assert.Equal(t, 2009, year)
	})

	t.Run("is 0 without an exact Watch", func(t *testing.T) {
		ts := setupStats(t)
		ts.approximateWatch(t, 1, ts.movie(t, "Movie"), "2001-07-12 12:00")

		year, err := NewWatchYears(ts.db).FirstWatchYear("1")
		require.NoError(t, err)

		assert.Equal(t, 0, year)
	})
}

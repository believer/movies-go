package views

import (
	"believer/movies/components/componenttest"
	"believer/movies/null"
	"believer/movies/types"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestReleaseDate(t *testing.T) {
	t.Run("links the date to its year", func(t *testing.T) {
		m := types.Movie{ReleaseDate: null.Time{NullTime: sql.NullTime{Time: time.Date(2010, 7, 15, 0, 0, 0, 0, time.UTC), Valid: true}}}

		a := componenttest.Render(t, releaseDate(m)).Find("a")

		assert.Equal(t, "/year/2010", a.AttrOr("href", ""))
		assert.Equal(t, "2010-07-15", a.Text())
	})

	t.Run("shows nothing without a release date", func(t *testing.T) {
		assert.Zero(t, componenttest.Render(t, releaseDate(types.Movie{})).Find("a").Length())
	})
}

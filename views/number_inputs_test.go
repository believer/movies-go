package views

import (
	"believer/movies/components/componenttest"
	"believer/movies/types"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNowPlayingManageInputs(t *testing.T) {
	t.Run("add form sets min=0 and leaves value unset", func(t *testing.T) {
		doc := componenttest.Render(t, NowPlayingManage(NowPlayingManageProps{}))

		input := doc.Find(`input[name="position"]`)
		require.Equal(t, 1, input.Length())
		assert.Equal(t, "0", input.AttrOr("min", ""))
		assert.False(t, input.Is("[max]"))
		assert.False(t, input.Is("[value]"))
	})

	t.Run("edit form emits value=0 when position is under a minute", func(t *testing.T) {
		doc := componenttest.Render(t, NowPlayingManageItem(types.Movie{
			ID:       7,
			Title:    "Inception",
			Runtime:  148,
			Position: 0.5,
		}))

		input := doc.Find(`input#edit-position-7`)
		require.Equal(t, 1, input.Length())
		assert.Equal(t, "0", input.AttrOr("min", ""))
		assert.Equal(t, "148", input.AttrOr("max", ""))
		assert.Equal(t, "0", input.AttrOr("value", ""))
	})

	t.Run("edit form omits max when runtime is unknown", func(t *testing.T) {
		doc := componenttest.Render(t, NowPlayingManageItem(types.Movie{
			ID:       8,
			Title:    "Short",
			Runtime:  0,
			Position: 0,
		}))

		input := doc.Find(`input#edit-position-8`)
		require.Equal(t, 1, input.Length())
		assert.Equal(t, "0", input.AttrOr("min", ""))
		assert.False(t, input.Is("[max]"))
		assert.Equal(t, "0", input.AttrOr("value", ""))
	})
}

func TestNewMovieNumberInputs(t *testing.T) {
	doc := componenttest.Render(t, NewMovie(NewMovieProps{IsAdmin: true}))

	rating := doc.Find(`input[name="rating"]`)
	require.Equal(t, 1, rating.Length())
	assert.Equal(t, "1", rating.AttrOr("min", ""))
	assert.Equal(t, "10", rating.AttrOr("max", ""))
	assert.False(t, rating.Is("[value]"))

	series := doc.Find(`input[name="number_in_series"]`)
	require.Equal(t, 1, series.Length())
	assert.Equal(t, "0", series.AttrOr("min", ""))
	assert.Equal(t, "1000", series.AttrOr("max", ""))
	assert.False(t, series.Is("[value]"))
}

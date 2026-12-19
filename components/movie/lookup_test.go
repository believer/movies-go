package movie

import (
	"believer/movies/components/componenttest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLookup(t *testing.T) {
	t.Run("searches by title, or takes an ID that logs a Watch", func(t *testing.T) {
		doc := componenttest.Render(t, Lookup(LookupProps{LogWatch: true}))

		search := doc.Find(`input[name="search"]`)
		require.Equal(t, 1, search.Length())
		assert.Equal(t, "search", search.AttrOr("type", ""))
		assert.Equal(t, "/movie/search", search.AttrOr("hx-get", ""))
		assert.Equal(t, 1, doc.Find(`input[name="search"] + .search-results`).Length())

		id := doc.Find(`input[name="imdb_id"]`)
		require.Equal(t, 1, id.Length())
		assert.True(t, id.Is("[required]"))
		assert.False(t, id.Is("[readonly]"))
		assert.Equal(t, "/movie/imdb", id.AttrOr("hx-get", ""))
		assert.Equal(t, "imdb_id-help", id.AttrOr("aria-describedby", ""))
		assert.Equal(t, 1, doc.Find(`#imdb_id-help + .search-results`).Length())
	})

	t.Run("leaves the existing movie out when the form doesn't log a Watch", func(t *testing.T) {
		doc := componenttest.Render(t, Lookup(LookupProps{}))

		id := doc.Find(`input[name="imdb_id"]`)
		require.Equal(t, 1, id.Length())
		assert.False(t, id.Is("[hx-get]"))
		assert.Zero(t, doc.Find(`#imdb_id-help + .search-results`).Length())
	})

	t.Run("a movie already picked keeps its ID", func(t *testing.T) {
		doc := componenttest.Render(t, Lookup(LookupProps{ImdbID: "tt1375666"}))

		assert.Zero(t, doc.Find(`input[name="search"]`).Length())

		id := doc.Find(`input[name="imdb_id"]`)
		require.Equal(t, 1, id.Length())
		assert.Equal(t, "tt1375666", id.AttrOr("value", ""))
		assert.True(t, id.Is("[readonly]"))
		assert.False(t, id.Is("[hx-get]"))
	})
}

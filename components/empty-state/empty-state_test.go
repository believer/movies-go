package emptystate

import (
	"believer/movies/components/componenttest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEmptyState(t *testing.T) {
	t.Run("a list with one item saying it's empty", func(t *testing.T) {
		doc := componenttest.Render(t, EmptyState(), componenttest.Text("No movies seen"))

		ol := doc.Find("ol")
		require.Equal(t, 1, ol.Length())
		assert.False(t, ol.Is("[id]"))
		assert.Equal(t, "No movies seen", ol.Find("li.empty-state").Text())
	})

	t.Run("takes an ID, for htmx to swap it", func(t *testing.T) {
		doc := componenttest.Render(t, EmptyState(Props{ID: "watchlist"}), componenttest.Text("Nothing here"))

		assert.Equal(t, "watchlist", doc.Find("ol").AttrOr("id", ""))
	})
}

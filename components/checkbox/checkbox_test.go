package checkbox

import (
	"believer/movies/components/componenttest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckbox(t *testing.T) {
	t.Run("an unchecked box with only a name is labelled by it", func(t *testing.T) {
		doc := componenttest.Render(t, Checkbox(Props{Name: "review_private", Label: "Review is private"}))

		box := doc.Find(`input[type="checkbox"]`)
		require.Equal(t, 1, box.Length())
		assert.Equal(t, "review_private", box.AttrOr("name", ""))
		assert.Equal(t, "review_private", box.AttrOr("id", ""))
		assert.False(t, box.Is("[checked]"))
		assert.False(t, box.Is("[value]"))
		assert.False(t, box.Is("[_]"))
		assert.Equal(t, "Review is private", doc.Find(`label[for="review_private"]`).Text())
	})

	// Boxes that share a name, such as one per list, tell themselves apart by
	// their IDs
	t.Run("a checked box with an ID is labelled by it", func(t *testing.T) {
		doc := componenttest.Render(t, Checkbox(Props{
			ID:          "list-3",
			Name:        "lists",
			Label:       "Favourites",
			Value:       "3",
			Checked:     true,
			Hyperscript: "on change send update",
		}))

		box := doc.Find(`input[type="checkbox"]`)
		assert.Equal(t, "lists", box.AttrOr("name", ""))
		assert.Equal(t, "list-3", box.AttrOr("id", ""))
		assert.True(t, box.Is("[checked]"))
		assert.Equal(t, "3", box.AttrOr("value", ""))
		assert.Equal(t, "on change send update", box.AttrOr("_", ""))
		assert.Equal(t, "Favourites", doc.Find(`label[for="list-3"]`).Text())
		assert.Zero(t, doc.Find(`label[for="lists"]`).Length())
	})
}

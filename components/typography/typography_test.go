package typography

import (
	"believer/movies/components/componenttest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestH1(t *testing.T) {
	t.Run("a title, with a Back button", func(t *testing.T) {
		doc := componenttest.Render(t, H1(), componenttest.Text("Inception"))

		assert.Equal(t, "Inception", doc.Find("h1").Text())
		assert.Zero(t, doc.Find(".subtitle").Length())

		back := doc.Find(`button[aria-label="Back"]`)
		require.Equal(t, 1, back.Length())
		assert.Equal(t, "on click go back", back.AttrOr("_", ""))
	})

	t.Run("a subtitle", func(t *testing.T) {
		doc := componenttest.Render(t, H1(H1Props{Subtitle: "2010"}), componenttest.Text("Inception"))

		assert.Equal(t, "Inception", doc.Find("h1").Text())
		assert.Equal(t, "2010", doc.Find(".subtitle").Text())
	})
}

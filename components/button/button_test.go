package button

import (
	"believer/movies/components/componenttest"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/a-h/templ"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func render(t *testing.T, props ...Props) *goquery.Selection {
	t.Helper()

	btn := componenttest.Render(t, Button(props...), componenttest.Text("Save changes")).Find("button")
	require.Equal(t, 1, btn.Length())

	return btn
}

func TestButton(t *testing.T) {
	t.Run("defaults to a primary button that doesn't submit", func(t *testing.T) {
		btn := render(t)

		assert.True(t, btn.HasClass("button"))
		assert.False(t, btn.HasClass("secondary"))
		assert.Equal(t, "button", btn.AttrOr("type", ""))
		assert.Equal(t, "Save changes", btn.Find(".content").Text())
		// Hidden until a request runs
		assert.Equal(t, "Sending…", btn.Find(".loading").Text())
		assert.False(t, btn.HasClass("destructive"))
	})

	t.Run("secondary", func(t *testing.T) {
		btn := render(t, Props{Rank: Secondary})

		assert.True(t, btn.HasClass("button"))
		assert.True(t, btn.HasClass("secondary"))
	})

	t.Run("quiet", func(t *testing.T) {
		btn := render(t, Props{Rank: Quiet})

		assert.True(t, btn.HasClass("button"))
		assert.True(t, btn.HasClass("quiet"))
		assert.False(t, btn.HasClass("secondary"))
	})

	t.Run("destructive", func(t *testing.T) {
		btn := render(t, Props{Rank: Secondary, Destructive: true})

		assert.True(t, btn.HasClass("secondary"))
		assert.True(t, btn.HasClass("destructive"))
	})

	t.Run("submit", func(t *testing.T) {
		assert.Equal(t, "submit", render(t, Props{Type: TypeSubmit}).AttrOr("type", ""))
	})

	t.Run("adds its attributes", func(t *testing.T) {
		btn := render(t, Props{Attrs: templ.Attributes{"hx-delete": "/movie/1/rating"}})

		assert.Equal(t, "/movie/1/rating", btn.AttrOr("hx-delete", ""))
	})
}

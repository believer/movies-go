package link

import (
	"believer/movies/components/componenttest"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/a-h/templ"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func render(t *testing.T, p Props) *goquery.Selection {
	t.Helper()

	a := componenttest.Render(t, Link(p), componenttest.Text("Posts")).Find("a")
	require.Equal(t, 1, a.Length())

	return a
}

func TestLink(t *testing.T) {
	t.Run("a link within the site opens in the same tab", func(t *testing.T) {
		a := render(t, Props{Href: "/posts"})

		assert.Equal(t, "/posts", a.AttrOr("href", ""))
		assert.Equal(t, "Posts", a.Text())
		assert.True(t, a.HasClass("link"))
		assert.False(t, a.Is("[target]"))
		assert.False(t, a.Is("[rel]"))
	})

	t.Run("a link to another site opens in a new tab", func(t *testing.T) {
		a := render(t, Props{Href: "https://www.imdb.com/title/tt0111161/"})

		assert.Equal(t, "_blank", a.AttrOr("target", ""))
		assert.Equal(t, "noopener noreferrer", a.AttrOr("rel", ""))
	})

	t.Run("adds its class, style and attributes", func(t *testing.T) {
		a := render(t, Props{
			Href:  "/settings",
			Class: "link--button",
			Style: map[string]templ.SafeCSSProperty{"color": "red"},
			Attrs: templ.Attributes{"aria-label": "Settings"},
		})

		assert.True(t, a.HasClass("link"))
		assert.True(t, a.HasClass("link--button"))
		assert.Equal(t, "color:red;", a.AttrOr("style", ""))
		assert.Equal(t, "Settings", a.AttrOr("aria-label", ""))
	})
}

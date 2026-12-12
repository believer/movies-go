package separator

import (
	"believer/movies/components/componenttest"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func render(t *testing.T, props ...Props) *goquery.Selection {
	t.Helper()

	hr := componenttest.Render(t, Separator(props...)).Find("hr.separator")
	require.Equal(t, 1, hr.Length())

	return hr
}

func TestSeparator(t *testing.T) {
	t.Run("defaults to a dashed line", func(t *testing.T) {
		hr := render(t)

		assert.Equal(t, "--decoration:dashed;", hr.AttrOr("style", ""))
		assert.False(t, hr.HasClass("separator--highlight"))
	})

	t.Run("takes another decoration, and a highlight", func(t *testing.T) {
		hr := render(t, Props{Decoration: DecorationSolid, Highlight: true})

		assert.Equal(t, "--decoration:solid;", hr.AttrOr("style", ""))
		assert.True(t, hr.HasClass("separator--highlight"))
	})
}

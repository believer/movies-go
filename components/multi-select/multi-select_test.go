package multiselect

import (
	"believer/movies/components/componenttest"
	"believer/movies/components/list"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMultiSelect(t *testing.T) {
	doc := componenttest.Render(t, MultiSelect(MultiSelectProps{
		Label: "Genres",
		Name:  "genres",
		Options: []list.DataListItem{
			{Label: "Action", Value: "1"},
			{Label: "Drama", Value: "2"},
			{Label: "Sci-Fi", Value: "3"},
		},
		Selected: []string{"1", "3"},
	}))

	sel := doc.Find("select")
	require.Equal(t, 1, sel.Length())
	assert.True(t, sel.Is("[multiple]"))
	assert.Equal(t, "genres", sel.AttrOr("name", ""))
	// Tall enough to show every option
	assert.Equal(t, "3", sel.AttrOr("size", ""))
	assert.Equal(t, "Genres", doc.Find(`label[for="genres"]`).Text())

	// An option's text names it, for screen readers too
	selected := sel.Find("option[selected]").Map(func(_ int, s *goquery.Selection) string {
		return s.Text()
	})

	assert.Equal(t, []string{"Action", "Sci-Fi"}, selected)
}

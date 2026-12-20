package dropdown

import (
	"believer/movies/components/componenttest"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/a-h/templ"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDropdown(t *testing.T) {
	doc := componenttest.Render(t, Dropdown(Props{
		Name:    "year",
		Route:   "/stats/ratings",
		Options: []string{"All", "2024", "2023"},
		Value:   "2024",
		Attrs:   templ.Attributes{"hx-include": "this"},
	}))

	sel := doc.Find("select")
	require.Equal(t, 1, sel.Length())
	assert.Equal(t, "year", sel.AttrOr("name", ""))
	assert.Equal(t, "year", sel.AttrOr("id", ""))
	assert.Equal(t, "/stats/ratings", sel.AttrOr("hx-get", ""))
	assert.Equal(t, "this", sel.AttrOr("hx-include", ""))

	t.Run("lists the options in order, with All reading All time", func(t *testing.T) {
		var values, labels []string

		sel.Find("option").Each(func(_ int, o *goquery.Selection) {
			values = append(values, o.AttrOr("value", ""))
			labels = append(labels, o.Text())
		})

		assert.Equal(t, []string{"All", "2024", "2023"}, values)
		assert.Equal(t, []string{"All time", "2024", "2023"}, labels)
	})

	t.Run("selects only the option of its value", func(t *testing.T) {
		selected := sel.Find("option[selected]")

		require.Equal(t, 1, selected.Length())
		assert.Equal(t, "2024", selected.AttrOr("value", ""))
	})
}

func TestDropdownChevron(t *testing.T) {
	doc := componenttest.Render(t, Dropdown(Props{Name: "year", Route: "/stats/ratings", Options: []string{"All"}}))

	// Wrapped, for its chevron, which a select can't hold
	assert.Equal(t, 1, doc.Find(".select.select--compact > select.dropdown").Length())
}

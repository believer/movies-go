package multiselect

import (
	"believer/movies/components/componenttest"
	"believer/movies/components/list"
	"strings"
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

	// A group of checkboxes rather than a <select multiple>, which iOS
	// Safari shows as a button that doesn't say what's selected (#389)
	require.Equal(t, 0, doc.Find("select").Length())

	group := doc.Find("fieldset")
	require.Equal(t, 1, group.Length())
	assert.Equal(t, "Genres", group.Find("legend").Text())

	boxes := group.Find(`input[type="checkbox"][name="genres"]`)
	assert.Equal(t, []string{"1", "2", "3"}, boxes.Map(func(_ int, s *goquery.Selection) string {
		return s.AttrOr("value", "")
	}))

	// A checkbox's label names it, for screen readers too
	checked := boxes.Filter("[checked]").Map(func(_ int, s *goquery.Selection) string {
		return strings.TrimSpace(s.Parent().Filter("label").Text())
	})

	assert.Equal(t, []string{"Action", "Sci-Fi"}, checked)
}

func TestMultiSelectWithoutOptions(t *testing.T) {
	doc := componenttest.Render(t, MultiSelect(MultiSelectProps{
		Label: "Genres",
		Name:  "genres",
	}))

	// Nothing to pick, so no empty group
	assert.Equal(t, 0, doc.Find("fieldset").Length())
}

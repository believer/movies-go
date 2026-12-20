package multiselect

import (
	"believer/movies/components/componenttest"
	"believer/movies/components/list"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/a-h/templ"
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

func TestMultiSelectAction(t *testing.T) {
	props := MultiSelectProps{
		Label:  "Genres",
		Name:   "genres",
		Action: Action("New genre", "on click log 'new'"),
	}

	t.Run("comes after the options", func(t *testing.T) {
		props := props
		props.Options = []list.DataListItem{{Label: "Action", Value: "1"}}
		doc := componenttest.Render(t, MultiSelect(props))

		chips := doc.Find("fieldset .multi-select__options").Children()
		require.Equal(t, 2, chips.Length())

		action := chips.Last()
		assert.True(t, action.Is(`button[type="button"]`))
		assert.Equal(t, "New genre", strings.TrimSpace(action.Text()))
		assert.Equal(t, "on click log 'new'", action.AttrOr("_", ""))
	})

	// The group stays for the action, with nothing to pick yet
	t.Run("without options", func(t *testing.T) {
		doc := componenttest.Render(t, MultiSelect(props))

		assert.Equal(t, "Genres", doc.Find("fieldset legend").Text())
		assert.Equal(t, 1, doc.Find("fieldset button").Length())
	})
}

func TestMultiSelectSingle(t *testing.T) {
	doc := componenttest.Render(t, MultiSelect(MultiSelectProps{
		Label:    "Theme",
		Name:     "theme",
		Single:   true,
		Selected: []string{"dark"},
		Options: []list.DataListItem{
			{Label: "Light", Value: "light"},
			{Label: "Dark", Value: "dark"},
		},
		Attrs: templ.Attributes{"_": "on change log it"},
	}))

	group := doc.Find("fieldset")
	assert.Equal(t, "on change log it", group.AttrOr("_", ""))

	// One option at a time, so radios
	assert.Zero(t, group.Find(`input[type="checkbox"]`).Length())
	radios := group.Find(`input[type="radio"][name="theme"]`)
	require.Equal(t, 2, radios.Length())
	assert.Equal(t, "dark", radios.Filter("[checked]").AttrOr("value", ""))
}

package input

import (
	"believer/movies/components/componenttest"
	"believer/movies/timezone"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/a-h/templ"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// field returns the only input in doc
func field(t *testing.T, doc *goquery.Document) *goquery.Selection {
	t.Helper()

	input := doc.Find("input")
	require.Equal(t, 1, input.Length())

	return input
}

func TestLabel(t *testing.T) {
	t.Run("labels the field of its name", func(t *testing.T) {
		label := componenttest.Render(t, Label("title", "Title")).Find("label")

		assert.Equal(t, "title", label.AttrOr("for", ""))
		assert.Equal(t, "Title", label.Text())
	})

	t.Run("leaves out an empty label", func(t *testing.T) {
		assert.Zero(t, componenttest.Render(t, Label("title", "")).Find("label").Length())
	})
}

func TestInlineText(t *testing.T) {
	t.Run("a text field labelled for screen readers", func(t *testing.T) {
		input := field(t, componenttest.Render(t, InlineText(InlineTextProps{Name: "name", Label: "Name of Robin", Value: "Robin", Required: true})))

		assert.Equal(t, "text", input.AttrOr("type", ""))
		assert.Equal(t, "name", input.AttrOr("name", ""))
		assert.Equal(t, "Name of Robin", input.AttrOr("aria-label", ""))
		assert.Equal(t, "Robin", input.AttrOr("value", ""))
		assert.True(t, input.Is("[required]"))
	})

	t.Run("leaves out what it isn't given", func(t *testing.T) {
		input := field(t, componenttest.Render(t, InlineText(InlineTextProps{Name: "name", Label: "Name"})))

		assert.False(t, input.Is("[value]"))
		assert.False(t, input.Is("[required]"))
	})
}

func TestText(t *testing.T) {
	t.Run("a labelled text field", func(t *testing.T) {
		doc := componenttest.Render(t, Text(TextProps{Name: "title", Label: "Title"}))

		input := field(t, doc)
		assert.Equal(t, "text", input.AttrOr("type", ""))
		assert.Equal(t, "title", input.AttrOr("name", ""))
		assert.Equal(t, "title", input.AttrOr("id", ""))
		assert.Equal(t, "Title", doc.Find(`label[for="title"]`).Text())

		for _, attr := range []string{"required", "value", "list", "_", "aria-describedby", "enterkeyhint"} {
			assert.False(t, input.Is("["+attr+"]"), attr)
		}

		assert.Zero(t, doc.Find(".help").Length())
	})

	t.Run("its value, datalist, hyperscript and attributes", func(t *testing.T) {
		doc := componenttest.Render(t, Text(TextProps{
			Name:        "title",
			Value:       "Inception",
			List:        "titles",
			Hyperscript: "on input send change",
			Required:    true,
			Attrs:       templ.Attributes{"hx-get": "/movie/search"},
		}))

		input := field(t, doc)
		assert.True(t, input.Is("[required]"))

		for attr, want := range map[string]string{
			"value":  "Inception",
			"list":   "titles",
			"_":      "on input send change",
			"hx-get": "/movie/search",
		} {
			assert.Equal(t, want, input.AttrOr(attr, ""), attr)
		}
	})

	t.Run("a search field turns off autocorrect", func(t *testing.T) {
		input := field(t, componenttest.Render(t, Text(TextProps{Name: "search", Search: true})))

		for attr, want := range map[string]string{
			"type":           "search",
			"enterkeyhint":   "search",
			"autocorrect":    "off",
			"autocapitalize": "none",
			"spellcheck":     "false",
		} {
			assert.Equal(t, want, input.AttrOr(attr, ""), attr)
		}
	})

	t.Run("described by its help text and error", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			props TextProps
			want  string
		}{
			{"help", TextProps{Name: "title", HelpText: "As on IMDb"}, "title-help"},
			{"error", TextProps{Name: "title", ErrorID: "title-error"}, "title-error"},
			{"both", TextProps{Name: "title", HelpText: "As on IMDb", ErrorID: "title-error"}, "title-help title-error"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				doc := componenttest.Render(t, Text(tc.props))

				assert.Equal(t, tc.want, field(t, doc).AttrOr("aria-describedby", ""))
			})
		}

		help := componenttest.Render(t, Text(TextProps{Name: "title", HelpText: "As on IMDb"})).Find("#title-help")
		assert.Equal(t, "As on IMDb", help.Text())
	})

	t.Run("its children after the field", func(t *testing.T) {
		doc := componenttest.Render(t, Text(TextProps{Name: "search"}), componenttest.Children(templ.Raw(`<div class="search-results"></div>`)))

		assert.Equal(t, 1, doc.Find(".input > input + .search-results").Length())
	})
}

func TestPassword(t *testing.T) {
	t.Run("without help text", func(t *testing.T) {
		doc := componenttest.Render(t, Password(PasswordProps{Name: "password", Label: "Password"}))

		input := field(t, doc)
		assert.Equal(t, "password", input.AttrOr("type", ""))
		assert.Equal(t, "password", input.AttrOr("id", ""))
		assert.False(t, input.Is("[required]"))
		assert.Equal(t, "Password", doc.Find(`label[for="password"]`).Text())
		assert.Zero(t, doc.Find(".help").Length())
	})

	t.Run("required, with help text", func(t *testing.T) {
		doc := componenttest.Render(t, Password(PasswordProps{Name: "password", HelpText: "At least 8 characters", Required: true}))

		assert.True(t, field(t, doc).Is("[required]"))
		assert.Equal(t, "At least 8 characters", doc.Find(".help").Text())
	})
}

func TestNumber(t *testing.T) {
	t.Run("leaves out its unset bounds and value", func(t *testing.T) {
		doc := componenttest.Render(t, Number(NumberProps{Name: "position", Label: "Position"}))

		input := field(t, doc)
		assert.Equal(t, "number", input.AttrOr("type", ""))
		assert.Equal(t, "position", input.AttrOr("id", ""))
		assert.Equal(t, "Position", doc.Find(`label[for="position"]`).Text())

		for _, attr := range []string{"min", "max", "value", "required"} {
			assert.False(t, input.Is("["+attr+"]"), attr)
		}

		assert.Zero(t, doc.Find(".help").Length())
	})

	t.Run("emits zero bounds and value when explicitly set", func(t *testing.T) {
		doc := componenttest.Render(t, Number(NumberProps{
			Name:  "position",
			Min:   Int(0),
			Max:   Int(0),
			Value: Int(0),
		}))

		input := field(t, doc)
		for attr, want := range map[string]string{"min": "0", "max": "0", "value": "0"} {
			assert.Equal(t, want, input.AttrOr(attr, ""), attr)
		}
	})

	t.Run("its bounds, value and help text", func(t *testing.T) {
		doc := componenttest.Render(t, Number(NumberProps{
			Name:     "position",
			Min:      Int(1),
			Max:      Int(250),
			Value:    Int(12),
			Required: true,
			HelpText: "In minutes",
		}))

		input := field(t, doc)
		assert.True(t, input.Is("[required]"))

		for attr, want := range map[string]string{"min": "1", "max": "250", "value": "12"} {
			assert.Equal(t, want, input.AttrOr(attr, ""), attr)
		}

		assert.Equal(t, "In minutes", doc.Find(".help").Text())
	})
}

func TestDateTime(t *testing.T) {
	t.Run("a time in the viewer's time zone, which it names", func(t *testing.T) {
		doc := componenttest.Render(t, DateTime(DateTimeProps{
			Name:     "date",
			Label:    "Date",
			Value:    time.Date(2024, 5, 2, 0, 30, 0, 0, time.UTC),
			HelpText: "When you watched it.",
		}), componenttest.TimeZone("America/New_York"))

		input := doc.Find(`input[name="date"]`)
		assert.Equal(t, "datetime-local", input.AttrOr("type", ""))
		assert.Equal(t, "date", input.AttrOr("id", ""))
		assert.Equal(t, "2024-05-01T20:30", input.AttrOr("value", ""))
		assert.Equal(t, "Date", doc.Find(`label[for="date"]`).Text())
		assert.Equal(t, "When you watched it. Time zone is America/New_York.", doc.Find(".help").Text())

		// The form reads the time back in the same zone
		zone := doc.Find(`input[name="time_zone"]`)
		assert.Equal(t, "hidden", zone.AttrOr("type", ""))
		assert.Equal(t, "America/New_York", zone.AttrOr("value", ""))
	})

	t.Run("empty without a time", func(t *testing.T) {
		doc := componenttest.Render(t, DateTime(DateTimeProps{Name: "date", Label: "Date"}))

		assert.False(t, doc.Find(`input[name="date"]`).Is("[value]"))
		assert.Equal(t, "Time zone is "+timezone.Default.String()+".", doc.Find(".help").Text())
	})
}

func TestInlineNumber(t *testing.T) {
	t.Run("a whole number with any bounds", func(t *testing.T) {
		input := field(t, componenttest.Render(t, InlineNumber(InlineNumberProps{Name: "rating", Label: "Rating"})))

		assert.Equal(t, "number", input.AttrOr("type", ""))
		assert.Equal(t, "Rating", input.AttrOr("aria-label", ""))

		for _, attr := range []string{"step", "min", "max", "value", "required"} {
			assert.False(t, input.Is("["+attr+"]"), attr)
		}
	})

	// A zero is a bound like any other
	t.Run("its step, bounds and value", func(t *testing.T) {
		input := field(t, componenttest.Render(t, InlineNumber(InlineNumberProps{
			Name:     "rating",
			Label:    "Rating",
			Step:     "any",
			Min:      "0",
			Max:      "10",
			Value:    "0",
			Required: true,
		})))

		assert.True(t, input.Is("[required]"))

		for attr, want := range map[string]string{"step": "any", "min": "0", "max": "10", "value": "0"} {
			assert.Equal(t, want, input.AttrOr(attr, ""), attr)
		}
	})
}

func TestSelect(t *testing.T) {
	doc := componenttest.Render(t, Select(SelectProps{
		Name:     "source",
		Label:    "Import from",
		Required: true,
		Options:  []Option{{Value: "letterboxd", Label: "Letterboxd"}, {Value: "imdb", Label: "IMDb"}},
		Value:    "imdb",
	}))

	assert.Equal(t, "source", doc.Find(".input > label").AttrOr("for", ""))

	// Wrapped, for its chevron
	sel := doc.Find(".input > .select > select")
	require.Equal(t, 1, sel.Length())
	assert.Equal(t, "source", sel.AttrOr("id", ""))
	assert.Equal(t, "source", sel.AttrOr("name", ""))
	assert.True(t, sel.Is("[required]"))

	var values, labels []string

	sel.Find("option").Each(func(_ int, o *goquery.Selection) {
		values = append(values, o.AttrOr("value", ""))
		labels = append(labels, o.Text())
	})

	assert.Equal(t, []string{"letterboxd", "imdb"}, values)
	assert.Equal(t, []string{"Letterboxd", "IMDb"}, labels)
	assert.Equal(t, "imdb", sel.Find("option[selected]").AttrOr("value", ""))

	t.Run("an id of its own", func(t *testing.T) {
		doc := componenttest.Render(t, Select(SelectProps{ID: "import-source", Name: "source", Label: "Import from"}))

		assert.Equal(t, "import-source", doc.Find("label").AttrOr("for", ""))
		assert.Equal(t, "import-source", doc.Find("select").AttrOr("id", ""))
		assert.Equal(t, "source", doc.Find("select").AttrOr("name", ""))
	})
}

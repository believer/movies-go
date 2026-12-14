package section

import (
	"believer/movies/components/componenttest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/a-h/templ"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func render(t *testing.T, p Props) *goquery.Selection {
	t.Helper()

	section := componenttest.Render(t, Section(p), componenttest.Text("Content")).Find("section.section")
	require.Equal(t, 1, section.Length())

	return section
}

// subtitles are the section title's parenthesised notes
func subtitles(section *goquery.Selection) []string {
	return section.Find("h2 .section__subtitle").Map(func(_ int, s *goquery.Selection) string {
		return strings.Join(strings.Fields(s.Text()), "")
	})
}

func TestSection(t *testing.T) {
	t.Run("a title over its children", func(t *testing.T) {
		section := render(t, Props{Title: "Cast"})

		h2 := section.Find(".section__title h2")
		assert.Equal(t, "Cast", strings.TrimSpace(h2.Text()))
		assert.Zero(t, h2.Find("a").Length())
		assert.Empty(t, subtitles(section))
		assert.False(t, section.Is("[style]"))
		assert.Equal(t, 1, section.Find(".section__title hr.separator").Length())
		assert.Equal(t, "Content", strings.TrimSpace(section.Contents().Last().Text()))
	})

	t.Run("a title linking to the section's page", func(t *testing.T) {
		a := render(t, Props{Title: "Best of the year", Href: "/stats/best-of-the-year"}).Find("h2 a")

		require.Equal(t, 1, a.Length())
		assert.Equal(t, "/stats/best-of-the-year", a.AttrOr("href", ""))
		assert.Equal(t, "Best of the year", strings.TrimSpace(a.Text()))
	})

	t.Run("a subtitle, then the number of items", func(t *testing.T) {
		section := render(t, Props{Title: "Watched", Subtitle: "this year", NumberOfItems: 3})

		assert.Equal(t, []string{"(thisyear)", "(3)"}, subtitles(section))
	})

	t.Run("a large number of items with thousands separators", func(t *testing.T) {
		section := render(t, Props{Title: "Unseen", NumberOfItems: 1234})

		assert.Equal(t, []string{"(1,234)"}, subtitles(section))
	})

	t.Run("an action after the separator", func(t *testing.T) {
		action := templ.Raw(`<a class="action" href="/add">Add</a>`)
		title := render(t, Props{Title: "Watched", Action: action}).Find(".section__title")

		assert.Equal(t, []string{"h2", "hr", "a"}, title.Children().Map(func(_ int, s *goquery.Selection) string {
			return goquery.NodeName(s)
		}))
	})

	t.Run("its own style", func(t *testing.T) {
		section := render(t, Props{Title: "Awards", Style: "--gap: var(--spacing-6)"})

		assert.Equal(t, "--gap: var(--spacing-6);", section.AttrOr("style", ""))
	})
}

func TestLazy(t *testing.T) {
	// An empty placeholder the section replaces once it loads
	el := componenttest.Render(t, Lazy("/stats/streaks")).Find("body").Children()
	require.Equal(t, 1, el.Length())
	assert.Equal(t, "div", goquery.NodeName(el))
	assert.Empty(t, el.Children().Nodes)
	assert.Empty(t, el.Text())

	for attr, want := range map[string]string{
		"hx-get":     "/stats/streaks",
		"hx-trigger": "load",
		"hx-swap":    "outerHTML",
	} {
		got, _ := el.Attr(attr)
		assert.Equal(t, want, got, attr)
	}
}

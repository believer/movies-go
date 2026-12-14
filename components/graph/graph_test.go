package graph

import (
	"believer/movies/components/componenttest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var bars = []Bar{
	{Label: "2023", Value: 120, BarWidth: 20, BarHeight: 100, BarX: 0, BarY: 80},
	{Label: "2024", Value: 90, BarWidth: 20, BarHeight: 75, BarX: 24, BarY: 105},
}

// labels are the bars' labels and values, in order
func labels(doc *goquery.Document) []string {
	return doc.Find("svg text").Map(func(_ int, s *goquery.Selection) string {
		return strings.TrimSpace(s.Text())
	})
}

func TestGraph(t *testing.T) {
	t.Run("a bar per label", func(t *testing.T) {
		doc := componenttest.Render(t, Graph(Props{Title: "Movies per year", Bars: bars}))

		assert.Equal(t, "Movies per year", strings.TrimSpace(doc.Find("section h2").Text()))
		assert.Equal(t, 2, doc.Find("svg g").Length())
		assert.Equal(t, []string{"2023", "120", "2024", "90"}, labels(doc))

		bar := doc.Find("svg rect.bar").Last()
		assert.Equal(t, "24", bar.AttrOr("x", ""))
		assert.Equal(t, "105", bar.AttrOr("y", ""))
		assert.Equal(t, "75", bar.AttrOr("height", ""))
		assert.Zero(t, doc.Find("svg a").Length())
		assert.Zero(t, doc.Find(".empty-state").Length())
	})

	t.Run("large values with thousands separators", func(t *testing.T) {
		doc := componenttest.Render(t, Graph(Props{Title: "Watched by year", Bars: []Bar{{Label: "2011", Value: 1902}}}))

		assert.Equal(t, []string{"2011", "1,902"}, labels(doc))
	})

	t.Run("labels linking to their page", func(t *testing.T) {
		doc := componenttest.Render(t, Graph(Props{Title: "Movies per year", Bars: bars, Href: "/year"}))

		// The parser keeps xlink:href as href in the xlink namespace
		links := doc.Find("svg a").Map(func(_ int, s *goquery.Selection) string {
			return s.AttrOr("href", "")
		})

		assert.Equal(t, []string{"/year/2023", "/year/2024"}, links)
	})

	t.Run("no bars", func(t *testing.T) {
		doc := componenttest.Render(t, Graph(Props{Title: "Movies per year"}))

		assert.Zero(t, doc.Find("svg").Length())
		assert.Equal(t, "No movies seen", strings.TrimSpace(doc.Find("section .empty-state").Text()))
	})
}

func TestWithYear(t *testing.T) {
	doc := componenttest.Render(t, WithYear(WithYearProps{
		Props:        Props{Title: "Ratings", Bars: bars},
		BarHref:      "/rating",
		SectionHref:  "/stats/ratings",
		Route:        "/stats/ratings-by-year",
		SelectedYear: "2024",
		Years:        []string{"All", "2024", "2023"},
	}))

	assert.Equal(t, "/stats/ratings", doc.Find("section h2 a").AttrOr("href", ""))

	sel := doc.Find(".section__title select")
	require.Equal(t, 1, sel.Length())
	assert.Equal(t, "/stats/ratings-by-year", sel.AttrOr("hx-get", ""))
	assert.Equal(t, "2024", sel.Find("option[selected]").AttrOr("value", ""))
	assert.Equal(t, 3, sel.Find("option").Length())

	assert.Equal(t, "/rating/2023", doc.Find("svg a").First().AttrOr("href", ""))
}

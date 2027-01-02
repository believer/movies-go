package list

import (
	"believer/movies/components/componenttest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDlItem(t *testing.T) {
	render := func(t *testing.T, p DlProps) *goquery.Selection {
		t.Helper()

		doc := componenttest.Render(t, Dl(), componenttest.Children(DlItem(p)))
		item := doc.Find("dl.description-list > div.contents")
		require.Equal(t, 1, item.Length())

		return item
	}

	t.Run("its detail labels its value", func(t *testing.T) {
		item := render(t, DlProps{Detail: "Release date"})

		dt := item.Children().First()
		dd := item.Children().Last()
		assert.Equal(t, "dt", goquery.NodeName(dt))
		assert.Equal(t, "dd", goquery.NodeName(dd))
		assert.Equal(t, "Release date", strings.TrimSpace(dt.Text()))
		assert.Equal(t, "dl-release-date", dt.AttrOr("id", ""))
		assert.Equal(t, "dl-release-date", dd.AttrOr("aria-labelledby", ""))

		assert.False(t, item.Is("[id]"))
		assert.False(t, item.Is("[style]"))
		assert.False(t, dd.HasClass("dd--tabular"))
		assert.False(t, dd.HasClass("dd--column"))
	})

	// htmx swaps the item by its ID, so the label gets one of its own
	t.Run("an item with an ID", func(t *testing.T) {
		item := render(t, DlProps{Detail: "My rating", ID: "rating"})

		assert.Equal(t, "rating", item.AttrOr("id", ""))
		assert.Equal(t, "rating-label", item.Find("dt").AttrOr("id", ""))
		assert.Equal(t, "rating-label", item.Find("dd").AttrOr("aria-labelledby", ""))
	})

	t.Run("a tabular value in a column", func(t *testing.T) {
		item := render(t, DlProps{Detail: "Global rating", IsTabular: true, IsColumn: true})

		assert.True(t, item.Find("dd").HasClass("dd--tabular"))
		assert.True(t, item.Find("dd").HasClass("dd--column"))
		assert.False(t, item.Is("[style]"))
	})
}

func TestLi(t *testing.T) {
	render := func(t *testing.T, props ...LiProps) *goquery.Selection {
		t.Helper()

		li := componenttest.Render(t, Li(props...), componenttest.Text("Inception")).Find("li")
		require.Equal(t, 1, li.Length())

		return li
	}

	t.Run("a plain item has no class or style", func(t *testing.T) {
		li := render(t)

		assert.Equal(t, "Inception", li.Text())
		assert.False(t, li.Is("[class]"))
		assert.False(t, li.Is("[style]"))
		assert.False(t, li.Is("[data-number]"))
	})

	t.Run("a class of its own", func(t *testing.T) {
		li := render(t, LiProps{Class: "wrapped"})

		assert.Equal(t, "wrapped", li.AttrOr("class", ""))
		assert.False(t, li.Is("[style]"))
	})

	t.Run("numbered", func(t *testing.T) {
		li := render(t, LiProps{Style: Numbered, Number: 3})

		assert.True(t, li.HasClass("numbered"))
		assert.False(t, li.HasClass("numbered-with-value"))
		assert.Equal(t, "3", li.AttrOr("data-number", ""))
	})

	t.Run("numbered with a value", func(t *testing.T) {
		li := render(t, LiProps{Style: NumberedWithValue, Number: 8.5})

		assert.True(t, li.HasClass("numbered"))
		assert.True(t, li.HasClass("numbered-with-value"))
		assert.Equal(t, "8.5", li.AttrOr("data-number", ""))
	})

	// Two-digit numbers need a wider column, from the 10th item on
	t.Run("the number column's width", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			props LiProps
			want  string
		}{
			{"9 items", LiProps{Style: Numbered, Items: 9}, ""},
			{"10 items", LiProps{Style: Numbered, Items: 10}, "--number-col: 2ch;"},
			{"10 items with values", LiProps{Style: NumberedWithValue, Items: 10}, "--number-col: 2ch;"},
			{"10 plain items", LiProps{Style: Plain, Items: 10}, ""},
			{"set by hand", LiProps{Style: Numbered, Items: 10, NumberColumns: 4}, "--number-col: 4ch;"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				assert.Equal(t, tc.want, render(t, tc.props).AttrOr("style", ""))
			})
		}
	})
}

func TestOl(t *testing.T) {
	t.Run("a list", func(t *testing.T) {
		ol := componenttest.Render(t, Ol(), componenttest.Children(Li())).Find("ol")

		require.Equal(t, 1, ol.Length())
		assert.Equal(t, "list", strings.TrimSpace(ol.AttrOr("class", "")))
		assert.False(t, ol.Is("[id]"))
		assert.Equal(t, 1, ol.Children().Length())
	})

	t.Run("with an ID and a class", func(t *testing.T) {
		ol := componenttest.Render(t, Ol(Props{ID: "cast", Class: "grid"})).Find("ol")

		assert.Equal(t, "cast", ol.AttrOr("id", ""))
		assert.True(t, ol.HasClass("list"))
		assert.True(t, ol.HasClass("grid"))
	})
}

func TestDataList(t *testing.T) {
	doc := componenttest.Render(t, DataList([]DataListItem{
		{Label: "Christopher Nolan", Value: "1"},
		{Label: "Denis Villeneuve", Value: "2"},
		{Label: "Home", Value: "Home"},
	}, "directors"))

	options := doc.Find("datalist#directors option")
	require.Equal(t, 3, options.Length())
	assert.Equal(t, "Christopher Nolan", options.Eq(0).AttrOr("label", ""))
	assert.Equal(t, "1", options.Eq(0).AttrOr("value", ""))
	assert.Equal(t, "2", options.Eq(1).AttrOr("value", ""))
	assert.Equal(t, "Home", options.Eq(2).AttrOr("value", ""))
	_, hasLabel := options.Eq(2).Attr("label")
	assert.False(t, hasLabel)
}

package layout

import (
	"believer/movies/components/componenttest"
	"believer/movies/timezone"
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func meta(doc *goquery.Document, selector string) string {
	return doc.Find("meta"+selector).AttrOr("content", "")
}

func TestHtml(t *testing.T) {
	t.Run("defaults to the site's title and description", func(t *testing.T) {
		doc := componenttest.Render(t, Html())

		assert.Equal(t, "Movies", doc.Find("title").Text())
		assert.Equal(t, "Movies", meta(doc, `[property="og:title"]`))
		assert.Equal(t, "The movies I've watched during my lifetime.", meta(doc, `[name="description"]`))
		assert.Equal(t, "The movies I've watched during my lifetime.", meta(doc, `[property="og:description"]`))
	})

	t.Run("a page's own title and description", func(t *testing.T) {
		doc := componenttest.Render(t, Html(Props{Title: "Inception", Description: "Dreams within dreams"}))

		assert.Equal(t, "Inception", doc.Find("title").Text())
		assert.Equal(t, "Inception", meta(doc, `[property="og:title"]`))
		assert.Equal(t, "Dreams within dreams", meta(doc, `[name="description"]`))
		assert.Equal(t, "Dreams within dreams", meta(doc, `[property="og:description"]`))
	})

	t.Run("a logged-out user gets a login link", func(t *testing.T) {
		doc := componenttest.Render(t, Html(Props{DisplayAdd: true}))

		assert.Equal(t, 1, doc.Find(`nav a[href="/login"]`).Length())
		assert.Zero(t, doc.Find(`nav a[href="/settings"], nav a[href="/movie/new"]`).Length())
	})

	t.Run("a logged-in user gets settings", func(t *testing.T) {
		doc := componenttest.Render(t, Html(), componenttest.LoggedIn())

		assert.Equal(t, 1, doc.Find(`nav a[href="/settings"][aria-label="Settings"]`).Length())
		assert.Zero(t, doc.Find(`nav a[href="/login"]`).Length())
		assert.Zero(t, doc.Find(`nav a[href="/movie/new"]`).Length())
	})

	t.Run("and adds movies on the pages that ask for it", func(t *testing.T) {
		doc := componenttest.Render(t, Html(Props{DisplayAdd: true}), componenttest.LoggedIn())

		assert.Equal(t, 1, doc.Find(`nav a[href="/movie/new"][aria-label="Add movie"]`).Length())
	})

	t.Run("names the browser's time zone in the cookie the server reads", func(t *testing.T) {
		scripts := componenttest.Render(t, Html()).Find("head script").Text()

		assert.Contains(t, scripts, "document.cookie = `"+timezone.Cookie+"=${Intl.DateTimeFormat().resolvedOptions().timeZone};")
	})

	t.Run("puts the navigation in the body, after a skip link to the page's main content", func(t *testing.T) {
		var buf bytes.Buffer
		require.NoError(t, Html().Render(context.Background(), &buf))
		html := buf.String()

		// The parser would move a <nav> before <body> into it, so check the
		// markup as written
		assert.Less(t, strings.Index(html, "<body"), strings.Index(html, "<nav"))

		doc := componenttest.Render(t, Html(), componenttest.Text("Dreams within dreams"))

		skip := doc.Find("body > a.skip-link")
		assert.Equal(t, "Skip to content", strings.TrimSpace(skip.Text()))
		assert.Equal(t, "#main", skip.AttrOr("href", ""))
		assert.Equal(t, 1, doc.Find("body > nav").Length())
		assert.Equal(t, "Dreams within dreams", doc.Find("body > main#main").Text())
	})

	t.Run("a visually hidden h1 for a page whose design has none", func(t *testing.T) {
		doc := componenttest.Render(t, Html(Props{Title: "Stats", HiddenHeading: "Stats"}))

		assert.Equal(t, "Stats", doc.Find("main > h1.visually-hidden").Text())
	})

	t.Run("and none without one", func(t *testing.T) {
		doc := componenttest.Render(t, Html(Props{Title: "Not found"}))

		assert.Zero(t, doc.Find("h1").Length())
		assert.Equal(t, 1, doc.Find("main").Length())
	})

	t.Run("analytics only with a website ID", func(t *testing.T) {
		const analytics = `script[src="https://analytics.willcodefor.beer/script.js"]`

		t.Setenv("UMAMI_WEBSITE_ID", "")
		assert.Zero(t, componenttest.Render(t, Html()).Find(analytics).Length())

		t.Setenv("UMAMI_WEBSITE_ID", "abc-123")
		assert.Equal(t, "abc-123", componenttest.Render(t, Html()).Find(analytics).AttrOr("data-website-id", ""))
	})
}

func TestLayout(t *testing.T) {
	doc := componenttest.Render(t,
		Layout(Props{Title: "Inception", Subtitle: "2010"}),
		componenttest.Text("Dreams within dreams"),
	)

	assert.Equal(t, "Inception", doc.Find("title").Text())

	assert.Equal(t, 1, doc.Find("main").Length())

	page := doc.Find("body main section.layout")
	assert.Equal(t, "Inception", strings.TrimSpace(page.Find("h1").Text()))
	assert.Equal(t, "2010", strings.TrimSpace(page.Find(".subtitle").Text()))
	assert.Contains(t, page.Text(), "Dreams within dreams")
}

package layout

import (
	"believer/movies/components/componenttest"
	"believer/movies/timezone"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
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

	page := doc.Find("body main section.layout")
	assert.Equal(t, "Inception", strings.TrimSpace(page.Find("h1").Text()))
	assert.Equal(t, "2010", strings.TrimSpace(page.Find(".subtitle").Text()))
	assert.Contains(t, page.Text(), "Dreams within dreams")
}

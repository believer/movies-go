package form

import (
	"believer/movies/components/componenttest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/a-h/templ"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var field = componenttest.Children(templ.Raw(`<input name="title"/>`))

func render(t *testing.T, p Props) (*goquery.Document, *goquery.Selection) {
	t.Helper()

	doc := componenttest.Render(t, Form(p), field)

	f := doc.Find("form")
	require.Equal(t, 1, f.Length())

	return doc, f
}

func TestForm(t *testing.T) {
	t.Run("a form in a section: its fields, then a submit button", func(t *testing.T) {
		doc, f := render(t, Props{
			Attrs:  templ.Attributes{"hx-post": "/list"},
			Submit: "Create list",
		})

		assert.True(t, f.HasClass("form"))
		assert.True(t, f.HasClass("form--section"))
		assert.Equal(t, "/list", f.AttrOr("hx-post", ""))
		assert.Equal(t, 1, f.Find(`form > input[name="title"] + footer`).Length())

		submit := f.Find(`footer > button[type="submit"]`)
		require.Equal(t, 1, submit.Length())
		assert.False(t, submit.HasClass("secondary"))
		assert.Equal(t, "Create list", strings.TrimSpace(submit.Find(".content").Text()))

		assert.Zero(t, doc.Find("search").Length())
		assert.Zero(t, f.Find(".form__error").Length())
		assert.Zero(t, f.Find(".form__actions").Length())
		assert.Zero(t, doc.Find(".form__results").Length())
		assert.False(t, f.Is("[hx-target]"))
	})

	// A plain selector would find the first submit button on the page
	t.Run("its own submit button shows the request is running", func(t *testing.T) {
		_, f := render(t, Props{Submit: "Save"})

		assert.Equal(t, "find button[type='submit']", f.AttrOr("hx-indicator", ""))
	})

	t.Run("its attributes win over the defaults", func(t *testing.T) {
		_, f := render(t, Props{
			ResultsID: "results",
			Attrs:     templ.Attributes{"hx-indicator": "#spinner", "hx-target": "#elsewhere"},
		})

		assert.Equal(t, "#spinner", f.AttrOr("hx-indicator", ""))
		assert.Equal(t, "#elsewhere", f.AttrOr("hx-target", ""))
	})

	t.Run("a page's form isn't in a section", func(t *testing.T) {
		_, f := render(t, Props{Submit: "Log in", Page: true})

		assert.True(t, f.HasClass("form"))
		assert.False(t, f.HasClass("form--section"))
	})

	t.Run("an error before the submit button", func(t *testing.T) {
		_, f := render(t, Props{Submit: "Save", ErrorID: "list-error"})

		err := f.Find("footer > #list-error")
		require.Equal(t, 1, err.Length())
		assert.True(t, err.HasClass("form__error"))
		assert.Equal(t, "alert", err.AttrOr("role", ""))
		assert.Empty(t, err.Text())
		assert.Equal(t, 1, f.Find(`#list-error + button[type="submit"]`).Length())
	})

	t.Run("actions after the submit button", func(t *testing.T) {
		_, f := render(t, Props{
			Submit:  "Update review",
			Actions: templ.Raw(`<button type="button" class="delete">Delete review</button>`),
		})

		assert.Equal(t, 1, f.Find(`footer > .form__actions > button[type="submit"] + button.delete`).Length())
		assert.Equal(t, 1, f.Find(`button[type="submit"]`).Length())
	})

	t.Run("a search landmark", func(t *testing.T) {
		doc, _ := render(t, Props{Submit: "Search", Search: true})

		assert.Equal(t, 1, doc.Find("search > form").Length())
	})

	t.Run("its answer goes in the results after it", func(t *testing.T) {
		doc, f := render(t, Props{Submit: "Search", Search: true, ResultsID: "results"})

		assert.Equal(t, "#results", f.AttrOr("hx-target", ""))

		results := doc.Find("search + #results")
		require.Equal(t, 1, results.Length())
		assert.True(t, results.HasClass("form__results"))
		assert.Empty(t, results.Text())
	})

	t.Run("an inline form puts a secondary submit button after its fields", func(t *testing.T) {
		_, f := render(t, Props{Submit: "Save rating", Inline: true})

		assert.True(t, f.HasClass("form-inline"))
		assert.False(t, f.HasClass("form"))
		assert.Zero(t, f.Find("footer").Length())

		submit := f.Find(`input[name="title"] + button[type="submit"]`)
		require.Equal(t, 1, submit.Length())
		assert.True(t, submit.HasClass("secondary"))
		assert.Equal(t, "Save rating", strings.TrimSpace(submit.Find(".content").Text()))
		assert.Equal(t, "find button[type='submit']", f.AttrOr("hx-indicator", ""))
	})

	// The stylesheet lines the button up with the fields; the markup stays a
	// section form's
	t.Run("a row form in a section, with its submit button and error", func(t *testing.T) {
		_, f := render(t, Props{Submit: "Add friend", ErrorID: "friend-error", Row: true})

		assert.True(t, f.HasClass("form"))
		assert.True(t, f.HasClass("form--section"))
		assert.True(t, f.HasClass("form--row"))
		assert.Equal(t, 1, f.Find(`footer > #friend-error + button[type="submit"]`).Length())
		// Quieter than a page's main button: one of several on its page
		assert.True(t, f.Find(`button[type="submit"]`).HasClass("quiet"))
	})

	t.Run("a form isn't a row unless asked", func(t *testing.T) {
		_, f := render(t, Props{Submit: "Create list"})

		assert.False(t, f.HasClass("form--row"))
	})
}

func TestError(t *testing.T) {
	err := componenttest.Render(t, Error("delete-error")).Find("#delete-error")

	require.Equal(t, 1, err.Length())
	assert.True(t, err.HasClass("form__error"))
	assert.Equal(t, "alert", err.AttrOr("role", ""))
}

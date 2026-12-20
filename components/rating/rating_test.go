package rating

import (
	"believer/movies/components/componenttest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var rated = Props{MovieId: 456, Rating: 8, RatedAt: time.Date(2024, 5, 1, 20, 30, 0, 0, time.UTC)}

func TestRating(t *testing.T) {
	t.Run("links to the movies of the same Rating", func(t *testing.T) {
		doc := componenttest.Render(t, Rating(rated), componenttest.TimeZone("America/New_York"))

		item := doc.Find("#rating")
		require.Equal(t, 1, item.Length())
		assert.Equal(t, "My rating", strings.TrimSpace(item.Find("dt").Text()))

		a := item.Find("#rating-value a")
		assert.Equal(t, "/rating/8", a.AttrOr("href", ""))

		// Rated in the viewer's time zone
		at := a.Find("time")
		assert.Equal(t, "8", strings.TrimSpace(at.Text()))
		assert.Equal(t, "2024-05-01T20:30:00Z", at.AttrOr("datetime", ""))
		assert.Equal(t, "2024-05-01 16:30 (Wednesday)", at.AttrOr("title", ""))
	})

	t.Run("a logged-out user can't change it", func(t *testing.T) {
		assert.Zero(t, componenttest.Render(t, Rating(rated)).Find("button").Length())
	})

	t.Run("a logged-in user edits or deletes it", func(t *testing.T) {
		doc := componenttest.Render(t, Rating(rated), componenttest.LoggedIn())

		// Both wait in a menu beside the Rating
		assert.Equal(t, "Options for this rating", doc.Find("#rating-value .menu__toggle").AttrOr("aria-label", ""))
		menu := doc.Find("#rating-value .menu[popover]")
		require.Equal(t, 1, menu.Length())

		edit := menu.Find("button.menu__item[hx-get]")
		assert.Equal(t, "/movie/456/rating/edit?rating=8", edit.AttrOr("hx-get", ""))
		assert.Equal(t, "#rating-value", edit.AttrOr("hx-target", ""))

		del := menu.Find("button.menu__item--destructive[hx-delete]")
		assert.Equal(t, "/movie/456/rating", del.AttrOr("hx-delete", ""))
		assert.Equal(t, "#rating", del.AttrOr("hx-target", ""))
		assert.Equal(t, "Delete rating?", del.AttrOr("hx-confirm", ""))
		// The global rating updates once the Rating is gone, not when the
		// button is set up
		assert.Contains(t, del.AttrOr("hx-on::after:request", ""), "update-rating")
		_, onInit := del.Attr("hx-on::before:init")
		assert.False(t, onInit)
	})
}

func TestAddRating(t *testing.T) {
	t.Run("a logged-in user opens the form", func(t *testing.T) {
		doc := componenttest.Render(t, AddRating(AddRatingProps{MovieId: 456}), componenttest.LoggedIn())

		btn := doc.Find("#rating button")
		require.Equal(t, 1, btn.Length())
		assert.Equal(t, "/movie/456/rating/new", btn.AttrOr("hx-get", ""))
		assert.Equal(t, "#rating", btn.AttrOr("hx-target", ""))
	})

	t.Run("a logged-out user sees nothing", func(t *testing.T) {
		assert.Empty(t, componenttest.Render(t, AddRating(AddRatingProps{MovieId: 456})).Find("body").Children().Nodes)
	})
}

func TestRatingForms(t *testing.T) {
	t.Run("adding starts blank", func(t *testing.T) {
		doc := componenttest.Render(t, AddRatingForm(AddRatingProps{MovieId: 456}))

		f := doc.Find("#rating form")
		require.Equal(t, 1, f.Length())
		assert.Equal(t, "/movie/456/rating", f.AttrOr("hx-post", ""))
		assert.False(t, f.Is("[hx-put]"))
		assert.Contains(t, f.AttrOr("hx-on::before:cleanup", ""), "update-rating")

		input := f.Find(`input[name="rating"]`)
		assert.False(t, input.Is("[value]"))
		assert.True(t, input.Is("[required]"))
		assert.Equal(t, "1", input.AttrOr("min", ""))
		assert.Equal(t, "10", input.AttrOr("max", ""))

		// A rejected Rating's message
		assert.Equal(t, 1, f.Find("#rating-error[role='alert']").Length())
	})

	t.Run("editing starts from the current Rating", func(t *testing.T) {
		f := componenttest.Render(t, EditRating(EditRatingProps{MovieId: 456, CurrentRating: 4})).Find("form")

		require.Equal(t, 1, f.Length())
		assert.Equal(t, "/movie/456/rating", f.AttrOr("hx-put", ""))
		assert.False(t, f.Is("[hx-post]"))
		assert.Contains(t, f.AttrOr("hx-on::before:cleanup", ""), "update-rating")
		assert.Equal(t, "4", f.Find(`input[name="rating"]`).AttrOr("value", ""))
		assert.Equal(t, 1, f.Find("#rating-error[role='alert']").Length())
	})

	t.Run("a current Rating of 0 starts blank", func(t *testing.T) {
		f := componenttest.Render(t, EditRating(EditRatingProps{MovieId: 456})).Find("form")

		assert.False(t, f.Find(`input[name="rating"]`).Is("[value]"))
	})
}

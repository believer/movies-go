package handlers

import (
	"believer/movies/db/mocks"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRatingForms(t *testing.T) {
	app := fiber.New()
	h := NewMovieHandler(mocks.NewMockMovieQuerier(t), nil)
	app.Get("/movie/:id/rating/edit", h.GetEditRatingForm)
	app.Get("/movie/:id/rating/new", h.GetNewRatingForm)

	form := func(t *testing.T, path string) *goquery.Selection {
		t.Helper()

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		doc, err := goquery.NewDocumentFromReader(resp.Body)
		require.NoError(t, err)

		return doc.Find("form")
	}

	t.Run("edit updates the Rating, starting from the current one", func(t *testing.T) {
		f := form(t, "/movie/456/rating/edit?rating=4")

		assert.Equal(t, "/movie/456/rating", f.AttrOr("hx-put", ""))
		assert.Equal(t, "4", f.Find(`input[name="rating"]`).AttrOr("value", ""))
	})

	t.Run("new adds a Rating", func(t *testing.T) {
		f := form(t, "/movie/456/rating/new")

		assert.Equal(t, "/movie/456/rating", f.AttrOr("hx-post", ""))
	})
}

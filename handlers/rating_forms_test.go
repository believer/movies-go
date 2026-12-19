package handlers

import (
	"believer/movies/db/mocks"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRatingForms(t *testing.T) {
	app := fiber.New()
	h := NewMovieHandler(mocks.NewMockMovieQuerier(t), nil, nil)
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

func TestSaveRating(t *testing.T) {
	send := func(t *testing.T, h *MovieHandler, method string, rating string) *http.Response {
		t.Helper()

		app := fiber.New()
		app.Use(func(c *fiber.Ctx) error {
			c.Locals("UserId", "user-123")
			return c.Next()
		})
		app.Post("/movie/:id/rating", h.PostRating)
		app.Put("/movie/:id/rating", h.UpdateRating)

		req := httptest.NewRequest(method, "/movie/456/rating", strings.NewReader(url.Values{"rating": {rating}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := app.Test(req)
		require.NoError(t, err)

		return resp
	}

	// The mock fails the test if the handler writes anything
	for _, method := range []string{http.MethodPost, http.MethodPut} {
		for _, rating := range []string{"0", "11", "abc", "40000", ""} {
			t.Run(fmt.Sprintf("%s rejects %q", method, rating), func(t *testing.T) {
				resp := send(t, NewMovieHandler(mocks.NewMockMovieQuerier(t), nil, nil), method, rating)

				assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
				assert.Equal(t, "#rating-error", resp.Header.Get("HX-Retarget"))
			})
		}
	}

	t.Run("updates the Rating", func(t *testing.T) {
		repo := mocks.NewMockMovieQuerier(t)
		repo.On("UpdateRating", "user-123", 456, 7).Return(nil)

		resp := send(t, NewMovieHandler(repo, nil, nil), http.MethodPut, "7")

		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("updating a movie without a Rating answers 404", func(t *testing.T) {
		repo := mocks.NewMockMovieQuerier(t)
		repo.On("UpdateRating", "user-123", 456, 7).Return(sql.ErrNoRows)

		resp := send(t, NewMovieHandler(repo, nil, nil), http.MethodPut, "7")

		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

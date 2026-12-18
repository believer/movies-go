package handlers

import (
	"believer/movies/db"
	"believer/movies/db/mocks"
	"believer/movies/types"
	"bytes"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
)

func setupReviewApp(h *ReviewHandler) *fiber.App {
	app := fiber.New()

	app.Use(func(c *fiber.Ctx) error {
		c.Locals("UserId", "user-123")
		c.Locals("IsAuthenticated", c.Cookies("token") != "")
		return c.Next()
	})

	app.Get("/review/new", h.AddMovieReview)
	app.Post("/review/new", h.InsertMovieReview)
	app.Get("/review/:id/edit", h.EditMovieReview)
	app.Put("/review/:id", h.UpdateMovieReview)
	app.Delete("/review/:id", h.DeleteMovieReview)

	return app
}

func TestAddMovieReview(t *testing.T) {
	t.Run("authorized", func(t *testing.T) {
		repo := mocks.NewMockReviewQuerier(t)
		app := setupReviewApp(NewReviewHandler(repo))

		req := httptest.NewRequest(http.MethodGet, "/review/new?movieId=456", nil)
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})

		resp, err := app.Test(req)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})
}

func TestInsertMovieReview(t *testing.T) {
	t.Run("authorized", func(t *testing.T) {
		repo := mocks.NewMockReviewQuerier(t)
		mockReview := types.Review{
			ID:      1,
			Content: "Great movie",
			Private: false,
		}
		repo.On("InsertReview", "Great movie", false, "user-123", 456).Return(mockReview, nil)

		app := setupReviewApp(NewReviewHandler(repo))

		form := url.Values{}
		form.Add("review", "Great movie")
		form.Add("review_private", "false")

		req := httptest.NewRequest(http.MethodPost, "/review/new?movieId=456", bytes.NewBufferString(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})

		resp, err := app.Test(req)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})
}

func TestEditMovieReview(t *testing.T) {
	t.Run("authorized", func(t *testing.T) {
		repo := mocks.NewMockReviewQuerier(t)
		mockReview := types.Review{
			ID:      1,
			Content: "Great movie",
			Private: false,
		}
		repo.On("GetReviewByID", "1", "user-123").Return(mockReview, nil)

		app := setupReviewApp(NewReviewHandler(repo))

		req := httptest.NewRequest(http.MethodGet, "/review/1/edit?movieId=456", nil)
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})

		resp, err := app.Test(req)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})
}

func TestUpdateMovieReview(t *testing.T) {
	t.Run("authorized", func(t *testing.T) {
		repo := mocks.NewMockReviewQuerier(t)
		mockReview := types.Review{
			ID:      1,
			Content: "Updated content",
			Private: true,
		}
		repo.On("UpdateReview", "1", "user-123", "Updated content", true).Return(mockReview, nil)

		app := setupReviewApp(NewReviewHandler(repo))

		form := url.Values{}
		form.Add("review", "Updated content")
		form.Add("review_private", "true")

		req := httptest.NewRequest(http.MethodPut, "/review/1?movieId=456", bytes.NewBufferString(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})

		resp, err := app.Test(req)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})
}

func TestDeleteMovieReview(t *testing.T) {
	t.Run("authorized", func(t *testing.T) {
		repo := mocks.NewMockReviewQuerier(t)
		repo.On("DeleteReview", "1", "user-123").Return(nil)

		app := setupReviewApp(NewReviewHandler(repo))

		req := httptest.NewRequest(http.MethodDelete, "/review/1?movieId=456", nil)
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})

		resp, err := app.Test(req)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})
}

func TestReviewOfAnotherUser(t *testing.T) {
	send := func(t *testing.T, app *fiber.App, method string, path string, body string) int {
		t.Helper()

		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})
		resp, err := app.Test(req)
		assert.NoError(t, err)

		return resp.StatusCode
	}

	t.Run("edit form returns 404", func(t *testing.T) {
		repo := mocks.NewMockReviewQuerier(t)
		repo.On("GetReviewByID", "99", "user-123").Return(types.Review{}, sql.ErrNoRows)

		app := setupReviewApp(NewReviewHandler(repo))

		assert.Equal(t, http.StatusNotFound, send(t, app, http.MethodGet, "/review/99/edit?movieId=456", ""))
	})

	t.Run("update returns 404", func(t *testing.T) {
		repo := mocks.NewMockReviewQuerier(t)
		repo.On("UpdateReview", "99", "user-123", "Changed", false).Return(types.Review{}, sql.ErrNoRows)

		app := setupReviewApp(NewReviewHandler(repo))

		assert.Equal(t, http.StatusNotFound, send(t, app, http.MethodPut, "/review/99?movieId=456", "review=Changed"))
	})

	t.Run("delete returns 404", func(t *testing.T) {
		repo := mocks.NewMockReviewQuerier(t)
		repo.On("DeleteReview", "99", "user-123").Return(sql.ErrNoRows)

		app := setupReviewApp(NewReviewHandler(repo))

		assert.Equal(t, http.StatusNotFound, send(t, app, http.MethodDelete, "/review/99?movieId=456", ""))
	})
}

func TestReviewContent(t *testing.T) {
	send := func(t *testing.T, app *fiber.App, method string, path string, review string) *http.Response {
		t.Helper()

		req := httptest.NewRequest(method, path, bytes.NewBufferString(url.Values{"review": {review}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})
		resp, err := app.Test(req)
		assert.NoError(t, err)

		return resp
	}

	// The mock fails the test if the handler writes anything
	for _, review := range []string{"", " \n\t"} {
		t.Run(fmt.Sprintf("adding %q answers 422", review), func(t *testing.T) {
			app := setupReviewApp(NewReviewHandler(mocks.NewMockReviewQuerier(t)))

			resp := send(t, app, http.MethodPost, "/review/new?movieId=456", review)

			assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
			assert.Equal(t, "#review-error", resp.Header.Get("HX-Retarget"))
		})
	}

	t.Run("adding a second Review answers 409", func(t *testing.T) {
		repo := mocks.NewMockReviewQuerier(t)
		repo.On("InsertReview", "Again", false, "user-123", 456).Return(types.Review{}, db.ErrReviewExists)

		resp := send(t, setupReviewApp(NewReviewHandler(repo)), http.MethodPost, "/review/new?movieId=456", "Again")

		assert.Equal(t, http.StatusConflict, resp.StatusCode)
		assert.Equal(t, "#review-error", resp.Header.Get("HX-Retarget"))
	})

	t.Run("editing down to blank deletes the Review", func(t *testing.T) {
		repo := mocks.NewMockReviewQuerier(t)
		repo.On("DeleteReview", "1", "user-123").Return(nil)

		resp := send(t, setupReviewApp(NewReviewHandler(repo)), http.MethodPut, "/review/1?movieId=456", "  ")

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "closest section", resp.Header.Get("HX-Retarget"))
	})

	t.Run("editing another user's Review down to blank answers 404", func(t *testing.T) {
		repo := mocks.NewMockReviewQuerier(t)
		repo.On("DeleteReview", "99", "user-123").Return(sql.ErrNoRows)

		resp := send(t, setupReviewApp(NewReviewHandler(repo)), http.MethodPut, "/review/99?movieId=456", "")

		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

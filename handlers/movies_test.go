package handlers

import (
	"believer/movies/components/list"
	"believer/movies/components/movie"
	"believer/movies/db/dbtest"
	"believer/movies/db/mocks"
	"believer/movies/types"
	"believer/movies/views"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func setupMovieApp(h *MovieHandler) *fiber.App {
	app := fiber.New()

	app.Use(func(c *fiber.Ctx) error {
		c.Locals("UserId", "user-123")
		c.Locals("IsAuthenticated", c.Cookies("token") != "")
		return c.Next()
	})

	app.Get("/movie/imdb", h.GetByImdbId)
	app.Get("/movie/new", h.GetMovieNew)
	app.Get("/movie/search", h.HandleSearch)
	app.Get("/movie/:id", h.GetMovieByID)
	app.Get("/movie/:id/seen/others", h.GetMovieOthersSeenByID)
	app.Get("/movie/:id/watch-providers", h.WatchProviders)
	app.Delete("/movie/:id/now-playing", h.DeleteNowPlaying)
	app.Delete("/movie/:id/seen/:seenId", h.DeleteSeenMovie)
	app.Get("/movie/:id/seen/:seenId/edit", h.GetSeenMovie)
	app.Put("/movie/:id/seen/:seenId/edit", h.UpdateSeenMovie)

	return app
}

func TestGetMovieByID(t *testing.T) {
	t.Run("returns 200 with movie details", func(t *testing.T) {
		repo := mocks.NewMockMovieQuerier(t)

		mockMovie := types.Movie{
			ID:    456,
			Title: "Inception",
		}
		mockReview := types.Review{ID: 1, Content: "Good"}
		mockOthers := types.OthersStats{Seen: 2, AverageRating: 8.5}
		mockSeen := []movie.WatchedAt{{ID: 1}}
		mockCast := []views.CastDTO{{Job: "Director"}}

		repo.On("GetByID", "456", "user-123").Return(mockMovie, nil)
		repo.On("GetReviewByMovieID", "456", "user-123").Return(mockReview, nil)
		repo.On("IsWatchlisted", "456", "user-123").Return(false, nil)
		repo.On("RatingsByOthers", "456").Return(mockOthers, nil)
		repo.On("SeenByUser", "456", "user-123").Return(mockSeen, nil)
		repo.On("Cast", "456").Return(mockCast, false, nil)

		app := setupMovieApp(NewMovieHandler(repo, nil))

		req := httptest.NewRequest(http.MethodGet, "/movie/inception-456", nil)
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})
		resp, err := app.Test(req)

		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})
}

func TestGetMovieOthersSeenByID(t *testing.T) {
	t.Run("returns 200", func(t *testing.T) {
		repo := mocks.NewMockMovieQuerier(t)
		mockOthers := types.OthersStats{Seen: 2, AverageRating: 8.5}
		repo.On("RatingsByOthers", "456").Return(mockOthers, nil)

		app := setupMovieApp(NewMovieHandler(repo, nil))

		req := httptest.NewRequest(http.MethodGet, "/movie/inception-456/seen/others", nil)
		resp, err := app.Test(req)

		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})
}

func TestGetByImdbId(t *testing.T) {
	t.Run("returns existing movie", func(t *testing.T) {
		repo := mocks.NewMockMovieQuerier(t)
		mockMovie := types.Movie{ID: 456, Title: "Inception"}
		repo.On("GetMovieByImdbID", "tt1375666").Return(mockMovie, nil)

		app := setupMovieApp(NewMovieHandler(repo, nil))

		req := httptest.NewRequest(http.MethodGet, "/movie/imdb?imdbId=tt1375666", nil)
		resp, err := app.Test(req)

		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})
}

func TestDeleteNowPlaying(t *testing.T) {
	t.Run("authorized", func(t *testing.T) {
		repo := mocks.NewMockMovieQuerier(t)
		mockMovie := types.Movie{ID: 456, Title: "Inception", ImdbId: "tt1375666"}
		repo.On("DeleteNowPlayingDirect", "user-123", 456).Return(nil)
		repo.On("GetByID", "456", "user-123").Return(mockMovie, nil)
		repo.On("SeenByUser", "456", "user-123").Return([]movie.WatchedAt{}, nil)
		repo.On("IsWatchlisted", "456", "user-123").Return(true, nil)

		app := setupMovieApp(NewMovieHandler(repo, nil))

		req := httptest.NewRequest(http.MethodDelete, "/movie/456/now-playing", nil)
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})
		resp, err := app.Test(req)

		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})
}

// The repository returns sql.ErrNoRows for a Watch that isn't the user's
func TestSeenMovieNotTheUsers(t *testing.T) {
	send := func(t *testing.T, app *fiber.App, method string, path string, body string) int {
		t.Helper()

		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})
		resp, err := app.Test(req)
		assert.NoError(t, err)

		return resp.StatusCode
	}

	t.Run("edit form returns 404", func(t *testing.T) {
		repo := mocks.NewMockMovieQuerier(t)
		repo.On("GetSeenMovie", "99", "user-123").Return(views.WatchData{}, sql.ErrNoRows)

		app := setupMovieApp(NewMovieHandler(repo, nil))

		assert.Equal(t, http.StatusNotFound, send(t, app, http.MethodGet, "/movie/456/seen/99/edit", ""))
	})

	t.Run("update returns 404", func(t *testing.T) {
		repo := mocks.NewMockMovieQuerier(t)
		repo.On("UpdateSeenMovie", "99", "user-123", mock.Anything, []string{"2"}, []string{"Kim"}).Return(sql.ErrNoRows)

		app := setupMovieApp(NewMovieHandler(repo, nil))

		assert.Equal(t, http.StatusNotFound, send(t, app, http.MethodPut, "/movie/456/seen/99/edit", "watched_at=2026-05-06&friend=2&new_friends=Kim,+kim"))
	})

	t.Run("delete returns 404", func(t *testing.T) {
		// DeleteSeenMovie runs in a transaction the handler rolls back, so
		// it needs a real one
		tx, err := dbtest.Open(t).Beginx()
		require.NoError(t, err)

		repo := mocks.NewMockMovieQuerier(t)
		repo.On("Begin").Return(tx, nil)
		repo.On("DeleteSeenMovie", mock.Anything, "99", "user-123").Return(sql.ErrNoRows)

		app := setupMovieApp(NewMovieHandler(repo, nil))

		assert.Equal(t, http.StatusNotFound, send(t, app, http.MethodDelete, "/movie/456/seen/99", ""))
	})
}

func TestGetMovieNewFromSuggestion(t *testing.T) {
	t.Run("fills in the suggested Watch", func(t *testing.T) {
		repo := mocks.NewMockMovieQuerier(t)
		repo.On("GetFriends", "user-123").Return([]list.DataListItem{{Label: "Alex", Value: "4"}, {Label: "Robin", Value: "5"}}, nil)
		repo.On("GetWatchSuggestion", 9, "user-123").Return(types.WatchSuggestion{
			ID:         9,
			MovieID:    456,
			Title:      "Heat",
			ImdbID:     "tt0113277",
			WatchedAt:  time.Date(2022, 6, 1, 20, 30, 0, 0, time.UTC),
			FriendID:   5,
			FriendName: "Robin",
		}, nil)
		repo.On("IsWatchlisted", "456", "user-123").Return(false, nil)
		repo.On("GetMovieByIDSimple", 456).Return(types.Movie{ID: 456, Title: "Heat"}, nil)

		app := setupMovieApp(NewMovieHandler(repo, nil))
		req := httptest.NewRequest(http.MethodGet, "/movie/new?suggestion=9", nil)
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})

		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		doc, err := goquery.NewDocumentFromReader(resp.Body)
		require.NoError(t, err)

		assert.Equal(t, "9", doc.Find(`input[name="suggestion"]`).AttrOr("value", ""))
		assert.Equal(t, "tt0113277", doc.Find(`input[name="imdb_id"]`).AttrOr("value", ""))
		// In UTC, as the field reads it
		assert.Equal(t, "2022-06-01T20:30", doc.Find(`input[name="watched_at"]`).AttrOr("value", ""))
		assert.Equal(t, "Robin", doc.Find(`select[name="friend"] option[selected]`).Text())
		assert.True(t, doc.Find("details").Is("[open]"))
	})

	t.Run("doesn't find another user's", func(t *testing.T) {
		repo := mocks.NewMockMovieQuerier(t)
		repo.On("GetFriends", "user-123").Return([]list.DataListItem{}, nil)
		repo.On("GetWatchSuggestion", 9, "user-123").Return(types.WatchSuggestion{}, sql.ErrNoRows)

		app := setupMovieApp(NewMovieHandler(repo, nil))
		req := httptest.NewRequest(http.MethodGet, "/movie/new?suggestion=9", nil)
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})

		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

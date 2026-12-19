package handlers

import (
	"believer/movies/db/mocks"
	"believer/movies/null"
	"believer/movies/timezone"
	"believer/movies/types"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupFeedApp(feedRepo *mocks.MockFeedQuerier, nowPlayingRepo *mocks.MockNowPlayingQuerier) *fiber.App {
	app := fiber.New()

	app.Use(func(c *fiber.Ctx) error {
		c.Locals("UserId", "user-123")
		c.Locals("IsAuthenticated", false)
		c.Locals(timezone.Key, timezone.Parse(c.Cookies(timezone.Cookie)))
		return c.Next()
	})

	h := NewFeedHandler(feedRepo, nowPlayingRepo)
	app.Get("/", h.GetFeed)

	return app
}

func TestGetFeed(t *testing.T) {
	t.Run("success home feed", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

		mockMovies := types.Movies{
			{ID: 1, Title: "Inception"},
		}
		mockNowPlaying := types.Movies{
			{ID: 2, Title: "Avatar 3"},
		}

		feedRepo.On("GetFeedMovies", "user-123", 0).Return(mockMovies, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(mockNowPlaying, nil)

		app := setupFeedApp(feedRepo, nowPlayingRepo)

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		resp, err := app.Test(req)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("a page below 1 shows the first page", func(t *testing.T) {
		for _, page := range []string{"0", "-3"} {
			feedRepo := mocks.NewMockFeedQuerier(t)
			nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

			feedRepo.On("GetFeedMovies", "user-123", 0).Return(types.Movies{{ID: 1, Title: "Inception"}}, nil)
			nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

			app := setupFeedApp(feedRepo, nowPlayingRepo)

			resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/?page="+page, nil))
			assert.NoError(t, err)
			assert.Equal(t, http.StatusOK, resp.StatusCode, page)
		}
	})

	t.Run("empty home feed shows now playing", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

		mockNowPlaying := types.Movies{
			{ID: 2, Title: "Avatar 3"},
		}

		feedRepo.On("GetFeedMovies", "user-123", 0).Return(types.Movies{}, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(mockNowPlaying, nil)

		app := setupFeedApp(feedRepo, nowPlayingRepo)

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		resp, err := app.Test(req)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		body, err := io.ReadAll(resp.Body)
		assert.NoError(t, err)
		assert.Contains(t, string(body), `class="now-playing"`)
		assert.Contains(t, string(body), "Avatar 3")
		assert.Contains(t, string(body), "No movies seen")
	})

	t.Run("empty home feed without now playing", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

		feedRepo.On("GetFeedMovies", "user-123", 0).Return(types.Movies{}, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

		app := setupFeedApp(feedRepo, nowPlayingRepo)

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		resp, err := app.Test(req)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		body, err := io.ReadAll(resp.Body)
		assert.NoError(t, err)
		assert.NotContains(t, string(body), `class="now-playing"`)
		assert.Contains(t, string(body), "No movies seen")
	})

	t.Run("search movies", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

		mockMovies := types.Movies{
			{ID: 1, Title: "Inception"},
		}
		mockNowPlaying := types.Movies{}

		feedRepo.On("SearchMovies", "Inception").Return(mockMovies, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(mockNowPlaying, nil)

		app := setupFeedApp(feedRepo, nowPlayingRepo)

		req := httptest.NewRequest(http.MethodGet, "/?search=Inception", nil)
		resp, err := app.Test(req)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("pushes the search's URL escaped", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

		feedRepo.On("SearchMovies", "Fast & Furious #7").Return(types.Movies{}, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

		app := setupFeedApp(feedRepo, nowPlayingRepo)

		req := httptest.NewRequest(http.MethodGet, "/?search="+url.QueryEscape("Fast & Furious #7"), nil)
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, "/?search=Fast+%26+Furious+%237", resp.Header.Get("HX-Push-Url"))
	})

	// April 30 at 23:30 in UTC is May 1 in Stockholm, and still April 30 in
	// New York
	t.Run("dates and groups Watches in the viewer's time zone", func(t *testing.T) {
		tests := []struct {
			zone  string
			month string
			date  string
			title string
		}{
			{"Europe/Stockholm", "May", "May 1, 2022", "2022-05-01 01:30 (Sunday)"},
			{"America/New_York", "April", "April 30, 2022", "2022-04-30 19:30 (Saturday)"},
		}

		for _, tc := range tests {
			t.Run(tc.zone, func(t *testing.T) {
				feedRepo := mocks.NewMockFeedQuerier(t)
				nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

				watchedAt := time.Date(2022, 4, 30, 23, 30, 0, 0, time.UTC)
				feedRepo.On("GetFeedMovies", "user-123", 0).Return(types.Movies{
					{ID: 1, Title: "Inception", WatchedAt: null.Time{NullTime: sql.NullTime{Time: watchedAt, Valid: true}}},
				}, nil)
				nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

				app := setupFeedApp(feedRepo, nowPlayingRepo)

				req := httptest.NewRequest(http.MethodGet, "/", nil)
				req.AddCookie(&http.Cookie{Name: timezone.Cookie, Value: tc.zone})
				resp, err := app.Test(req)
				require.NoError(t, err)
				require.Equal(t, http.StatusOK, resp.StatusCode)

				doc, err := goquery.NewDocumentFromReader(resp.Body)
				require.NoError(t, err)

				assert.Equal(t, tc.month, strings.TrimSpace(doc.Find(".feed-list__month").Text()))

				watched := doc.Find(".feed-list__card time")
				assert.Equal(t, tc.date, strings.TrimSpace(watched.Text()))
				assert.Equal(t, tc.title, watched.AttrOr("title", ""))
				assert.Equal(t, "2022-04-30T23:30:00Z", watched.AttrOr("datetime", ""))
			})
		}
	})
}

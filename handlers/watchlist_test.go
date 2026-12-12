package handlers

import (
	"believer/movies/db/mocks"
	"believer/movies/null"
	"believer/movies/types"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWatchlistDates(t *testing.T) {
	// Released in 2027, added to the watchlist in 2026
	movie := types.Movie{
		ID:          1,
		Title:       "Dune: Part Three",
		CreatedAt:   time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC),
		ReleaseDate: null.Time{NullTime: sql.NullTime{Time: time.Date(2027, 12, 18, 0, 0, 0, 0, time.UTC), Valid: true}},
	}

	tests := []struct {
		order string
		date  string
		href  string
	}{
		{"Release date", "2027-12-18", "/year/2027"},
		{"Date added", "2026-03-01", "/year/2026"},
	}

	for _, tt := range tests {
		t.Run(tt.order, func(t *testing.T) {
			repo := mocks.NewMockWatchlistQuerier(t)
			repo.On("GetUnreleasedMovies", "user-123", tt.order).Return(types.Movies{movie}, nil)

			app := fiber.New()
			app.Use(func(c *fiber.Ctx) error {
				c.Locals("UserId", "user-123")
				return c.Next()
			})
			app.Get("/watchlist/unreleased-movies", NewWatchlistHandler(repo).GetWatchlistUnreleasedMovies)

			path := "/watchlist/unreleased-movies?" + url.Values{"sortOrder": {tt.order}}.Encode()
			resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
			require.NoError(t, err)

			doc, err := goquery.NewDocumentFromReader(resp.Body)
			require.NoError(t, err)

			link := doc.Find("a").FilterFunction(func(_ int, a *goquery.Selection) bool {
				return a.Text() == tt.date
			})
			require.Equal(t, 1, link.Length(), "a link reading %s", tt.date)
			assert.Equal(t, tt.href, link.AttrOr("href", ""))
		})
	}
}

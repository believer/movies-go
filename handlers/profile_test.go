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
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetProfile(t *testing.T) {
	repo := mocks.NewMockProfileQuerier(t)
	repo.On("GetProfile", 5, "user-123").Return(types.Profile{
		FriendID:        5,
		Name:            "Robin",
		Username:        "robin",
		WatchedTogether: 3,
		LastTogether:    sql.NullTime{Time: time.Date(2021, 1, 1, 20, 0, 0, 0, time.UTC), Valid: true},
		Movies:          1234,
		MoviesThisYear:  56,
		AverageRating:   7.333,
	}, nil)
	repo.On("GetProfileWatches", 5, "user-123").Return(types.Movies{
		{ID: 7, Title: "Heat", WatchedAt: null.Time{NullTime: sql.NullTime{Time: time.Date(2022, 3, 4, 20, 0, 0, 0, time.UTC), Valid: true}}, Rating: null.Int64{NullInt64: sql.NullInt64{Int64: 9, Valid: true}}},
	}, nil)
	repo.On("GetProfileGenres", 5, "user-123").Return([]types.ListItem{{Name: "Drama", ID: "1", Count: 42}}, nil)

	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("UserId", "user-123")
		c.Locals("IsAuthenticated", true)
		// A day ahead of UTC at 20:00
		c.Locals(timezone.Key, timezone.Parse("Asia/Tokyo"))
		return c.Next()
	})
	app.Get("/friend/:id", NewProfileHandler(repo).GetProfile)

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/friend/robin-5", nil))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	body := string(b)

	assert.Contains(t, body, "<title>Robin")
	assert.Contains(t, body, "1,234")
	assert.Contains(t, body, "7.3")
	assert.Contains(t, body, "January 02, 2021")
	assert.Contains(t, body, `<time datetime="2022-03-04T20:00:00Z">2022-03-05</time>`)
	assert.Contains(t, body, `href="/movie/heat-7"`)
	assert.Contains(t, body, `href="/genre/drama-1"`)
}

package handlers

import (
	"believer/movies/db"
	"believer/movies/db/mocks"
	"believer/movies/types"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupLocationApp(h *LocationHandler) *fiber.App {
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("UserId", "user-123")
		c.Locals("IsAuthenticated", true)
		return c.Next()
	})
	app.Get("/location", h.ListLocations)
	app.Get("/location/stats", h.GetLocationStats)
	app.Get("/location/:id", h.GetLocation)

	return app
}

func TestLocationHandler(t *testing.T) {
	t.Run("lists the user's Locations", func(t *testing.T) {
		repo := mocks.NewMockLocationQuerier(t)
		repo.On("ListLocations", "user-123").Return([]db.LocationItem{
			{ID: 1, Name: "Filmstaden"},
			{ID: 2, Name: "Home"},
		}, nil)

		app := setupLocationApp(NewLocationHandler(repo))
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/location", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		bodyBytes, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		body := string(bodyBytes)
		assert.Contains(t, body, `href="/location/filmstaden-1"`)
		assert.Contains(t, body, `href="/location/home-2"`)
	})

	t.Run("renders Location stats with year selector", func(t *testing.T) {
		repo := mocks.NewMockLocationQuerier(t)
		repo.On("GetLocationStats", "user-123", "2024").Return([]types.ListItem{
			{ID: "2", Name: "Home", Count: 5},
		}, nil)
		repo.On("FirstWatchYear", "user-123").Return(2022, nil)

		app := setupLocationApp(NewLocationHandler(repo))
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/location/stats?year=2024", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		bodyBytes, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		body := string(bodyBytes)
		assert.Contains(t, body, `href="/location"`)
		assert.Contains(t, body, `href="/location/home-2"`)
		assert.Contains(t, body, `hx-get="/location/stats"`)
		assert.Contains(t, body, "Locations")
	})

	t.Run("renders movies watched at a Location", func(t *testing.T) {
		repo := mocks.NewMockLocationQuerier(t)
		repo.On("GetLocationName", "2", "user-123").Return("Home", nil)
		repo.On("GetLocationMovies", "2", "user-123", 0).Return(types.Movies{
			{ID: 10, Title: "Heat", Seen: true},
		}, nil)

		app := setupLocationApp(NewLocationHandler(repo))
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/location/home-2", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		bodyBytes, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		body := string(bodyBytes)
		assert.Contains(t, body, "Home")
		assert.Contains(t, body, "Heat")
	})

	t.Run("returns 404 for unknown or another user's Location", func(t *testing.T) {
		repo := mocks.NewMockLocationQuerier(t)
		repo.On("GetLocationName", "99", "user-123").Return("", sql.ErrNoRows)

		app := setupLocationApp(NewLocationHandler(repo))
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/location/99", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

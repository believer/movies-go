package handlers

import (
	"believer/movies/db/mocks"
	"believer/movies/types"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
)

type seriesHandlerTest struct {
	name         string
	url          string
	mockSetup    func(*mocks.MockSeriesQuerier)
	mockAssert   func(*mocks.MockSeriesQuerier)
	expectedCode int
}

func setupSeriesApp(h *SeriesHandler) *fiber.App {
	app := fiber.New()

	app.Use(func(c *fiber.Ctx) error {
		c.Locals("UserId", "user-123")
		c.Locals("IsAuthenticated", c.Cookies("token") != "")
		return c.Next()
	})

	app.Get("/series/:id", h.GetSeries)

	return app
}

func runSeriesHandlerTests(t *testing.T, tests []seriesHandlerTest) {
	t.Helper()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockSeriesQuerier(t)
			tt.mockSetup(repo)

			app := setupSeriesApp(NewSeriesHandler(repo))
			req := httptest.NewRequest(http.MethodGet, tt.url, nil)
			resp, err := app.Test(req)

			assert.NoError(t, err)
			assert.Equal(t, tt.expectedCode, resp.StatusCode)

			if tt.mockAssert != nil {
				tt.mockAssert(repo)
			}

			repo.AssertExpectations(t)
		})
	}
}

func TestGetSeries(t *testing.T) {
	series := types.Series{Name: "Alien"}
	movies := []types.SeriesMovies{
		{
			Name:   "Alien Anthology",
			Movies: types.Movies{{Title: "Aliens"}},
		},
	}

	runSeriesHandlerTests(t, []seriesHandlerTest{
		{
			name: "returns series and movies",
			url:  "/series/test-1",
			mockSetup: func(m *mocks.MockSeriesQuerier) {
				m.On("GetSeriesByID", "1").Return(series, nil)
				m.On("GetSeriesMovies", "1", "user-123").Return(movies, nil)
			},
			expectedCode: http.StatusOK,
		},
		{
			name: "returns 500 for series error",
			url:  "/series/test-1",
			mockSetup: func(m *mocks.MockSeriesQuerier) {
				m.On("GetSeriesByID", "1").Return(series, fmt.Errorf("Error"))
			},
			mockAssert: func(m *mocks.MockSeriesQuerier) {
				m.AssertNotCalled(t, "GetSeriesMovies", "1", "user-123")
			},
			expectedCode: http.StatusInternalServerError,
		},
		{
			name: "returns 500 for series movies error",
			url:  "/series/test-1",
			mockSetup: func(m *mocks.MockSeriesQuerier) {
				m.On("GetSeriesByID", "1").Return(series, nil)
				m.On("GetSeriesMovies", "1", "user-123").Return(movies, fmt.Errorf("Error"))
			},
			expectedCode: http.StatusInternalServerError,
		},
	})
}

package handlers

import (
	"believer/movies/db/mocks"
	"believer/movies/types"
	"strconv"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
)

// The genre, language, production company and production country stats run
// their pickers back to the year of the user's first exact Watch
func TestCategoryStatsYearPickers(t *testing.T) {
	want := []string{"All"}

	for year := time.Now().Year(); year >= 2009; year-- {
		want = append(want, strconv.Itoa(year))
	}

	items := []types.ListItem{}

	tests := []struct {
		path    string
		handler func(t *testing.T) fiber.Handler
	}{
		{"/genre/stats", func(t *testing.T) fiber.Handler {
			repo := mocks.NewMockGenreQuerier(t)
			repo.On("GetGenreStats", "user-123", "All").Return(items, nil)
			repo.On("FirstWatchYear", "user-123").Return(2009, nil)
			return NewGenreHandler(repo).GetGenreStats
		}},
		{"/language/stats", func(t *testing.T) fiber.Handler {
			repo := mocks.NewMockLanguageQuerier(t)
			repo.On("GetLanguageStats", "user-123", "All").Return(items, nil)
			repo.On("FirstWatchYear", "user-123").Return(2009, nil)
			return NewLanguageHandler(repo).GetLanguageStats
		}},
		{"/production-company/stats", func(t *testing.T) fiber.Handler {
			repo := mocks.NewMockProductionCompanyQuerier(t)
			repo.On("GetProductionCompanyStats", "user-123", "All").Return(items, nil)
			repo.On("FirstWatchYear", "user-123").Return(2009, nil)
			return NewProductionCompanyHandler(repo).GetProductionCompanyStats
		}},
		{"/production-country/stats", func(t *testing.T) fiber.Handler {
			repo := mocks.NewMockProductionCountryQuerier(t)
			repo.On("GetProductionCountryStats", "user-123", "All").Return(items, nil)
			repo.On("FirstWatchYear", "user-123").Return(2009, nil)
			return NewProductionCountryHandler(repo).GetProductionCountryStats
		}},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			app := fiber.New()
			app.Use(func(c *fiber.Ctx) error {
				c.Locals("UserId", "user-123")
				return c.Next()
			})
			app.Get(tt.path, tt.handler(t))

			assert.Equal(t, want, yearOptions(t, app, tt.path))
		})
	}
}

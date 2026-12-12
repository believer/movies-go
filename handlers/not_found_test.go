package handlers

import (
	"believer/movies/db"
	"believer/movies/db/mocks"
	"believer/movies/types"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/gofiber/fiber/v2"
	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A page for something that doesn't exist answers 404 with the Not found
// page. Each handler's mock expects only the lookup, so a handler that goes
// on to query more fails the test.
func TestMissingPagesAnswerNotFound(t *testing.T) {
	tests := []struct {
		name    string
		route   string
		path    string
		handler func(t *testing.T) fiber.Handler
	}{
		{
			name:  "genre",
			route: "/genre/:id",
			path:  "/genre/drama-999",
			handler: func(t *testing.T) fiber.Handler {
				repo := mocks.NewMockGenreQuerier(t)
				repo.On("GetGenreName", "999").Return(db.TableName{}, sql.ErrNoRows)
				return NewGenreHandler(repo).GetGenre
			},
		},
		{
			name:  "language",
			route: "/language/:id",
			path:  "/language/french-999",
			handler: func(t *testing.T) fiber.Handler {
				repo := mocks.NewMockLanguageQuerier(t)
				repo.On("GetLanguageName", "999").Return(db.TableName{}, sql.ErrNoRows)
				return NewLanguageHandler(repo).GetLanguage
			},
		},
		{
			name:  "production country",
			route: "/production-country/:id",
			path:  "/production-country/france-999",
			handler: func(t *testing.T) fiber.Handler {
				repo := mocks.NewMockProductionCountryQuerier(t)
				repo.On("GetProductionCountryName", "999").Return(db.TableName{}, sql.ErrNoRows)
				return NewProductionCountryHandler(repo).GetProductionCountry
			},
		},
		{
			name:  "production company",
			route: "/production-company/:id",
			path:  "/production-company/syncopy-999",
			handler: func(t *testing.T) fiber.Handler {
				repo := mocks.NewMockProductionCompanyQuerier(t)
				repo.On("GetProductionCompanyName", "999").Return(db.TableName{}, sql.ErrNoRows)
				return NewProductionCompanyHandler(repo).GetProductionCompany
			},
		},
		{
			name:  "series",
			route: "/series/:id",
			path:  "/series/alien-999",
			handler: func(t *testing.T) fiber.Handler {
				repo := mocks.NewMockSeriesQuerier(t)
				repo.On("GetSeriesByID", "999").Return(types.Series{}, sql.ErrNoRows)
				return NewSeriesHandler(repo).GetSeries
			},
		},
		{
			name:  "person",
			route: "/person/:id",
			path:  "/person/christopher-nolan-999",
			handler: func(t *testing.T) fiber.Handler {
				repo := mocks.NewMockPersonQuerier(t)
				repo.On("GetPersonByID", "999", "user-123").Return(types.Person{}, sql.ErrNoRows)
				return NewPersonHandler(repo).GetPersonByID
			},
		},
		{
			name:  "movie",
			route: "/movie/:id",
			path:  "/movie/heat-999",
			handler: func(t *testing.T) fiber.Handler {
				repo := mocks.NewMockMovieQuerier(t)
				repo.On("GetByID", "999", "user-123").Return(types.Movie{}, sql.ErrNoRows)
				return NewMovieHandler(repo, nil).GetMovieByID
			},
		},
		{
			name:  "movie with an ID out of the integer range",
			route: "/movie/:id",
			path:  "/movie/heat-99999999999",
			handler: func(t *testing.T) fiber.Handler {
				repo := mocks.NewMockMovieQuerier(t)
				repo.On("GetByID", "99999999999", "user-123").Return(types.Movie{}, &pq.Error{
					Message: `value "99999999999" is out of range for type integer`,
				})
				return NewMovieHandler(repo, nil).GetMovieByID
			},
		},
		{
			name:  "list",
			route: "/list/:id",
			path:  "/list/top-250-999",
			handler: func(t *testing.T) fiber.Handler {
				repo := mocks.NewMockListQuerier(t)
				repo.On("GetList", "999").Return(types.List{}, sql.ErrNoRows)
				return NewListHandler(repo).GetListById
			},
		},
		{
			// Another user's Friend, or one not linked both ways
			name:  "friend profile",
			route: "/friend/:id",
			path:  "/friend/robin-999",
			handler: func(t *testing.T) fiber.Handler {
				repo := mocks.NewMockProfileQuerier(t)
				repo.On("GetProfile", 999, "user-123").Return(types.Profile{}, sql.ErrNoRows)
				return NewProfileHandler(repo).GetProfile
			},
		},
		{
			name:  "friend profile with an ID that isn't a number",
			route: "/friend/:id",
			path:  "/friend/robin",
			handler: func(t *testing.T) fiber.Handler {
				return NewProfileHandler(mocks.NewMockProfileQuerier(t)).GetProfile
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := fiber.New()
			app.Use(func(c *fiber.Ctx) error {
				c.Locals("UserId", "user-123")
				return c.Next()
			})
			app.Get(tt.route, tt.handler(t))

			resp, err := app.Test(httptest.NewRequest(http.MethodGet, tt.path, nil))
			require.NoError(t, err)
			assert.Equal(t, http.StatusNotFound, resp.StatusCode)

			doc, err := goquery.NewDocumentFromReader(resp.Body)
			require.NoError(t, err)
			assert.Equal(t, "Not found", strings.TrimSpace(doc.Find("h1").Text()))
		})
	}
}

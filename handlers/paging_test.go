package handlers

import (
	"believer/movies/db"
	"believer/movies/db/mocks"
	"believer/movies/types"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNextPage(t *testing.T) {
	next := func(query string, rows int) string {
		var url string

		app := fiber.New()
		app.Get("/", func(c *fiber.Ctx) error {
			url = nextPage(NewRequest(c), "/genre/1", rows)
			return nil
		})

		_, err := app.Test(httptest.NewRequest(http.MethodGet, "/"+query, nil))
		require.NoError(t, err)

		return url
	}

	assert.Equal(t, "/genre/1?page=2", next("", pageSize))
	assert.Equal(t, "/genre/1?page=4", next("?page=3", pageSize))
	assert.Equal(t, "", next("", pageSize-1))
	assert.Equal(t, "", next("", 0))
}

// A paged list asks for its next page after a full page only, and a page
// past the last one is empty, so infinite scroll appends nothing to the list
func TestPagedLists(t *testing.T) {
	movies := func(n int) types.Movies {
		out := make(types.Movies, n)

		for i := range out {
			out[i] = types.Movie{ID: i + 1, Title: fmt.Sprintf("Movie %d", i+1)}
		}

		return out
	}

	lists := []struct {
		name    string
		route   string
		path    string
		next    string // the path the list's next page is built on
		handler func(t *testing.T, offset int, rows int) fiber.Handler
	}{
		{"genre", "/genre/:id", "/genre/drama-1", "/genre/1", func(t *testing.T, offset int, rows int) fiber.Handler {
			repo := mocks.NewMockGenreQuerier(t)
			repo.On("GetGenreName", "1").Return(db.TableName{Name: "Drama"}, nil)
			repo.On("GetGenreMovies", "1", "user-123", offset).Return(movies(rows), nil)
			return NewGenreHandler(repo).GetGenre
		}},
		{"language", "/language/:id", "/language/french-1", "/language/1", func(t *testing.T, offset int, rows int) fiber.Handler {
			repo := mocks.NewMockLanguageQuerier(t)
			repo.On("GetLanguageName", "1").Return(db.TableName{Name: "Français"}, nil)
			repo.On("GetLanguageMovies", "1", "user-123", offset).Return(movies(rows), nil)
			return NewLanguageHandler(repo).GetLanguage
		}},
		{"production country", "/production-country/:id", "/production-country/france-1", "/production-country/1", func(t *testing.T, offset int, rows int) fiber.Handler {
			repo := mocks.NewMockProductionCountryQuerier(t)
			repo.On("GetProductionCountryName", "1").Return(db.TableName{Name: "France"}, nil)
			repo.On("GetProductionCountryMovies", "1", "user-123", offset).Return(movies(rows), nil)
			return NewProductionCountryHandler(repo).GetProductionCountry
		}},
		{"production company", "/production-company/:id", "/production-company/syncopy-1", "/production-company/1", func(t *testing.T, offset int, rows int) fiber.Handler {
			repo := mocks.NewMockProductionCompanyQuerier(t)
			repo.On("GetProductionCompanyName", "1").Return(db.TableName{Name: "Syncopy"}, nil)
			repo.On("GetProductionCompanyMovies", "1", "user-123", offset).Return(movies(rows), nil)
			repo.On("GetCompanyOwners", "1").Return([]types.CompanyOwner{}, nil)
			return NewProductionCompanyHandler(repo).GetProductionCompany
		}},
		{"production companies", "/production-company", "/production-company", "/production-company", func(t *testing.T, offset int, rows int) fiber.Handler {
			companies := make([]db.ProductionCompany, rows)

			for i := range companies {
				companies[i] = db.ProductionCompany{ID: fmt.Sprint(i + 1), Name: fmt.Sprintf("Company %d", i+1)}
			}

			repo := mocks.NewMockProductionCompanyQuerier(t)
			repo.On("ListProductionCompanies", offset/pageSize+1).Return(companies, nil)
			return NewProductionCompanyHandler(repo).ListProductionCompanies
		}},
		{"year", "/year/:year", "/year/2010", "/year/2010", func(t *testing.T, offset int, rows int) fiber.Handler {
			repo := mocks.NewMockYearsQuerier(t)
			repo.On("GetMoviesByYear", "user-123", "2010", offset).Return(movies(rows), nil)
			return NewYearsHandler(repo).GetMoviesByYear
		}},
		{"rating", "/rating/:rating", "/rating/8", "/rating/8", func(t *testing.T, offset int, rows int) fiber.Handler {
			repo := mocks.NewMockRatingsQuerier(t)
			repo.On("GetMoviesByRating", "user-123", 8, offset).Return(movies(rows), nil)
			return NewRatingsHandler(repo).GetMoviesByRating
		}},
		{"Wilhelm scream", "/stats/wilhelm-scream", "/stats/wilhelm-scream", "/stats/wilhelm-scream", func(t *testing.T, offset int, rows int) fiber.Handler {
			repo := mocks.NewMockStatsQuerier(t)
			repo.On("GetWilhelmMovies", "user-123", offset).Return(movies(rows), nil)
			return NewStatsHandler(repo).GetWilhelmScream
		}},
	}

	get := func(t *testing.T, route string, handler fiber.Handler, path string) string {
		t.Helper()

		app := fiber.New()
		app.Use(func(c *fiber.Ctx) error {
			c.Locals("UserId", "user-123")
			return c.Next()
		})
		app.Get(route, handler)

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)

		return string(body)
	}

	// sentinel returns the URL the list loads its next page from, "" for none
	sentinel := func(t *testing.T, body string) string {
		t.Helper()

		doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
		require.NoError(t, err)

		return doc.Find("li[hx-get]").AttrOr("hx-get", "")
	}

	for _, l := range lists {
		t.Run(l.name, func(t *testing.T) {
			t.Run("a full page loads the next", func(t *testing.T) {
				body := get(t, l.route, l.handler(t, pageSize, pageSize), l.path+"?page=2")

				assert.Equal(t, l.next+"?page=3", sentinel(t, body))
			})

			t.Run("a short page is the last", func(t *testing.T) {
				body := get(t, l.route, l.handler(t, 0, pageSize-1), l.path)

				assert.Equal(t, "", sentinel(t, body))
				assert.Contains(t, body, "<li")
			})

			t.Run("a page past the last appends nothing", func(t *testing.T) {
				body := get(t, l.route, l.handler(t, pageSize, 0), l.path+"?page=2")

				assert.NotContains(t, body, "<li")
			})
		})
	}
}

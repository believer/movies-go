package handlers

import (
	"believer/movies/db/mocks"
	"believer/movies/services/intake"
	"believer/movies/services/tmdb"
	"believer/movies/types"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupAdminApp signs in as user 1 when the request has a token cookie. The
// routes sit behind RequireAdmin, as in the router.
func setupAdminApp(h *AdminHandler) *fiber.App {
	app := fiber.New()

	app.Use(func(c *fiber.Ctx) error {
		c.Locals("UserId", "1")
		c.Locals("IsAuthenticated", c.Cookies("token") != "")
		return c.Next()
	})

	admin := app.Group("/admin", h.RequireAdmin)
	admin.Get("/", h.GetAdmin)
	admin.Get("/movies", h.SearchMovies)
	admin.Post("/movie/:id/refresh", h.RefreshMovie)
	admin.Post("/stale/refresh", h.RefreshStaleMovies)

	return app
}

func adminRequest(t *testing.T, app *fiber.App, method string, path string) (*http.Response, string) {
	t.Helper()

	req := httptest.NewRequest(method, path, nil)
	req.AddCookie(&http.Cookie{Name: "token", Value: "active"})

	resp, err := app.Test(req)
	require.NoError(t, err)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return resp, string(body)
}

func TestRequireAdmin(t *testing.T) {
	t.Run("turns away a visitor", func(t *testing.T) {
		app := setupAdminApp(NewAdminHandler(mocks.NewMockAdminQuerier(t), nil))

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/admin", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("turns away a user who isn't an admin", func(t *testing.T) {
		repo := mocks.NewMockAdminQuerier(t)
		repo.On("IsAdmin", "1").Return(false, nil)

		resp, _ := adminRequest(t, setupAdminApp(NewAdminHandler(repo, nil)), http.MethodGet, "/admin")
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("lets an admin through", func(t *testing.T) {
		repo := mocks.NewMockAdminQuerier(t)
		repo.On("IsAdmin", "1").Return(true, nil)
		repo.On("GetStaleWatchlistMovies").Return(types.Movies{{ID: 7, Title: "Spider-Man: Brand New Day"}}, nil)

		resp, body := adminRequest(t, setupAdminApp(NewAdminHandler(repo, nil)), http.MethodGet, "/admin")
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, body, "Spider-Man: Brand New Day")
	})
}

func TestAdminSearchMovies(t *testing.T) {
	repo := mocks.NewMockAdminQuerier(t)
	repo.On("IsAdmin", "1").Return(true, nil)
	repo.On("SearchMovies", "spider").Return(types.Movies{{ID: 7, Title: "Spider-Man: Brand New Day"}}, nil)

	resp, body := adminRequest(t, setupAdminApp(NewAdminHandler(repo, nil)), http.MethodGet, "/admin/movies?search=spider")
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, body, "Spider-Man: Brand New Day")
	assert.Contains(t, body, `/admin/movie/7/refresh`)
}

func TestAdminRefreshMovie(t *testing.T) {
	t.Run("refreshes the movie from TMDB", func(t *testing.T) {
		movies := setupIntake(t)
		movies.tmdb.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161")

		id, err := movies.intake.EnsureMovie(intake.ByExternalID("tt0111161"), intake.MovieOptions{})
		require.NoError(t, err)

		updated := shawshank
		updated.Title = "The Shawshank Redemption (1994)"
		movies.tmdb.Add(updated, tmdb.MovieCreditsResponse{}, "tt0111161")

		repo := mocks.NewMockAdminQuerier(t)
		repo.On("IsAdmin", "1").Return(true, nil)

		resp, _ := adminRequest(t, setupAdminApp(NewAdminHandler(repo, movies.intake)), http.MethodPost, "/admin/movie/"+strconv.Itoa(id)+"/refresh")
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var title string
		require.NoError(t, movies.db.Get(&title, `SELECT title FROM movie WHERE id = $1`, id))
		assert.Equal(t, "The Shawshank Redemption (1994)", title)
	})

	t.Run("answers 404 for an unknown movie", func(t *testing.T) {
		movies := setupIntake(t)

		repo := mocks.NewMockAdminQuerier(t)
		repo.On("IsAdmin", "1").Return(true, nil)

		resp, _ := adminRequest(t, setupAdminApp(NewAdminHandler(repo, movies.intake)), http.MethodPost, "/admin/movie/999/refresh")
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestAdminRefreshStaleMovies(t *testing.T) {
	movies := setupIntake(t)
	movies.tmdb.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161")

	id, err := movies.intake.EnsureMovie(intake.ByExternalID("tt0111161"), intake.MovieOptions{})
	require.NoError(t, err)

	// TMDB doesn't know this one, so its refresh fails
	var goneID int
	require.NoError(t, movies.db.Get(&goneID, `INSERT INTO movie (title, imdb_id) VALUES ('Gone from TMDB', 'tt0000001') RETURNING id`))

	updated := shawshank
	updated.Title = "The Shawshank Redemption (1994)"
	movies.tmdb.Add(updated, tmdb.MovieCreditsResponse{}, "tt0111161")

	repo := mocks.NewMockAdminQuerier(t)
	repo.On("IsAdmin", "1").Return(true, nil)
	// The failing movie goes first, so the refresh has to carry on past it
	repo.On("GetStaleWatchlistMovies").Return(types.Movies{{ID: goneID, Title: "Gone from TMDB"}, {ID: id, Title: "The Shawshank Redemption"}}, nil).Once()
	repo.On("GetStaleWatchlistMovies").Return(types.Movies{{ID: goneID, Title: "Gone from TMDB"}}, nil).Once()

	resp, body := adminRequest(t, setupAdminApp(NewAdminHandler(repo, movies.intake)), http.MethodPost, "/admin/stale/refresh")
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var title string
	require.NoError(t, movies.db.Get(&title, `SELECT title FROM movie WHERE id = $1`, id))
	assert.Equal(t, "The Shawshank Redemption (1994)", title)

	// The list is read again after the refresh
	assert.Contains(t, body, "Gone from TMDB")
	assert.NotContains(t, body, "Shawshank")
}

// A refresh of an ID that can't be a movie's answers 404 before it reaches
// TMDB: the handlers have no Movie intake, so one that tried would panic
func TestAdminBadIDs(t *testing.T) {
	for _, path := range []string{"/admin/movie/foo/refresh", "/admin/movie/2147483648/refresh"} {
		t.Run("POST "+path, func(t *testing.T) {
			repo := mocks.NewMockAdminQuerier(t)
			repo.On("IsAdmin", "1").Return(true, nil)

			resp, _ := adminRequest(t, setupAdminApp(NewAdminHandler(repo, nil)), http.MethodPost, path)

			assert.Equal(t, http.StatusNotFound, resp.StatusCode)
		})
	}

	for _, path := range []string{"/movie/foo", "/movie/2147483648"} {
		t.Run("PATCH "+path, func(t *testing.T) {
			repo := mocks.NewMockAdminQuerier(t)
			repo.On("IsAdmin", "1").Return(true, nil)

			admin := NewAdminHandler(repo, nil)
			app := setupAdminApp(admin)
			app.Patch("/movie/:id", admin.RequireAdmin, NewMovieHandler(mocks.NewMockMovieQuerier(t), nil, nil).UpdateMovieByID)

			resp, _ := adminRequest(t, app, http.MethodPatch, path)

			assert.Equal(t, http.StatusNotFound, resp.StatusCode)
		})
	}
}

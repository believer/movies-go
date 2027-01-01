package handlers

import (
	"believer/movies/db"
	"believer/movies/db/mocks"
	"believer/movies/services/intake"
	"believer/movies/services/tmdb"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var shawshank = tmdb.MovieDetailsResponse{ImdbId: "tt0111161", TmdbId: 278, Title: "The Shawshank Redemption"}

// setupIntakeMovieApp signs in as user 1, a real user in the test database.
func setupIntakeMovieApp(h *MovieHandler) *fiber.App {
	app := fiber.New()

	app.Use(func(c *fiber.Ctx) error {
		c.Locals("UserId", "1")
		c.Locals("IsAuthenticated", true)
		return c.Next()
	})

	app.Post("/movie/new", h.PostMovieNew)
	app.Post("/movie/:id/seen", h.CreateSeenMovie)
	app.Post("/hooks/playback", h.PlaybackProgress)

	return app
}

func postForm(t *testing.T, app *fiber.App, path string, form url.Values) *http.Response {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := app.Test(req)
	require.NoError(t, err)

	return resp
}

func postJSON(t *testing.T, app *fiber.App, path string, body string) *http.Response {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	require.NoError(t, err)

	return resp
}

func TestPostMovieNew(t *testing.T) {
	t.Run("logs a watch of a new movie", func(t *testing.T) {
		movies := setupIntake(t)
		movies.seedUser(t, 1)
		movies.tmdb.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161")

		app := setupIntakeMovieApp(NewMovieHandler(mocks.NewMockMovieQuerier(t), db.NewAdminRepository(movies.db), movies.intake))

		resp := postForm(t, app, "/movie/new", url.Values{
			"imdb_id":    {"https://www.imdb.com/title/tt0111161/"},
			"watched_at": {"2026-10-20"},
			"rating":     {"10"},
		})

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "/movie/1", resp.Header.Get("HX-Redirect"))
		assert.Equal(t, 1, movies.count(t, `SELECT count(*) FROM seen WHERE movie_id = 1 AND user_id = 1`))
		assert.Equal(t, 1, movies.count(t, `SELECT count(*) FROM rating WHERE movie_id = 1 AND rating = 10`))
	})

	// The form names the time zone it's in. 20:00 in New York is midnight in
	// UTC, a day later.
	t.Run("logs the watch at the time typed, in the form's time zone", func(t *testing.T) {
		movies := setupIntake(t)
		movies.seedUser(t, 1)
		movies.tmdb.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161")

		app := setupIntakeMovieApp(NewMovieHandler(mocks.NewMockMovieQuerier(t), db.NewAdminRepository(movies.db), movies.intake))

		resp := postForm(t, app, "/movie/new", url.Values{
			"imdb_id":    {"tt0111161"},
			"watched_at": {"2018-06-01T20:00"},
			"time_zone":  {"America/New_York"},
		})

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, 1, movies.count(t, `SELECT count(*) FROM seen WHERE movie_id = 1 AND user_id = 1 AND date = '2018-06-02 00:00'`))
	})

	t.Run("logs a watch with new Friends", func(t *testing.T) {
		movies := setupIntake(t)
		movies.seedUser(t, 1)
		movies.tmdb.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161")

		app := setupIntakeMovieApp(NewMovieHandler(mocks.NewMockMovieQuerier(t), db.NewAdminRepository(movies.db), movies.intake))

		resp := postForm(t, app, "/movie/new", url.Values{
			"imdb_id":     {"tt0111161"},
			"new_friends": {"Robin, Alex, robin"},
		})

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, 2, movies.count(t, `SELECT count(*) FROM friend WHERE user_id = 1`))
		assert.Equal(t, 2, movies.count(t, `SELECT count(*) FROM seen_with`))
	})

	t.Run("answers the suggestion it logs", func(t *testing.T) {
		movies := setupIntake(t)
		movies.seedUser(t, 1)
		movies.seedUser(t, 2)
		movies.tmdb.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161")

		// User 2's Watch, suggested to user 1
		var movieID, seenID, suggestionID int
		require.NoError(t, movies.db.Get(&movieID, `INSERT INTO movie (title, imdb_id) VALUES ('The Shawshank Redemption', 'tt0111161') RETURNING id`))
		require.NoError(t, movies.db.Get(&seenID, `INSERT INTO seen (user_id, movie_id, date) VALUES (2, $1, '2020-01-01') RETURNING id`, movieID))
		require.NoError(t, movies.db.Get(&suggestionID, `INSERT INTO watch_suggestion (seen_id, user_id) VALUES ($1, 1) RETURNING id`, seenID))

		app := setupIntakeMovieApp(NewMovieHandler(mocks.NewMockMovieQuerier(t), db.NewAdminRepository(movies.db), movies.intake))

		resp := postForm(t, app, "/movie/new", url.Values{
			"imdb_id":    {"tt0111161"},
			"suggestion": {strconv.Itoa(suggestionID)},
		})

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, 1, movies.count(t, `SELECT count(*) FROM watch_suggestion WHERE answered_at IS NOT NULL`))
	})

	t.Run("logs a watch without a Rating when the rating is empty", func(t *testing.T) {
		movies := setupIntake(t)
		movies.seedUser(t, 1)
		movies.tmdb.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161")

		app := setupIntakeMovieApp(NewMovieHandler(mocks.NewMockMovieQuerier(t), nil, movies.intake))

		resp := postForm(t, app, "/movie/new", url.Values{"imdb_id": {"tt0111161"}, "rating": {""}})

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, 1, movies.count(t, `SELECT count(*) FROM seen`))
		assert.Equal(t, 0, movies.count(t, `SELECT count(*) FROM rating`))
	})

	t.Run("logs a watch without a Review when the review is blank", func(t *testing.T) {
		movies := setupIntake(t)
		movies.seedUser(t, 1)
		movies.tmdb.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161")

		app := setupIntakeMovieApp(NewMovieHandler(mocks.NewMockMovieQuerier(t), nil, movies.intake))

		resp := postForm(t, app, "/movie/new", url.Values{"imdb_id": {"tt0111161"}, "review": {" \n "}})

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, 1, movies.count(t, `SELECT count(*) FROM seen`))
		assert.Equal(t, 0, movies.count(t, `SELECT count(*) FROM review`))
	})

	t.Run("answers an unusable IMDb ID without the parser's error text", func(t *testing.T) {
		movies := setupIntake(t)
		movies.seedUser(t, 1)

		app := setupIntakeMovieApp(NewMovieHandler(mocks.NewMockMovieQuerier(t), nil, movies.intake))

		resp := postForm(t, app, "/movie/new", url.Values{"imdb_id": {"http://[::1"}})
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)

		assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		assert.Equal(t, "#error", resp.Header.Get("HX-Retarget"))
		assert.Equal(t, "Enter an IMDb or TMDB ID", string(body))
	})

	t.Run("says a movie TMDB doesn't know wasn't found", func(t *testing.T) {
		movies := setupIntake(t)
		movies.seedUser(t, 1)

		app := setupIntakeMovieApp(NewMovieHandler(mocks.NewMockMovieQuerier(t), nil, movies.intake))

		resp := postForm(t, app, "/movie/new", url.Values{"imdb_id": {"tt9999999"}})
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)

		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
		assert.Equal(t, "#error", resp.Header.Get("HX-Retarget"))
		assert.Equal(t, "We couldn't find that movie", html.UnescapeString(string(body)))
	})

	for _, rating := range []string{"0", "11", "abc"} {
		t.Run("rejects a rating of "+rating+" without logging the watch", func(t *testing.T) {
			movies := setupIntake(t)
			movies.seedUser(t, 1)
			movies.tmdb.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161")

			app := setupIntakeMovieApp(NewMovieHandler(mocks.NewMockMovieQuerier(t), nil, movies.intake))

			resp := postForm(t, app, "/movie/new", url.Values{"imdb_id": {"tt0111161"}, "rating": {rating}})

			assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
			assert.Equal(t, "#error", resp.Header.Get("HX-Retarget"))
			assert.Equal(t, 0, movies.count(t, `SELECT count(*) FROM seen`))
		})
	}

	t.Run("adds to watchlist without a watch or rating", func(t *testing.T) {
		movies := setupIntake(t)
		movies.seedUser(t, 1)
		movies.tmdb.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161")

		app := setupIntakeMovieApp(NewMovieHandler(mocks.NewMockMovieQuerier(t), db.NewAdminRepository(movies.db), movies.intake))
		form := url.Values{"imdb_id": {"tt0111161"}, "watchlist": {"true"}, "rating": {"8"}}

		resp := postForm(t, app, "/movie/new", form)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, 1, movies.count(t, `SELECT count(*) FROM watchlist WHERE movie_id = 1`))
		assert.Equal(t, 0, movies.count(t, `SELECT count(*) FROM seen`))
		assert.Equal(t, 0, movies.count(t, `SELECT count(*) FROM rating`))

		resp = postForm(t, app, "/movie/new", form)
		assert.Equal(t, "#error", resp.Header.Get("HX-Retarget"))
	})

	seriesForm := url.Values{
		"imdb_id":          {"tt0111161"},
		"series":           {"Star Wars"},
		"number_in_series": {"1"},
		"wilhelm_scream":   {"true"},
	}

	t.Run("logs a non-admin's watch without the series or Wilhelm scream", func(t *testing.T) {
		movies := setupIntake(t)
		movies.seedUser(t, 1)
		movies.tmdb.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161")

		app := setupIntakeMovieApp(NewMovieHandler(mocks.NewMockMovieQuerier(t), db.NewAdminRepository(movies.db), movies.intake))

		resp := postForm(t, app, "/movie/new", seriesForm)

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, 1, movies.count(t, `SELECT count(*) FROM seen WHERE movie_id = 1 AND user_id = 1`))
		assert.Equal(t, 0, movies.count(t, `SELECT count(*) FROM series`))
		assert.Equal(t, 0, movies.count(t, `SELECT count(*) FROM movie_series`))
		assert.Equal(t, 0, movies.count(t, `SELECT count(*) FROM movie WHERE wilhelm`))
	})

	t.Run("doesn't add a non-admin's watch to an existing series", func(t *testing.T) {
		movies := setupIntake(t)
		movies.seedUser(t, 1)
		movies.tmdb.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161")

		var seriesID int
		require.NoError(t, movies.db.Get(&seriesID, `INSERT INTO series (name) VALUES ('Star Wars') RETURNING id`))

		app := setupIntakeMovieApp(NewMovieHandler(mocks.NewMockMovieQuerier(t), db.NewAdminRepository(movies.db), movies.intake))

		resp := postForm(t, app, "/movie/new", url.Values{
			"imdb_id":          {"tt0111161"},
			"series":           {strconv.Itoa(seriesID)},
			"number_in_series": {"4"},
		})

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, 1, movies.count(t, `SELECT count(*) FROM seen WHERE movie_id = 1 AND user_id = 1`))
		assert.Equal(t, 0, movies.count(t, `SELECT count(*) FROM movie_series`))
	})

	t.Run("logs an admin's watch with the series and Wilhelm scream", func(t *testing.T) {
		movies := setupIntake(t)
		movies.seedUser(t, 1)
		_, err := movies.db.Exec(`UPDATE "user" SET role = 'admin' WHERE id = 1`)
		require.NoError(t, err)
		movies.tmdb.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161")

		app := setupIntakeMovieApp(NewMovieHandler(mocks.NewMockMovieQuerier(t), db.NewAdminRepository(movies.db), movies.intake))

		resp := postForm(t, app, "/movie/new", seriesForm)

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, 1, movies.count(t, `SELECT count(*) FROM seen WHERE movie_id = 1 AND user_id = 1`))
		assert.Equal(t, 1, movies.count(t, `SELECT count(*) FROM movie_series ms JOIN series s ON s.id = ms.series_id WHERE ms.movie_id = 1 AND s.name = 'Star Wars'`))
		assert.Equal(t, 1, movies.count(t, `SELECT count(*) FROM movie WHERE id = 1 AND wilhelm`))
	})

	t.Run("dry run only adds the movie", func(t *testing.T) {
		movies := setupIntake(t)
		movies.seedUser(t, 1)
		movies.tmdb.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161")

		app := setupIntakeMovieApp(NewMovieHandler(mocks.NewMockMovieQuerier(t), db.NewAdminRepository(movies.db), movies.intake))

		resp := postForm(t, app, "/movie/new", url.Values{"imdb_id": {"tt0111161"}, "dry_run": {"true"}, "review": {"Hope"}})

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, 1, movies.count(t, `SELECT count(*) FROM movie`))
		assert.Equal(t, 0, movies.count(t, `SELECT count(*) FROM seen`))
		assert.Equal(t, 0, movies.count(t, `SELECT count(*) FROM review`))
	})
}

func TestCreateSeenMovie(t *testing.T) {
	t.Run("logs another watch and clears the watchlist", func(t *testing.T) {
		movies := setupIntake(t)
		movies.seedUser(t, 1)
		movies.tmdb.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161")

		id, err := movies.intake.AddToWatchlist("1", intake.ByExternalID("tt0111161"), intake.MovieOptions{})
		require.NoError(t, err)

		app := setupIntakeMovieApp(NewMovieHandler(mocks.NewMockMovieQuerier(t), db.NewAdminRepository(movies.db), movies.intake))

		resp := postForm(t, app, "/movie/1/seen", url.Values{})

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "/movie/1", resp.Header.Get("HX-Redirect"))
		assert.Equal(t, 1, movies.count(t, `SELECT count(*) FROM seen WHERE movie_id = $1`, id))
		assert.Equal(t, 0, movies.count(t, `SELECT count(*) FROM watchlist`))
	})
}

func TestPlaybackProgress(t *testing.T) {
	t.Run("logs a watch when playback completes", func(t *testing.T) {
		movies := setupIntake(t)
		movies.seedUser(t, 1)
		movies.tmdb.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161")

		app := setupIntakeMovieApp(NewMovieHandler(mocks.NewMockMovieQuerier(t), db.NewAdminRepository(movies.db), movies.intake))

		resp := postForm(t, app, "/hooks/playback", url.Values{"imdb_id": {"tt0111161"}, "completed": {"true"}})

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, 1, movies.count(t, `SELECT count(*) FROM seen WHERE user_id = 1`))
	})

	t.Run("updates now playing without fetching an existing movie", func(t *testing.T) {
		movies := setupIntake(t)
		movies.seedUser(t, 1)
		movies.tmdb.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161")

		id, err := movies.intake.EnsureMovie(intake.ByExternalID("tt0111161"), intake.MovieOptions{})
		require.NoError(t, err)

		repo := mocks.NewMockMovieQuerier(t)
		repo.On("UpdateNowPlaying", id, 90.5, "1").Return(nil)

		app := setupIntakeMovieApp(NewMovieHandler(repo, nil, movies.intake))

		for range 3 {
			resp := postForm(t, app, "/hooks/playback", url.Values{"imdb_id": {"tt0111161"}, "position": {"1:30:30"}})
			assert.Equal(t, http.StatusOK, resp.StatusCode)
		}

		assert.Equal(t, []string{"tt0111161"}, movies.tmdb.Calls())
	})

	t.Run("logs a watch from a JSON payload when playback completes", func(t *testing.T) {
		movies := setupIntake(t)
		movies.seedUser(t, 1)
		movies.tmdb.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161")

		app := setupIntakeMovieApp(NewMovieHandler(mocks.NewMockMovieQuerier(t), db.NewAdminRepository(movies.db), movies.intake))

		resp := postJSON(t, app, "/hooks/playback", `{"imdb_id":"tt0111161","completed":true,"name":"The Shawshank Redemption"}`)

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, 1, movies.count(t, `SELECT count(*) FROM seen WHERE user_id = 1`))
	})

	t.Run("updates now playing from a JSON payload", func(t *testing.T) {
		movies := setupIntake(t)
		movies.seedUser(t, 1)
		movies.tmdb.Add(shawshank, tmdb.MovieCreditsResponse{}, "tt0111161")

		id, err := movies.intake.EnsureMovie(intake.ByExternalID("tt0111161"), intake.MovieOptions{})
		require.NoError(t, err)

		repo := mocks.NewMockMovieQuerier(t)
		repo.On("UpdateNowPlaying", id, 90.5, "1").Return(nil)

		app := setupIntakeMovieApp(NewMovieHandler(repo, nil, movies.intake))

		resp := postJSON(t, app, "/hooks/playback", `{"imdb_id":"tt0111161","completed":false,"position":"1:30:30","name":"The Shawshank Redemption"}`)

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, 0, movies.count(t, `SELECT count(*) FROM seen WHERE user_id = 1`))
	})
}

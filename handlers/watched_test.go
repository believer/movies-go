package handlers

import (
	"believer/movies/components/movie"
	"believer/movies/db/dbtest"
	"believer/movies/db/mocks"
	"believer/movies/types"
	"believer/movies/views"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// Deleting a Watch, or an in-progress watch, swaps in the Watched section a
// reload of the movie page would show
func TestWatchedAfterDelete(t *testing.T) {
	inception := types.Movie{ID: 456, Title: "Inception", ImdbId: "tt1375666", Runtime: 148}
	playing := inception
	playing.NowPlaying = true
	playing.Position = 30

	watched := func(t *testing.T, body io.Reader) string {
		t.Helper()

		doc, err := goquery.NewDocumentFromReader(body)
		require.NoError(t, err)

		section := doc.Find("section").FilterFunction(func(_ int, s *goquery.Selection) bool {
			return strings.HasPrefix(strings.TrimSpace(s.Find("h2").Text()), "Watched")
		})
		require.Equal(t, 1, section.Length())

		html, err := goquery.OuterHtml(section)
		require.NoError(t, err)

		return html
	}

	send := func(t *testing.T, repo *mocks.MockMovieQuerier, method string, path string) string {
		t.Helper()

		req := httptest.NewRequest(method, path, nil)
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})
		resp, err := setupMovieApp(NewMovieHandler(repo, nil)).Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		return watched(t, resp.Body)
	}

	// reload returns the Watched section of the movie page, with the
	// repository in its state after the delete
	reload := func(t *testing.T, m types.Movie, watchedAt []movie.WatchedAt, inWatchlist bool) string {
		t.Helper()

		repo := mocks.NewMockMovieQuerier(t)
		repo.On("GetByID", "456", "user-123").Return(m, nil)
		repo.On("GetReviewByMovieID", "456", "user-123").Return(types.Review{}, sql.ErrNoRows)
		repo.On("IsWatchlisted", "456", "user-123").Return(inWatchlist, nil)
		repo.On("RatingsByOthers", "456").Return(types.OthersStats{}, nil)
		repo.On("SeenByUser", "456", "user-123").Return(watchedAt, nil)
		repo.On("Cast", "456").Return([]views.CastDTO{}, false, nil)

		return send(t, repo, http.MethodGet, "/movie/inception-456")
	}

	// afterDelete mocks what a delete handler may read once it has deleted
	afterDelete := func(repo *mocks.MockMovieQuerier, m types.Movie, watchedAt []movie.WatchedAt, inWatchlist bool) {
		repo.On("GetByID", "456", "user-123").Return(m, nil).Maybe()
		repo.On("GetMovieTitleAndImdbID", "456").Return(m, nil).Maybe()
		repo.On("SeenByUser", "456", "user-123").Return(watchedAt, nil).Maybe()
		repo.On("IsWatchlisted", "456", "user-123").Return(inWatchlist, nil).Maybe()
	}

	t.Run("the last Watch of a movie that's playing and on the watchlist", func(t *testing.T) {
		// DeleteSeenMovie runs in a transaction, so it needs a real one
		tx, err := dbtest.Open(t).Beginx()
		require.NoError(t, err)

		repo := mocks.NewMockMovieQuerier(t)
		repo.On("Begin").Return(tx, nil)
		repo.On("DeleteSeenMovie", mock.Anything, "99", "user-123").Return(nil)
		afterDelete(repo, playing, nil, true)

		assert.Equal(t, reload(t, playing, nil, true), send(t, repo, http.MethodDelete, "/movie/456/seen/99"))
	})

	t.Run("an in-progress watch of a watched movie", func(t *testing.T) {
		watchedAt := []movie.WatchedAt{{ID: 1, Date: time.Date(2024, 1, 2, 20, 0, 0, 0, time.UTC)}}

		repo := mocks.NewMockMovieQuerier(t)
		repo.On("DeleteNowPlayingDirect", "user-123", 456).Return(nil)
		afterDelete(repo, inception, watchedAt, false)

		assert.Equal(t, reload(t, inception, watchedAt, false), send(t, repo, http.MethodDelete, "/movie/456/now-playing"))
	})
}

package handlers

import (
	"believer/movies/components/list"
	"believer/movies/components/movie"
	"believer/movies/db/dbtest"
	"believer/movies/db/mocks"
	"believer/movies/timezone"
	"believer/movies/types"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func setupMovieApp(h *MovieHandler) *fiber.App {
	app := fiber.New()

	app.Use(func(c *fiber.Ctx) error {
		c.Locals("UserId", "user-123")
		c.Locals("IsAuthenticated", c.Cookies("token") != "")
		c.Locals(timezone.Key, timezone.Parse(c.Cookies(timezone.Cookie)))
		return c.Next()
	})

	app.Get("/movie/imdb", h.GetByImdbId)
	app.Get("/movie/new", h.GetMovieNew)
	app.Get("/movie/search", h.HandleSearch)
	app.Get("/movie/:id", h.GetMovieByID)
	app.Get("/movie/:id/seen/others", h.GetMovieOthersSeenByID)
	app.Get("/movie/:id/watch-providers", h.WatchProviders)
	app.Delete("/movie/:id/now-playing", h.DeleteNowPlaying)
	app.Delete("/movie/:id/seen/:seenId", h.DeleteSeenMovie)
	app.Get("/movie/:id/seen/:seenId/edit", h.GetSeenMovie)
	app.Put("/movie/:id/seen/:seenId/edit", h.UpdateSeenMovie)

	return app
}

func TestGetMovieByID(t *testing.T) {
	t.Run("returns 200 with movie details", func(t *testing.T) {
		repo := mocks.NewMockMovieQuerier(t)

		mockMovie := types.Movie{
			ID:    456,
			Title: "Inception",
		}
		mockReview := types.Review{ID: 1, Content: "Good"}
		mockOthers := types.OthersStats{Seen: 2, AverageRating: 8.5}
		mockSeen := []movie.WatchedAt{{ID: 1}}
		mockCast := []types.JobCredits{{Job: "Director"}}

		repo.On("GetByID", "456", "user-123").Return(mockMovie, nil)
		repo.On("GetReviewByMovieID", "456", "user-123").Return(mockReview, nil)
		repo.On("IsWatchlisted", "456", "user-123").Return(false, nil)
		repo.On("RatingsByOthers", "456").Return(mockOthers, nil)
		repo.On("SeenByUser", "456", "user-123").Return(mockSeen, nil)
		repo.On("Cast", "456").Return(mockCast, false, nil)

		app := setupMovieApp(NewMovieHandler(repo, nil, nil))

		req := httptest.NewRequest(http.MethodGet, "/movie/inception-456", nil)
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})
		resp, err := app.Test(req)

		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})
}

func TestGetMovieOthersSeenByID(t *testing.T) {
	t.Run("returns 200", func(t *testing.T) {
		repo := mocks.NewMockMovieQuerier(t)
		mockOthers := types.OthersStats{Seen: 2, AverageRating: 8.5}
		repo.On("RatingsByOthers", "456").Return(mockOthers, nil)

		app := setupMovieApp(NewMovieHandler(repo, nil, nil))

		req := httptest.NewRequest(http.MethodGet, "/movie/inception-456/seen/others", nil)
		resp, err := app.Test(req)

		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})
}

func TestGetByImdbId(t *testing.T) {
	for _, tc := range []struct {
		name   string
		query  string
		wantID string
	}{
		{"the form's parameter name", "imdb_id=tt1375666", "tt1375666"},
		{"a TMDB ID", "imdb_id=27205", "27205"},
		{"a pasted IMDb URL", "imdb_id=https%3A%2F%2Fwww.imdb.com%2Ftitle%2Ftt1375666%2F", "tt1375666"},
	} {
		t.Run("returns existing movie by "+tc.name, func(t *testing.T) {
			repo := mocks.NewMockMovieQuerier(t)
			mockMovie := types.Movie{ID: 456, Title: "Inception"}
			repo.On("GetMovieByImdbID", tc.wantID).Return(mockMovie, nil)

			app := setupMovieApp(NewMovieHandler(repo, nil, nil))

			req := httptest.NewRequest(http.MethodGet, "/movie/imdb?"+tc.query, nil)
			resp, err := app.Test(req)

			require.NoError(t, err)
			assert.Equal(t, http.StatusOK, resp.StatusCode)
			doc, err := goquery.NewDocumentFromReader(resp.Body)
			require.NoError(t, err)
			assert.Equal(t, "add a new watch", strings.TrimSpace(doc.Find(`button[hx-post="/movie/456/seen"]`).Text()))
		})
	}

	t.Run("answers nothing for an invalid ID", func(t *testing.T) {
		repo := mocks.NewMockMovieQuerier(t)
		app := setupMovieApp(NewMovieHandler(repo, nil, nil))

		req := httptest.NewRequest(http.MethodGet, "/movie/imdb?imdb_id=nope", nil)
		resp, err := app.Test(req)

		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Empty(t, body)
	})
}

func TestDeleteNowPlaying(t *testing.T) {
	t.Run("authorized", func(t *testing.T) {
		repo := mocks.NewMockMovieQuerier(t)
		mockMovie := types.Movie{ID: 456, Title: "Inception", ImdbID: "tt1375666"}
		repo.On("DeleteNowPlayingDirect", "user-123", 456).Return(nil)
		repo.On("GetByID", "456", "user-123").Return(mockMovie, nil)
		repo.On("SeenByUser", "456", "user-123").Return([]movie.WatchedAt{}, nil)
		repo.On("IsWatchlisted", "456", "user-123").Return(true, nil)

		app := setupMovieApp(NewMovieHandler(repo, nil, nil))

		req := httptest.NewRequest(http.MethodDelete, "/movie/456/now-playing", nil)
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})
		resp, err := app.Test(req)

		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})
}

// The repository returns sql.ErrNoRows for a Watch that isn't the user's
func TestSeenMovieNotTheUsers(t *testing.T) {
	send := func(t *testing.T, app *fiber.App, method string, path string, body string) int {
		t.Helper()

		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})
		resp, err := app.Test(req)
		assert.NoError(t, err)

		return resp.StatusCode
	}

	t.Run("edit form returns 404", func(t *testing.T) {
		repo := mocks.NewMockMovieQuerier(t)
		repo.On("GetSeenMovie", "99", "user-123").Return(types.WatchForm{}, sql.ErrNoRows)

		app := setupMovieApp(NewMovieHandler(repo, nil, nil))

		assert.Equal(t, http.StatusNotFound, send(t, app, http.MethodGet, "/movie/456/seen/99/edit", ""))
	})

	t.Run("update returns 404", func(t *testing.T) {
		repo := mocks.NewMockMovieQuerier(t)
		repo.On("UpdateSeenMovie", "99", "user-123", mock.Anything, []string{"2"}, []string{"Kim"}).Return(sql.ErrNoRows)

		app := setupMovieApp(NewMovieHandler(repo, nil, nil))

		assert.Equal(t, http.StatusNotFound, send(t, app, http.MethodPut, "/movie/456/seen/99/edit", "watched_at=2026-05-06&friend=2&new_friends=Kim,+kim"))
	})

	t.Run("delete returns 404", func(t *testing.T) {
		// DeleteSeenMovie runs in a transaction the handler rolls back, so
		// it needs a real one
		tx, err := dbtest.Open(t).Beginx()
		require.NoError(t, err)

		repo := mocks.NewMockMovieQuerier(t)
		repo.On("Begin").Return(tx, nil)
		repo.On("DeleteSeenMovie", mock.Anything, "99", "user-123").Return(sql.ErrNoRows)

		app := setupMovieApp(NewMovieHandler(repo, nil, nil))

		assert.Equal(t, http.StatusNotFound, send(t, app, http.MethodDelete, "/movie/456/seen/99", ""))
	})
}

// Saving the edit form unchanged keeps the Watch's time (#276). The form
// shows it in the viewer's time zone and reads it back in the same one.
func TestSeenMovieEditKeepsTime(t *testing.T) {
	tests := []struct {
		name      string
		zone      string
		watchedAt time.Time
		field     string
	}{
		// UTC+2
		{"summer time", "Europe/Stockholm", time.Date(2018, 6, 1, 20, 0, 0, 0, time.UTC), "2018-06-01T22:00"},
		// UTC+1
		{"winter time", "Europe/Stockholm", time.Date(2019, 1, 15, 20, 0, 0, 0, time.UTC), "2019-01-15T21:00"},
		// The day before in UTC-4
		{"another zone", "America/New_York", time.Date(2018, 6, 1, 2, 0, 0, 0, time.UTC), "2018-05-31T22:00"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := mocks.NewMockMovieQuerier(t)
			repo.On("GetSeenMovie", "7", "user-123").Return(types.WatchForm{Date: tc.watchedAt, FriendIDs: []string{"4"}}, nil)
			repo.On("GetFriends", "user-123").Return([]list.DataListItem{{Label: "Alex", Value: "4"}}, nil)
			repo.On("UpdateSeenMovie", "7", "user-123", mock.MatchedBy(tc.watchedAt.Equal), []string{"4"}, []string(nil)).Return(nil)

			app := setupMovieApp(NewMovieHandler(repo, nil, nil))
			send := func(method string, body string) *http.Response {
				req := httptest.NewRequest(method, "/movie/456/seen/7/edit", strings.NewReader(body))
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				req.AddCookie(&http.Cookie{Name: "token", Value: "active"})
				req.AddCookie(&http.Cookie{Name: timezone.Cookie, Value: tc.zone})
				resp, err := app.Test(req)
				require.NoError(t, err)
				require.Equal(t, http.StatusOK, resp.StatusCode)

				return resp
			}

			doc, err := goquery.NewDocumentFromReader(send(http.MethodGet, "").Body)
			require.NoError(t, err)

			field := doc.Find(`input[name="watched_at"]`)
			assert.Equal(t, tc.field, field.AttrOr("value", ""))
			assert.Contains(t, field.Parent().Text(), "Time zone is "+tc.zone)

			// Submit the form as the browser would, unchanged
			form := url.Values{}
			doc.Find("input[name], select[name] option[selected]").Each(func(_ int, s *goquery.Selection) {
				if s.Is("option") {
					form.Add(s.Parent().AttrOr("name", ""), s.AttrOr("value", ""))
				} else {
					form.Add(s.AttrOr("name", ""), s.AttrOr("value", ""))
				}
			})

			send(http.MethodPut, form.Encode())
		})
	}
}

// The edit form says when a Watch's date is a stand-in
func TestSeenMovieEditApproximate(t *testing.T) {
	for _, approximate := range []bool{true, false} {
		t.Run(strconv.FormatBool(approximate), func(t *testing.T) {
			repo := mocks.NewMockMovieQuerier(t)
			repo.On("GetSeenMovie", "7", "user-123").Return(types.WatchForm{Date: time.Date(2011, 8, 10, 12, 0, 0, 0, time.UTC), ApproximateDate: approximate}, nil)
			repo.On("GetFriends", "user-123").Return([]list.DataListItem{}, nil)

			app := setupMovieApp(NewMovieHandler(repo, nil, nil))
			req := httptest.NewRequest(http.MethodGet, "/movie/456/seen/7/edit", nil)
			req.AddCookie(&http.Cookie{Name: "token", Value: "active"})
			resp, err := app.Test(req)
			require.NoError(t, err)

			doc, err := goquery.NewDocumentFromReader(resp.Body)
			require.NoError(t, err)

			help := doc.Find(`input[name="watched_at"]`).Parent().Text()

			if approximate {
				assert.Contains(t, help, "The date is approximate. Changing it makes it exact.")
			} else {
				assert.NotContains(t, help, "approximate")
				assert.Contains(t, help, "Defaults to current time if left empty.")
			}
		})
	}
}

func TestGetMovieNewFromSuggestion(t *testing.T) {
	t.Run("fills in the suggested Watch", func(t *testing.T) {
		repo := mocks.NewMockMovieQuerier(t)
		repo.On("GetFriends", "user-123").Return([]list.DataListItem{{Label: "Alex", Value: "4"}, {Label: "Robin", Value: "5"}}, nil)
		repo.On("GetWatchSuggestion", 9, "user-123").Return(types.WatchSuggestion{
			ID:         9,
			MovieID:    456,
			Title:      "Heat",
			ImdbID:     "tt0113277",
			WatchedAt:  time.Date(2022, 6, 1, 20, 30, 0, 0, time.UTC),
			FriendID:   5,
			FriendName: "Robin",
		}, nil)
		repo.On("IsWatchlisted", "456", "user-123").Return(false, nil)
		repo.On("GetMovieByIDSimple", 456).Return(types.Movie{ID: 456, Title: "Heat"}, nil)
		admins := mocks.NewMockAdminQuerier(t)
		admins.On("IsAdmin", "user-123").Return(false, nil)

		app := setupMovieApp(NewMovieHandler(repo, admins, nil))
		req := httptest.NewRequest(http.MethodGet, "/movie/new?suggestion=9", nil)
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})
		req.AddCookie(&http.Cookie{Name: timezone.Cookie, Value: "America/New_York"})

		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		doc, err := goquery.NewDocumentFromReader(resp.Body)
		require.NoError(t, err)

		assert.Equal(t, "9", doc.Find(`input[name="suggestion"]`).AttrOr("value", ""))
		assert.Equal(t, "tt0113277", doc.Find(`input[name="imdb_id"]`).AttrOr("value", ""))
		// In the viewer's time zone, as the field reads it
		assert.Equal(t, "2022-06-01T16:30", doc.Find(`input[name="watched_at"]`).AttrOr("value", ""))
		assert.Equal(t, "America/New_York", doc.Find(`input[name="time_zone"]`).AttrOr("value", ""))
		assert.Equal(t, "Robin", strings.TrimSpace(doc.Find(`input[name="friend"][checked]`).Parent().Text()))
		assert.True(t, doc.Find("details").Is("[open]"))
	})

	t.Run("doesn't find another user's", func(t *testing.T) {
		repo := mocks.NewMockMovieQuerier(t)
		repo.On("GetFriends", "user-123").Return([]list.DataListItem{}, nil)
		repo.On("GetWatchSuggestion", 9, "user-123").Return(types.WatchSuggestion{}, sql.ErrNoRows)

		app := setupMovieApp(NewMovieHandler(repo, nil, nil))
		req := httptest.NewRequest(http.MethodGet, "/movie/new?suggestion=9", nil)
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})

		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestGetMovieNewPrefillsID(t *testing.T) {
	tests := []struct {
		name       string
		url        string
		movie      types.Movie
		wantImdbID string
	}{
		{
			name:       "prefills IMDb ID when omitted from query",
			url:        "/movie/new?id=456",
			movie:      types.Movie{ID: 456, Title: "Heat", ImdbID: "tt0113277", TmdbID: sql.NullInt64{Int64: 949, Valid: true}},
			wantImdbID: "tt0113277",
		},
		{
			name:       "prefills IMDb ID when query parameter is empty",
			url:        "/movie/new?imdbId=&id=456",
			movie:      types.Movie{ID: 456, Title: "Heat", ImdbID: "tt0113277", TmdbID: sql.NullInt64{Int64: 949, Valid: true}},
			wantImdbID: "tt0113277",
		},
		{
			name:       "falls back to TMDB ID when movie has no IMDb ID",
			url:        "/movie/new?id=456",
			movie:      types.Movie{ID: 456, Title: "Local Film", TmdbID: sql.NullInt64{Int64: 949, Valid: true}},
			wantImdbID: "949",
		},
		{
			name:       "leaves ID empty when movie has neither IMDb ID nor TMDB ID",
			url:        "/movie/new?id=456",
			movie:      types.Movie{ID: 456, Title: "Unknown"},
			wantImdbID: "",
		},
		{
			name:       "keeps query IMDb ID when provided",
			url:        "/movie/new?imdbId=tt9999999&id=456",
			movie:      types.Movie{ID: 456, Title: "Heat", ImdbID: "tt0113277"},
			wantImdbID: "tt9999999",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := mocks.NewMockMovieQuerier(t)
			repo.On("GetFriends", "user-123").Return([]list.DataListItem{}, nil)
			repo.On("IsWatchlisted", "456", "user-123").Return(false, nil)
			repo.On("GetMovieByIDSimple", 456).Return(tc.movie, nil)
			admins := mocks.NewMockAdminQuerier(t)
			admins.On("IsAdmin", "user-123").Return(false, nil)

			app := setupMovieApp(NewMovieHandler(repo, admins, nil))
			req := httptest.NewRequest(http.MethodGet, tc.url, nil)
			req.AddCookie(&http.Cookie{Name: "token", Value: "active"})

			resp, err := app.Test(req)
			require.NoError(t, err)
			assert.Equal(t, http.StatusOK, resp.StatusCode)

			doc, err := goquery.NewDocumentFromReader(resp.Body)
			require.NoError(t, err)

			field := doc.Find(`input[name="imdb_id"]`)
			assert.Equal(t, tc.wantImdbID, field.AttrOr("value", ""))
			_, readonly := field.Attr("readonly")
			assert.Equal(t, tc.wantImdbID != "", readonly)
		})
	}
}

func TestGetMovieNewSharedFields(t *testing.T) {
	for _, tt := range []struct {
		name    string
		isAdmin bool
	}{
		{"shows a non-admin no series or Wilhelm scream fields", false},
		{"shows an admin the series and Wilhelm scream fields", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockMovieQuerier(t)
			repo.On("GetFriends", "user-123").Return([]list.DataListItem{}, nil)
			admins := mocks.NewMockAdminQuerier(t)
			admins.On("IsAdmin", "user-123").Return(tt.isAdmin, nil)

			app := setupMovieApp(NewMovieHandler(repo, admins, nil))
			req := httptest.NewRequest(http.MethodGet, "/movie/new", nil)
			req.AddCookie(&http.Cookie{Name: "token", Value: "active"})

			resp, err := app.Test(req)
			require.NoError(t, err)
			assert.Equal(t, http.StatusOK, resp.StatusCode)

			doc, err := goquery.NewDocumentFromReader(resp.Body)
			require.NoError(t, err)

			for _, name := range []string{"series", "number_in_series", "wilhelm_scream"} {
				assert.Equal(t, tt.isAdmin, doc.Find(`input[name="`+name+`"]`).Length() == 1, name)
			}

			// The rest of the form shows either way
			assert.Equal(t, 1, doc.Find(`input[name="watched_at"]`).Length())
		})
	}
}

func TestWatchProviders(t *testing.T) {
	t.Run("answers nothing for a movie without providers", func(t *testing.T) {
		tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"results": {}}`))
		}))
		t.Cleanup(tmdb.Close)
		t.Setenv("TMDB_BASE_URL", tmdb.URL)

		repo := mocks.NewMockMovieQuerier(t)
		repo.On("GetUserWatchProviders", "user-123").Return("", nil)
		repo.On("GetMovieTitleAndImdbID", "456").Return(types.Movie{Title: "Inception", ImdbID: "tt1375666"}, nil)

		app := setupMovieApp(NewMovieHandler(repo, nil, nil))

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/movie/456/watch-providers", nil))
		require.NoError(t, err)

		// A 200 with no body replaces the lazy section with nothing,
		// without the browser logging a failed request
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Empty(t, body)
	})
}

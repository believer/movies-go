package handlers

import (
	"believer/movies/db/mocks"
	"believer/movies/null"
	"believer/movies/services/tmdb"
	"believer/movies/timezone"
	"believer/movies/types"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeMovieSearcher struct {
	results []tmdb.SearchResult
	err     error
	queries []string
}

func (f *fakeMovieSearcher) Search(query string) (tmdb.SearchMovieResponse, error) {
	f.queries = append(f.queries, query)

	return tmdb.SearchMovieResponse{Results: f.results}, f.err
}

func setupFeedApp(feedRepo *mocks.MockFeedQuerier, nowPlayingRepo *mocks.MockNowPlayingQuerier) *fiber.App {
	return setupFeedAppAs(feedRepo, nowPlayingRepo, &fakeMovieSearcher{}, false)
}

func setupFeedAppAs(feedRepo *mocks.MockFeedQuerier, nowPlayingRepo *mocks.MockNowPlayingQuerier, searcher MovieSearcher, authenticated bool) *fiber.App {
	app := fiber.New()

	app.Use(func(c *fiber.Ctx) error {
		c.Locals("UserId", "user-123")
		c.Locals("IsAuthenticated", authenticated)
		c.Locals(timezone.Key, timezone.Parse(c.Cookies(timezone.Cookie)))
		return c.Next()
	})

	h := NewFeedHandler(feedRepo, nowPlayingRepo, searcher)
	app.Get("/", h.GetFeed)

	return app
}

func TestGetFeed(t *testing.T) {
	t.Run("success home feed", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

		mockMovies := types.Movies{
			{ID: 1, Title: "Inception"},
		}
		mockNowPlaying := types.Movies{
			{ID: 2, Title: "Avatar 3"},
		}

		feedRepo.On("GetFeedMovies", "user-123", 0).Return(mockMovies, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(mockNowPlaying, nil)

		app := setupFeedApp(feedRepo, nowPlayingRepo)

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		resp, err := app.Test(req)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("a page below 1 shows the first page", func(t *testing.T) {
		for _, page := range []string{"0", "-3"} {
			feedRepo := mocks.NewMockFeedQuerier(t)
			nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

			feedRepo.On("GetFeedMovies", "user-123", 0).Return(types.Movies{{ID: 1, Title: "Inception"}}, nil)
			nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

			app := setupFeedApp(feedRepo, nowPlayingRepo)

			resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/?page="+page, nil))
			assert.NoError(t, err)
			assert.Equal(t, http.StatusOK, resp.StatusCode, page)
		}
	})

	t.Run("empty home feed shows now playing", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

		mockNowPlaying := types.Movies{
			{ID: 2, Title: "Avatar 3"},
		}

		feedRepo.On("GetFeedMovies", "user-123", 0).Return(types.Movies{}, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(mockNowPlaying, nil)

		app := setupFeedApp(feedRepo, nowPlayingRepo)

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		resp, err := app.Test(req)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		body, err := io.ReadAll(resp.Body)
		assert.NoError(t, err)
		assert.Contains(t, string(body), `class="now-playing"`)
		assert.Contains(t, string(body), "Avatar 3")
		assert.Contains(t, string(body), "No movies seen")
	})

	t.Run("empty home feed without now playing", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

		feedRepo.On("GetFeedMovies", "user-123", 0).Return(types.Movies{}, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

		app := setupFeedApp(feedRepo, nowPlayingRepo)

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		resp, err := app.Test(req)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		body, err := io.ReadAll(resp.Body)
		assert.NoError(t, err)
		assert.NotContains(t, string(body), `class="now-playing"`)
		assert.Contains(t, string(body), "No movies seen")
	})

	t.Run("search movies", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

		mockMovies := types.Movies{
			{ID: 1, Title: "Inception"},
		}
		mockNowPlaying := types.Movies{}

		feedRepo.On("SearchMovies", "Inception").Return(mockMovies, nil)
		feedRepo.On("SearchPersons", "Inception", "").Return(types.Persons{}, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(mockNowPlaying, nil)

		app := setupFeedApp(feedRepo, nowPlayingRepo)

		req := httptest.NewRequest(http.MethodGet, "/?search=Inception", nil)
		resp, err := app.Test(req)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("pushes the search's URL escaped", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

		feedRepo.On("SearchMovies", "Fast & Furious #7").Return(types.Movies{}, nil)
		feedRepo.On("SearchPersons", "Fast & Furious #7", "").Return(types.Persons{}, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

		app := setupFeedApp(feedRepo, nowPlayingRepo)

		req := httptest.NewRequest(http.MethodGet, "/?search="+url.QueryEscape("Fast & Furious #7"), nil)
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, "/?search=Fast+%26+Furious+%237", resp.Header.Get("HX-Push-Url"))
	})

	t.Run("plain search finds movies and people together", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

		feedRepo.On("SearchMovies", "nolan").Return(types.Movies{{ID: 1, Title: "Inception"}}, nil)
		feedRepo.On("SearchPersons", "nolan", "").Return(types.Persons{{ID: 3, Name: "Christopher Nolan", NumberOfMovies: 3}}, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

		app := setupFeedApp(feedRepo, nowPlayingRepo)

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/?search=nolan", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		doc, err := goquery.NewDocumentFromReader(resp.Body)
		require.NoError(t, err)

		assert.Equal(t, 1, doc.Find(`a[href="/movie/inception-1"]`).Length())
		assert.Equal(t, 1, doc.Find(`a[href="/person/christopher-nolan-3"]`).Length())
		assert.Contains(t, doc.Text(), "Christopher Nolan")
		assert.Contains(t, doc.Text(), "3 movies")
	})

	t.Run("search results omit the feed's year and month indicators", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

		feedRepo.On("SearchMovies", "in").Return(types.Movies{
			{
				ID:          1,
				Title:       "Inception",
				ReleaseDate: null.Time{NullTime: sql.NullTime{Time: time.Date(2010, 7, 16, 0, 0, 0, 0, time.UTC), Valid: true}},
			},
			{
				ID:          2,
				Title:       "Interstellar",
				ReleaseDate: null.Time{NullTime: sql.NullTime{Time: time.Date(2014, 11, 7, 0, 0, 0, 0, time.UTC), Valid: true}},
			},
		}, nil)
		feedRepo.On("SearchPersons", "in", "").Return(types.Persons{}, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

		app := setupFeedApp(feedRepo, nowPlayingRepo)

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/?search=in", nil))
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		doc, err := goquery.NewDocumentFromReader(resp.Body)
		require.NoError(t, err)

		assert.Equal(t, 0, doc.Find(".feed-list__year-wrap").Length())
		assert.Equal(t, 0, doc.Find(".feed-list__month-wrap").Length())
		assert.Equal(t, 2, doc.Find(".feed-list__card").Length())
	})

	t.Run("shows TMDB results to add when the diary has no movie match", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)
		searcher := &fakeMovieSearcher{results: []tmdb.SearchResult{
			{Id: 9000002, Title: "The Fixture Garden", ReleaseDate: "1962-05-20", Overview: "A gardener plants the same seeds every spring."},
		}}

		feedRepo.On("SearchMovies", "fixture garden").Return(types.Movies{}, nil)
		feedRepo.On("SearchPersons", "fixture garden", "").Return(types.Persons{}, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

		app := setupFeedAppAs(feedRepo, nowPlayingRepo, searcher, true)

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/?search="+url.QueryEscape("fixture garden"), nil))
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		doc, err := goquery.NewDocumentFromReader(resp.Body)
		require.NoError(t, err)

		link := doc.Find(`a[href="/movie/new?imdbId=9000002"]`)
		require.Equal(t, 1, link.Length())
		assert.Contains(t, link.Text(), "The Fixture Garden")
		assert.Contains(t, link.Text(), "(1962)")
		assert.Contains(t, doc.Text(), "Add from TMDB")
		assert.NotContains(t, doc.Text(), "No results found")
		assert.Equal(t, []string{"fixture garden"}, searcher.queries)
	})

	t.Run("shows at most five TMDB results", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)
		results := make([]tmdb.SearchResult, 6)

		for i := range results {
			results[i] = tmdb.SearchResult{Id: 9000010 + i, Title: fmt.Sprintf("Fixture %d", i), ReleaseDate: "2000-01-01"}
		}

		searcher := &fakeMovieSearcher{results: results}
		feedRepo.On("SearchMovies", "fixture").Return(types.Movies{}, nil)
		feedRepo.On("SearchPersons", "fixture", "").Return(types.Persons{}, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

		app := setupFeedAppAs(feedRepo, nowPlayingRepo, searcher, true)

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/?search=fixture", nil))
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		doc, err := goquery.NewDocumentFromReader(resp.Body)
		require.NoError(t, err)

		assert.Equal(t, 5, doc.Find(`a[href^="/movie/new?imdbId="]`).Length())
		assert.Equal(t, 0, doc.Find(`a[href="/movie/new?imdbId=9000015"]`).Length())
	})

	t.Run("doesn't search TMDB when the diary has a movie match", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)
		searcher := &fakeMovieSearcher{results: []tmdb.SearchResult{{Id: 9000002, Title: "The Fixture Garden"}}}

		feedRepo.On("SearchMovies", "inception").Return(types.Movies{{ID: 3, Title: "Inception"}}, nil)
		feedRepo.On("SearchPersons", "inception", "").Return(types.Persons{}, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

		app := setupFeedAppAs(feedRepo, nowPlayingRepo, searcher, true)

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/?search=inception", nil))
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)

		assert.Empty(t, searcher.queries)
		assert.NotContains(t, string(body), "Add from TMDB")
		assert.NotContains(t, string(body), "/movie/new?imdbId=")
	})

	t.Run("signed out search doesn't offer TMDB results", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)
		searcher := &fakeMovieSearcher{results: []tmdb.SearchResult{{Id: 9000002, Title: "The Fixture Garden"}}}

		feedRepo.On("SearchMovies", "fixture").Return(types.Movies{}, nil)
		feedRepo.On("SearchPersons", "fixture", "").Return(types.Persons{}, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

		app := setupFeedAppAs(feedRepo, nowPlayingRepo, searcher, false)

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/?search=fixture", nil))
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)

		assert.Empty(t, searcher.queries)
		assert.NotContains(t, string(body), "Add from TMDB")
		assert.Contains(t, string(body), "No results found")
		assert.NotContains(t, string(body), "No movies seen")
	})

	t.Run("a failed TMDB search shows no results", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)
		searcher := &fakeMovieSearcher{err: errors.New("TMDB is down")}

		feedRepo.On("SearchMovies", "fixture").Return(types.Movies{}, nil)
		feedRepo.On("SearchPersons", "fixture", "").Return(types.Persons{}, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

		app := setupFeedAppAs(feedRepo, nowPlayingRepo, searcher, true)

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/?search=fixture", nil))
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)

		assert.Contains(t, string(body), "No results found")
	})

	t.Run("a specifier searches only its own kind", func(t *testing.T) {
		tests := []struct {
			query   string
			setup   func(feedRepo *mocks.MockFeedQuerier)
			body    string
			notBody string
		}{
			{
				query: "movie:batman",
				setup: func(feedRepo *mocks.MockFeedQuerier) {
					feedRepo.On("SearchMovies", "batman").Return(types.Movies{}, nil)
				},
				body:    "No movies found",
				notBody: "No movies seen",
			},
			{
				query: "actor:paul",
				setup: func(feedRepo *mocks.MockFeedQuerier) {
					feedRepo.On("SearchPersons", "paul", "cast").Return(types.Persons{{ID: 13, Name: "Paul Rudd", NumberOfMovies: 1}}, nil)
				},
				body: `href="/person/paul-rudd-13"`,
			},
			{
				query: "rating:9",
				setup: func(feedRepo *mocks.MockFeedQuerier) {
					feedRepo.On("SearchMoviesByRating", "9", "user-123").Return(types.Movies{{ID: 4, Title: "Interstellar"}}, nil)
				},
				body: `href="/movie/interstellar-4"`,
			},
		}

		for _, tc := range tests {
			t.Run(tc.query, func(t *testing.T) {
				feedRepo := mocks.NewMockFeedQuerier(t)
				nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)
				searcher := &fakeMovieSearcher{results: []tmdb.SearchResult{{Id: 9000002, Title: "The Fixture Garden"}}}

				tc.setup(feedRepo)
				nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

				app := setupFeedAppAs(feedRepo, nowPlayingRepo, searcher, true)

				resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/?search="+url.QueryEscape(tc.query), nil))
				require.NoError(t, err)
				require.Equal(t, http.StatusOK, resp.StatusCode)

				body, err := io.ReadAll(resp.Body)
				require.NoError(t, err)

				assert.Contains(t, string(body), tc.body)
				if tc.notBody != "" {
					assert.NotContains(t, string(body), tc.notBody)
				}
				assert.Empty(t, searcher.queries)
			})
		}
	})

	t.Run("rating search skips the database when the rating isn't 1 to 10", func(t *testing.T) {
		for _, query := range []string{"rating:", "rating:abc", "rating:0", "rating:11", "rating:99999"} {
			t.Run(query, func(t *testing.T) {
				feedRepo := mocks.NewMockFeedQuerier(t)
				nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)
				nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

				app := setupFeedApp(feedRepo, nowPlayingRepo)

				resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/?search="+url.QueryEscape(query), nil))
				require.NoError(t, err)
				require.Equal(t, http.StatusOK, resp.StatusCode)

				body, err := io.ReadAll(resp.Body)
				require.NoError(t, err)
				assert.Contains(t, string(body), "No movies found")
				assert.NotContains(t, string(body), "No movies seen")
			})
		}
	})

	t.Run("rating search queries with the parsed rating", func(t *testing.T) {
		for _, query := range []string{"rating:8", "rating:08"} {
			t.Run(query, func(t *testing.T) {
				feedRepo := mocks.NewMockFeedQuerier(t)
				nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

				feedRepo.On("SearchMoviesByRating", "8", "user-123").Return(types.Movies{{ID: 5, Title: "Heat"}}, nil)
				nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

				app := setupFeedApp(feedRepo, nowPlayingRepo)

				resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/?search="+url.QueryEscape(query), nil))
				require.NoError(t, err)
				require.Equal(t, http.StatusOK, resp.StatusCode)

				body, err := io.ReadAll(resp.Body)
				require.NoError(t, err)
				assert.Contains(t, string(body), `href="/movie/heat-5"`)
			})
		}
	})

	t.Run("a colon in a title is part of the plain query", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

		feedRepo.On("SearchMovies", "Spider-Man: Homecoming").Return(types.Movies{}, nil)
		feedRepo.On("SearchPersons", "Spider-Man: Homecoming", "").Return(types.Persons{}, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

		app := setupFeedApp(feedRepo, nowPlayingRepo)

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/?search="+url.QueryEscape("Spider-Man: Homecoming"), nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	// April 30 at 23:30 in UTC is May 1 in Stockholm, and still April 30 in
	// New York
	t.Run("dates and groups Watches in the viewer's time zone", func(t *testing.T) {
		tests := []struct {
			zone  string
			month string
			date  string
			title string
		}{
			{"Europe/Stockholm", "May", "May 1, 2022", "2022-05-01 01:30 (Sunday)"},
			{"America/New_York", "April", "April 30, 2022", "2022-04-30 19:30 (Saturday)"},
		}

		for _, tc := range tests {
			t.Run(tc.zone, func(t *testing.T) {
				feedRepo := mocks.NewMockFeedQuerier(t)
				nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

				watchedAt := time.Date(2022, 4, 30, 23, 30, 0, 0, time.UTC)
				feedRepo.On("GetFeedMovies", "user-123", 0).Return(types.Movies{
					{ID: 1, Title: "Inception", WatchedAt: null.Time{NullTime: sql.NullTime{Time: watchedAt, Valid: true}}},
				}, nil)
				nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

				app := setupFeedApp(feedRepo, nowPlayingRepo)

				req := httptest.NewRequest(http.MethodGet, "/", nil)
				req.AddCookie(&http.Cookie{Name: timezone.Cookie, Value: tc.zone})
				resp, err := app.Test(req)
				require.NoError(t, err)
				require.Equal(t, http.StatusOK, resp.StatusCode)

				doc, err := goquery.NewDocumentFromReader(resp.Body)
				require.NoError(t, err)

				assert.Equal(t, "2022", strings.TrimSpace(doc.Find(".feed-list__year").Text()))
				assert.Equal(t, tc.month, strings.TrimSpace(doc.Find(".feed-list__month").Text()))

				watched := doc.Find(".feed-list__card time")
				assert.Equal(t, tc.date, strings.TrimSpace(watched.Text()))
				assert.Equal(t, tc.title, watched.AttrOr("title", ""))
				assert.Equal(t, "2022-04-30T23:30:00Z", watched.AttrOr("datetime", ""))
			})
		}
	})

	t.Run("an approximate Watch's hover has no time", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

		watchedAt := null.Time{NullTime: sql.NullTime{Time: time.Date(2011, 8, 10, 12, 0, 0, 0, time.UTC), Valid: true}}
		feedRepo.On("GetFeedMovies", "user-123", 0).Return(types.Movies{
			{ID: 1, Title: "Inception", WatchedAt: watchedAt},
			{ID: 2, Title: "Heat", WatchedAt: watchedAt, ApproximateDate: true},
		}, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

		resp, err := setupFeedApp(feedRepo, nowPlayingRepo).Test(httptest.NewRequest(http.MethodGet, "/", nil))
		require.NoError(t, err)

		doc, err := goquery.NewDocumentFromReader(resp.Body)
		require.NoError(t, err)

		titles := doc.Find(".feed-list__card time").Map(func(_ int, s *goquery.Selection) string {
			return s.AttrOr("title", "")
		})
		assert.Equal(t, []string{"2011-08-10 14:00 (Wednesday)", "Approximate date"}, titles)
	})

	t.Run("undated watch renders TBD without an empty year link", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

		feedRepo.On("GetFeedMovies", "user-123", 0).Return(types.Movies{
			{ID: 1, Title: "Inception"},
		}, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

		resp, err := setupFeedApp(feedRepo, nowPlayingRepo).Test(httptest.NewRequest(http.MethodGet, "/", nil))
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		doc, err := goquery.NewDocumentFromReader(resp.Body)
		require.NoError(t, err)

		assert.Equal(t, 0, doc.Find(".feed-list__year-wrap").Length())
		assert.Equal(t, 0, doc.Find(`a[href="/year/"]`).Length())
		assert.Equal(t, "TBD", strings.TrimSpace(doc.Find(".feed-list__month").Text()))
		assert.Equal(t, "/?page=2&last-header=TBD", doc.Find("li[hx-get]").AttrOr("hx-get", ""))
	})

	t.Run("dated watch alongside undated watch still renders its year link", func(t *testing.T) {
		feedRepo := mocks.NewMockFeedQuerier(t)
		nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

		watchedAt := null.Time{NullTime: sql.NullTime{Time: time.Date(2024, 5, 10, 12, 0, 0, 0, time.UTC), Valid: true}}
		feedRepo.On("GetFeedMovies", "user-123", 0).Return(types.Movies{
			{ID: 1, Title: "Inception"},
			{ID: 2, Title: "Heat", WatchedAt: watchedAt},
		}, nil)
		nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

		resp, err := setupFeedApp(feedRepo, nowPlayingRepo).Test(httptest.NewRequest(http.MethodGet, "/", nil))
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		doc, err := goquery.NewDocumentFromReader(resp.Body)
		require.NoError(t, err)

		years := doc.Find(".feed-list__year-wrap a.feed-list__year")
		require.Equal(t, 1, years.Length())
		assert.Equal(t, "/year/2024", years.AttrOr("href", ""))
		assert.Equal(t, "2024", strings.TrimSpace(years.Text()))
		assert.Equal(t, 0, doc.Find(`a[href="/year/"]`).Length())

		months := doc.Find(".feed-list__month").Map(func(_ int, s *goquery.Selection) string {
			return strings.TrimSpace(s.Text())
		})
		assert.Equal(t, []string{"TBD", "May"}, months)
	})

	t.Run("short, empty, or TBD last-header does not panic", func(t *testing.T) {
		watchedAt := null.Time{NullTime: sql.NullTime{Time: time.Date(2024, 5, 10, 12, 0, 0, 0, time.UTC), Valid: true}}

		tests := []struct {
			name          string
			target        string
			offset        int
			movies        types.Movies
			expectedYears []string
			expectedMonth []string
		}{
			{
				name:          "TBD continuing into dated movie",
				target:        "/?page=2&last-header=TBD",
				offset:        20,
				movies:        types.Movies{{ID: 2, Title: "Heat", WatchedAt: watchedAt}},
				expectedYears: []string{"2024"},
				expectedMonth: []string{"May"},
			},
			{
				name:          "TBD continuing into TBD suppresses duplicate month",
				target:        "/?page=2&last-header=TBD",
				offset:        20,
				movies:        types.Movies{{ID: 1, Title: "Inception"}},
				expectedYears: []string{},
				expectedMonth: []string{},
			},
			{
				name:          "short arbitrary last-header",
				target:        "/?last-header=abc",
				offset:        0,
				movies:        types.Movies{{ID: 2, Title: "Heat", WatchedAt: watchedAt}},
				expectedYears: []string{"2024"},
				expectedMonth: []string{"May"},
			},
			{
				name:          "explicitly empty last-header",
				target:        "/?last-header=",
				offset:        0,
				movies:        types.Movies{{ID: 2, Title: "Heat", WatchedAt: watchedAt}},
				expectedYears: []string{"2024"},
				expectedMonth: []string{"May"},
			},
			{
				name:          "matching year-month suppresses duplicate headers",
				target:        "/?page=2&last-header=2024-05-May",
				offset:        20,
				movies:        types.Movies{{ID: 2, Title: "Heat", WatchedAt: watchedAt}},
				expectedYears: []string{},
				expectedMonth: []string{},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				feedRepo := mocks.NewMockFeedQuerier(t)
				nowPlayingRepo := mocks.NewMockNowPlayingQuerier(t)

				feedRepo.On("GetFeedMovies", "user-123", tc.offset).Return(tc.movies, nil)
				nowPlayingRepo.On("GetNowPlaying", "user-123").Return(types.Movies{}, nil)

				resp, err := setupFeedApp(feedRepo, nowPlayingRepo).Test(httptest.NewRequest(http.MethodGet, tc.target, nil))
				require.NoError(t, err)
				require.Equal(t, http.StatusOK, resp.StatusCode)

				doc, err := goquery.NewDocumentFromReader(resp.Body)
				require.NoError(t, err)

				years := doc.Find(".feed-list__year").Map(func(_ int, s *goquery.Selection) string {
					return strings.TrimSpace(s.Text())
				})
				months := doc.Find(".feed-list__month").Map(func(_ int, s *goquery.Selection) string {
					return strings.TrimSpace(s.Text())
				})
				assert.Equal(t, tc.expectedYears, years)
				assert.Equal(t, tc.expectedMonth, months)
				assert.Equal(t, 0, doc.Find(`a[href="/year/"]`).Length())
			})
		}
	})
}

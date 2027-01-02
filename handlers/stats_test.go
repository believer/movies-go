package handlers

import (
	"believer/movies/components/graph"
	"believer/movies/db/mocks"
	"believer/movies/types"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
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

func setupStatsApp(h *StatsHandler) *fiber.App {
	app := fiber.New()

	app.Use(func(c *fiber.Ctx) error {
		c.Locals("UserId", "user-123")
		c.Locals("IsAuthenticated", c.Cookies("token") != "")
		return c.Next()
	})

	app.Get("/stats", h.GetStats)
	app.Get("/stats/best-of-the-year", h.GetBestOfTheYear)
	app.Get("/stats/ratings", h.GetRatingsByYear)
	app.Get("/stats/by-month", h.GetThisYearByMonth)
	app.Get("/stats/by-weekday", h.GetThisYearByWeekday)
	app.Get("/stats/movies-by-year", h.GetMoviesByYearStat)
	app.Get("/stats/highest-ranked-person", h.GetHighestRankedPersonByJob)
	app.Get("/stats/most-watched-person/:job", h.GetMostWatchedByJob)
	app.Get("/stats/wilhelm-scream", h.GetWilhelmScream)
	app.Get("/stats/seen-with", h.GetSeenWith)
	app.Get("/stats/hot-takes", h.GetHotTakes)
	app.Get("/stats/streaks", h.GetStreaks)
	app.Get("/stats/actor-director-pairs", h.GetActorDirectorPairs)
	app.Get("/stats/own-productions", h.GetOwnProductions)
	app.Get("/stats/most-watched-series", h.GetMostWatchedSeries)

	return app
}

type mockAwards struct {
	nominations types.AwardPersonStat
	wins        types.AwardPersonStat
	movies      []types.AwardMovieStat
}

// mockStatsQueries mocks every query the stats page runs, with GetRatings
// returning ratingsErr
func mockStatsQueries(t *testing.T, ratingsErr error) *mocks.MockStatsQuerier {
	return mockStatsQueriesWith(t, ratingsErr, mockAwards{})
}

func mockStatsQueriesWith(t *testing.T, ratingsErr error, awards mockAwards) *mocks.MockStatsQuerier {
	repo := mocks.NewMockStatsQuerier(t)

	repo.On("GetReviewsCount", "user-123").Return(1234, nil)
	repo.On("GetStatsData", "user-123").Return(types.Stats{
		UniqueMovies:      10,
		SeenWithRewatches: 12,
		TotalRuntime:      1200,
	}, nil)
	repo.On("GetMostWatchedByJob", "cast", "user-123", "All").Return([]types.ListItem{}, nil)
	repo.On("GetMostWatchedMovies", "user-123").Return([]types.ListItem{}, nil)
	repo.On("GetMoviesByYear", "user-123", "All").Return([]graph.GraphData{}, nil)
	repo.On("GetRatings", "user-123").Return([]graph.GraphData{{Label: "8", Value: 3}}, ratingsErr)
	repo.On("GetWatchedThisYearByMonth", "user-123", mock.AnythingOfType("string")).Return([]graph.GraphData{}, nil)
	repo.On("GetShortestAndLongestMovie", "user-123").Return(types.Movies{}, nil)
	repo.On("GetTotalWatchedByJobAndYear", "user-123", "cast", "All").Return([]types.ListItem{}, nil)
	repo.On("GetWatchedByYear", "user-123").Return([]graph.GraphData{}, nil)
	repo.On("GetWatchedByWeekday", "user-123", "All").Return([]graph.GraphData{}, nil)
	repo.On("GetWilhelmScreamCount", "user-123").Return([]int{1002}, nil)
	repo.On("GetRatingsThisYear", "user-123", mock.AnythingOfType("string")).Return([]graph.GraphData{}, nil)
	repo.On("GetMostAwardNominations", "user-123").Return(awards.nominations, nil)
	repo.On("GetMostAwardWins", "user-123").Return(awards.wins, nil)
	repo.On("GetTopAwardedMovies", "user-123").Return(awards.movies, nil)
	repo.On("FirstWatchYear", "user-123").Return(2009, nil)

	return repo
}

func TestGetStats(t *testing.T) {
	t.Run("renders the page", func(t *testing.T) {
		InvalidateStatsCache("user-123")
		app := setupStatsApp(NewStatsHandler(mockStatsQueries(t, nil)))

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/stats", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("shows large totals with thousands separators", func(t *testing.T) {
		InvalidateStatsCache("user-123")
		app := setupStatsApp(NewStatsHandler(mockStatsQueries(t, nil)))

		doc, err := goquery.NewDocumentFromReader(strings.NewReader(getBody(t, app, "/stats")))
		require.NoError(t, err)

		total := func(detail string) string {
			return strings.TrimSpace(doc.Find("dt").FilterFunction(func(_ int, dt *goquery.Selection) bool {
				return strings.TrimSpace(dt.Text()) == detail
			}).Next().Text())
		}

		assert.Equal(t, "1,234", total("Reviews"))
		assert.Equal(t, "1,002", total("Wilhelm screams"))
	})

	t.Run("hides the Awards section without awards", func(t *testing.T) {
		InvalidateStatsCache("user-123")
		app := setupStatsApp(NewStatsHandler(mockStatsQueries(t, nil)))

		body := getBody(t, app, "/stats")
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
		require.NoError(t, err)

		awardsHeading := doc.Find("section > .section__title h2").FilterFunction(func(_ int, h *goquery.Selection) bool {
			return strings.TrimSpace(h.Text()) == "Awards"
		})
		assert.Equal(t, 0, awardsHeading.Length())
		assert.NotContains(t, body, `/person/-0`)
	})

	t.Run("shows the Awards section with awards", func(t *testing.T) {
		InvalidateStatsCache("user-123")
		repo := mockStatsQueriesWith(t, nil, mockAwards{
			wins:        types.AwardPersonStat{ID: 5, Name: "Hans Zimmer", Count: 2},
			nominations: types.AwardPersonStat{ID: 5, Name: "Hans Zimmer", Count: 4},
			movies:      []types.AwardMovieStat{{ID: 11, Title: "Parasite", Count: 3}},
		})
		app := setupStatsApp(NewStatsHandler(repo))

		body := getBody(t, app, "/stats")
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
		require.NoError(t, err)

		awardsHeading := doc.Find("section > .section__title h2").FilterFunction(func(_ int, h *goquery.Selection) bool {
			return strings.TrimSpace(h.Text()) == "Awards"
		})
		assert.Equal(t, 1, awardsHeading.Length())
		assert.Contains(t, body, "Most awarded person")
		assert.Contains(t, body, "Most nominations")
		assert.Contains(t, body, "Most wins (3)")
		assert.Contains(t, body, `href="/person/hans-zimmer-5"`)
		assert.Contains(t, body, `href="/movie/parasite-11"`)
	})

	t.Run("shows only populated award rows", func(t *testing.T) {
		InvalidateStatsCache("user-123")
		repo := mockStatsQueriesWith(t, nil, mockAwards{
			nominations: types.AwardPersonStat{ID: 7, Name: "Roger Deakins", Count: 3},
		})
		app := setupStatsApp(NewStatsHandler(repo))

		body := getBody(t, app, "/stats")
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
		require.NoError(t, err)

		awardsHeading := doc.Find("section > .section__title h2").FilterFunction(func(_ int, h *goquery.Selection) bool {
			return strings.TrimSpace(h.Text()) == "Awards"
		})
		assert.Equal(t, 1, awardsHeading.Length())
		assert.Contains(t, body, "Most nominations")
		assert.Contains(t, body, `href="/person/roger-deakins-7"`)
		assert.NotContains(t, body, "Most awarded person")
		assert.NotContains(t, body, "Most wins")
		assert.NotContains(t, body, `/person/-0`)
	})

	t.Run("shows Awards section when only awarded movies exist", func(t *testing.T) {
		InvalidateStatsCache("user-123")
		repo := mockStatsQueriesWith(t, nil, mockAwards{
			movies: []types.AwardMovieStat{{ID: 11, Title: "Parasite", Count: 3}},
		})
		app := setupStatsApp(NewStatsHandler(repo))

		body := getBody(t, app, "/stats")
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
		require.NoError(t, err)

		awardsHeading := doc.Find("section > .section__title h2").FilterFunction(func(_ int, h *goquery.Selection) bool {
			return strings.TrimSpace(h.Text()) == "Awards"
		})
		assert.Equal(t, 1, awardsHeading.Length())
		assert.Contains(t, body, "Most wins (3)")
		assert.Contains(t, body, `href="/movie/parasite-11"`)
		assert.NotContains(t, body, "Most awarded person")
		assert.NotContains(t, body, "Most nominations")
		assert.NotContains(t, body, `/person/-0`)
	})

	t.Run("only includes Seen with and Locations when logged in, even when cached", func(t *testing.T) {
		InvalidateStatsCache("user-123")
		app := setupStatsApp(NewStatsHandler(mockStatsQueries(t, nil)))

		loggedOut := getBody(t, app, "/stats")
		assert.NotContains(t, loggedOut, "/stats/seen-with")
		assert.NotContains(t, loggedOut, "/location/stats")

		req := httptest.NewRequest(http.MethodGet, "/stats", nil)
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})
		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		loggedInBody, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Contains(t, string(loggedInBody), "/stats/seen-with")
		assert.Contains(t, string(loggedInBody), "/location/stats")

		loggedOutAgain := getBody(t, app, "/stats")
		assert.NotContains(t, loggedOutAgain, "/stats/seen-with")
		assert.NotContains(t, loggedOutAgain, "/location/stats")
	})

	t.Run("fails when a query fails", func(t *testing.T) {
		InvalidateStatsCache("user-123")
		app := setupStatsApp(NewStatsHandler(mockStatsQueries(t, sql.ErrConnDone)))

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/stats", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	})
}

func TestGetBestOfTheYear(t *testing.T) {
	repo := mocks.NewMockStatsQuerier(t)
	mockMovies := []types.ListItem{
		{ID: "1", Name: "The Godfather", Count: 10},
	}
	repo.On("GetBestOfTheYear", "user-123", mock.AnythingOfType("string")).Return(mockMovies, nil)
	repo.On("FirstWatchYear", "user-123").Return(2009, nil)

	app := setupStatsApp(NewStatsHandler(repo))

	req := httptest.NewRequest(http.MethodGet, "/stats/best-of-the-year", nil)
	resp, err := app.Test(req)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestGetWilhelmScream(t *testing.T) {
	repo := mocks.NewMockStatsQuerier(t)
	repo.On("GetWilhelmMovies", "user-123", 0).Return(types.Movies{}, nil)

	app := setupStatsApp(NewStatsHandler(repo))

	req := httptest.NewRequest(http.MethodGet, "/stats/wilhelm-scream", nil)
	resp, err := app.Test(req)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestGetSeenWith(t *testing.T) {
	seenWith := []types.ListItem{{Name: "Sam", Count: 2}, {Name: "Kim", ID: "3", Count: 1}}

	t.Run("links a linked Friend to their Profile and renders the year dropdown", func(t *testing.T) {
		repo := mocks.NewMockStatsQuerier(t)
		repo.On("GetSeenWith", "user-123", "All").Return(seenWith, nil)
		repo.On("FirstWatchYear", "user-123").Return(2020, nil)

		app := setupStatsApp(NewStatsHandler(repo))
		req := httptest.NewRequest(http.MethodGet, "/stats/seen-with", nil)
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})
		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		bodyBytes, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		body := string(bodyBytes)

		assert.Contains(t, body, `href="/friend/kim-3"`)
		assert.Contains(t, body, "Sam")
		assert.NotContains(t, body, `href="/friend/sam`)
		assert.Contains(t, body, `hx-get="/stats/seen-with"`)
		assert.Contains(t, body, `Year for Seen with`)
	})

	t.Run("filters by the requested year", func(t *testing.T) {
		repo := mocks.NewMockStatsQuerier(t)
		repo.On("GetSeenWith", "user-123", "2020").Return(seenWith[:1], nil)
		repo.On("FirstWatchYear", "user-123").Return(2020, nil)

		app := setupStatsApp(NewStatsHandler(repo))
		req := httptest.NewRequest(http.MethodGet, "/stats/seen-with?year=2020", nil)
		req.AddCookie(&http.Cookie{Name: "token", Value: "active"})
		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		bodyBytes, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		body := string(bodyBytes)

		assert.Contains(t, body, `<option value="2020" selected>2020</option>`)
		assert.Contains(t, body, "Sam")
		assert.NotContains(t, body, "Kim")
	})
}

// getBody requests path and returns the response's body.
func getBody(t *testing.T, app *fiber.App, path string) string {
	t.Helper()

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return string(body)
}

func TestGetHotTakes(t *testing.T) {
	t.Run("shows the movies above and below IMDb", func(t *testing.T) {
		repo := mocks.NewMockStatsQuerier(t)
		repo.On("GetHotTakes", "user-123").Return(types.HotTakes{
			Above: []types.HotTake{{ID: 1057, Title: "Vertical Limit", Rating: 9, IMDbRating: 5.9, Difference: 3.1}},
			Below: []types.HotTake{{ID: 1164, Title: "Amadeus", Rating: 2, IMDbRating: 8.3, Difference: -6.3}},
		}, nil)
		repo.On("GetIMDbComparison", "user-123").Return(types.IMDbComparison{Movies: 2080, AverageDifference: -0.19}, nil)

		body := getBody(t, setupStatsApp(NewStatsHandler(repo)), "/stats/hot-takes")

		above := strings.Index(body, "Above IMDb")
		below := strings.Index(body, "Below IMDb")

		require.NotEqual(t, -1, above)
		require.NotEqual(t, -1, below)
		assert.Contains(t, body[above:below], `href="/movie/vertical-limit-1057"`)
		assert.Contains(t, body[above:below], "+3.1")
		assert.Contains(t, body[below:], `href="/movie/amadeus-1164"`)
		assert.Contains(t, body[below:], "−6.3")
		assert.Contains(t, body, "0.2 below IMDb on average")
		assert.Contains(t, body, "2,080 movies")
	})

	t.Run("shows an empty state without rated movies", func(t *testing.T) {
		repo := mocks.NewMockStatsQuerier(t)
		repo.On("GetHotTakes", "user-123").Return(types.HotTakes{}, nil)
		repo.On("GetIMDbComparison", "user-123").Return(types.IMDbComparison{}, nil)

		body := getBody(t, setupStatsApp(NewStatsHandler(repo)), "/stats/hot-takes")

		assert.Contains(t, body, "Hot takes")
		assert.Contains(t, body, "No rated movies with an IMDb rating")
		assert.NotContains(t, body, "Above IMDb")
	})
}

func date(t *testing.T, value string) sql.NullTime {
	t.Helper()

	d, err := time.Parse(time.DateOnly, value)
	require.NoError(t, err)

	return sql.NullTime{Time: d, Valid: true}
}

func TestGetStreaks(t *testing.T) {
	t.Run("shows the records with their dates", func(t *testing.T) {
		repo := mocks.NewMockStatsQuerier(t)
		repo.On("GetStreaks", "user-123").Return(types.Streaks{
			StreakDays:        10,
			StreakStart:       date(t, "2025-12-25"),
			StreakEnd:         date(t, "2026-01-03"),
			BreakDays:         155,
			BreakStart:        date(t, "2026-04-29"),
			BreakEnd:          date(t, "2026-10-02"),
			BusiestDayWatches: 8,
			BusiestDay:        date(t, "2012-07-20"),
			BingeDays:         366,
		}, nil)

		body := getBody(t, setupStatsApp(NewStatsHandler(repo)), "/stats/streaks")

		assert.Contains(t, body, "10 days")
		assert.Contains(t, body, "December 25, 2025 – January 3, 2026")
		assert.Contains(t, body, "Longest break")
		assert.Contains(t, body, "155 days")
		assert.Contains(t, body, "Between April 29, 2026 and October 2, 2026")
		assert.Contains(t, body, "8 movies")
		assert.Contains(t, body, "July 20, 2012")
		assert.Contains(t, body, "Binge days")
		assert.Contains(t, body, "366 days")
	})

	t.Run("leaves out the break with a single day of Watches", func(t *testing.T) {
		repo := mocks.NewMockStatsQuerier(t)
		repo.On("GetStreaks", "user-123").Return(types.Streaks{
			StreakDays:        1,
			StreakStart:       date(t, "2024-01-01"),
			StreakEnd:         date(t, "2024-01-01"),
			BusiestDayWatches: 1,
			BusiestDay:        date(t, "2024-01-01"),
		}, nil)

		body := getBody(t, setupStatsApp(NewStatsHandler(repo)), "/stats/streaks")

		assert.Contains(t, body, "Longest streak")
		assert.Contains(t, body, "1 day")
		assert.NotContains(t, body, "Longest break")
	})

	t.Run("shows an empty state without Watches", func(t *testing.T) {
		repo := mocks.NewMockStatsQuerier(t)
		repo.On("GetStreaks", "user-123").Return(types.Streaks{}, nil)

		body := getBody(t, setupStatsApp(NewStatsHandler(repo)), "/stats/streaks")

		assert.Contains(t, body, "No movies seen")
		assert.NotContains(t, body, "Longest streak")
	})
}

func TestGetActorDirectorPairs(t *testing.T) {
	t.Run("links both people of each pair", func(t *testing.T) {
		repo := mocks.NewMockStatsQuerier(t)
		repo.On("GetActorDirectorPairs", "user-123").Return([]types.PersonPair{
			{ActorID: 1, ActorName: "Christian Bale", DirectorID: 3, DirectorName: "Christopher Nolan", Movies: 2},
		}, nil)

		body := getBody(t, setupStatsApp(NewStatsHandler(repo)), "/stats/actor-director-pairs")

		assert.Contains(t, body, `href="/person/christian-bale-1"`)
		assert.Contains(t, body, `href="/person/christopher-nolan-3"`)
	})

	t.Run("shows an empty state without pairs", func(t *testing.T) {
		repo := mocks.NewMockStatsQuerier(t)
		repo.On("GetActorDirectorPairs", "user-123").Return([]types.PersonPair{}, nil)

		body := getBody(t, setupStatsApp(NewStatsHandler(repo)), "/stats/actor-director-pairs")

		assert.Contains(t, body, "No actor and director with more than one movie together")
	})
}

func TestGetOwnProductions(t *testing.T) {
	t.Run("links each actor, with their count", func(t *testing.T) {
		repo := mocks.NewMockStatsQuerier(t)
		repo.On("GetOwnProductions", "user-123").Return([]types.ListItem{
			{ID: "7", Name: "Adam Sandler", Count: 26},
		}, nil)

		body := getBody(t, setupStatsApp(NewStatsHandler(repo)), "/stats/own-productions")

		assert.Contains(t, body, `href="/person/adam-sandler-7"`)
		assert.Contains(t, body, ">26<")
	})

	t.Run("shows an empty state without actors", func(t *testing.T) {
		repo := mocks.NewMockStatsQuerier(t)
		repo.On("GetOwnProductions", "user-123").Return([]types.ListItem{}, nil)

		body := getBody(t, setupStatsApp(NewStatsHandler(repo)), "/stats/own-productions")

		assert.Contains(t, body, "No actor in a movie their own company produced")
	})
}

func TestGetMostWatchedSeries(t *testing.T) {
	t.Run("links each series, with its Watches and movies", func(t *testing.T) {
		repo := mocks.NewMockStatsQuerier(t)
		repo.On("GetMostWatchedSeries", "user-123").Return([]types.SeriesStat{
			{ID: 4, Name: "Harry Potter", Watches: 1024, Movies: 8},
		}, nil)

		body := getBody(t, setupStatsApp(NewStatsHandler(repo)), "/stats/most-watched-series")

		assert.Contains(t, body, `href="/series/harry-potter-4"`)
		assert.Contains(t, body, "1,024 watches, 8 movies")
	})

	t.Run("shows an empty state without watched series", func(t *testing.T) {
		repo := mocks.NewMockStatsQuerier(t)
		repo.On("GetMostWatchedSeries", "user-123").Return([]types.SeriesStat{}, nil)

		body := getBody(t, setupStatsApp(NewStatsHandler(repo)), "/stats/most-watched-series")

		assert.Contains(t, body, "No series seen")
	})
}

// yearOptions returns the values of the year pickers on the page at path
func yearOptions(t *testing.T, app *fiber.App, path string) []string {
	t.Helper()

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(getBody(t, app, path)))
	require.NoError(t, err)

	var options []string

	doc.Find(`select[name="year"] option`).Each(func(_ int, o *goquery.Selection) {
		options = append(options, o.AttrOr("value", ""))
	})

	return options
}

// The pickers run back to the year of the user's first exact Watch, which
// can be before 2012
func TestStatsYearPickers(t *testing.T) {
	var years []string

	for year := time.Now().Year(); year >= 2009; year-- {
		years = append(years, strconv.Itoa(year))
	}

	withAll := append([]string{"All"}, years...)
	empty := []graph.GraphData{}

	tests := []struct {
		path  string
		mock  func(repo *mocks.MockStatsQuerier)
		years []string
	}{
		// Its pickers: ratings and by month, then by weekday, movies by year
		// and cast
		{"/stats", func(repo *mocks.MockStatsQuerier) {}, slices.Concat(years, years, withAll, withAll, withAll)},
		{"/stats/ratings?year=2020", func(repo *mocks.MockStatsQuerier) {
			repo.On("GetRatingsThisYear", "user-123", mock.Anything).Return(empty, nil)
		}, years},
		{"/stats/by-month?year=2020", func(repo *mocks.MockStatsQuerier) {
			repo.On("GetWatchedThisYearByMonth", "user-123", mock.Anything).Return(empty, nil)
		}, years},
		{"/stats/by-weekday?year=All", func(repo *mocks.MockStatsQuerier) {
			repo.On("GetWatchedByWeekday", "user-123", "All").Return(empty, nil)
		}, withAll},
		{"/stats/movies-by-year", func(repo *mocks.MockStatsQuerier) {
			repo.On("GetMoviesByYear", "user-123", "All").Return(empty, nil)
		}, withAll},
		{"/stats/best-of-the-year", func(repo *mocks.MockStatsQuerier) {
			repo.On("GetBestOfTheYear", "user-123", mock.Anything).Return([]types.ListItem{}, nil)
		}, years},
		{"/stats/most-watched-person/cast", func(repo *mocks.MockStatsQuerier) {
			repo.On("GetMostWatchedByJob", "cast", "user-123", "All").Return([]types.ListItem{}, nil)
			repo.On("GetTotalWatchedByJobAndYear", "user-123", "cast", "All").Return([]types.ListItem{}, nil)
		}, withAll},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			InvalidateStatsCache("user-123")

			var repo *mocks.MockStatsQuerier

			if tt.path == "/stats" {
				repo = mockStatsQueries(t, nil)
			} else {
				repo = mocks.NewMockStatsQuerier(t)
				repo.On("FirstWatchYear", "user-123").Return(2009, nil)
				tt.mock(repo)
			}

			app := setupStatsApp(NewStatsHandler(repo))

			assert.Equal(t, tt.years, yearOptions(t, app, tt.path))
		})
	}
}

func TestConstructGraphFromData(t *testing.T) {
	t.Run("returns nil for empty data", func(t *testing.T) {
		assert.Nil(t, constructGraphFromData(nil))
	})

	t.Run("centres a value on its bar, thousands separator included", func(t *testing.T) {
		bars := constructGraphFromData([]graph.GraphData{{Label: "2011", Value: 1902}})

		// A lone bar is 100 wide from x 1, so its middle is at 51. "1,902" is
		// five characters of 8.67 each.
		require.Len(t, bars, 1)
		assert.InDelta(t, 29.325, bars[0].ValueX, 0.001)
	})

	t.Run("scales bars relative to the largest value", func(t *testing.T) {
		bars := constructGraphFromData([]graph.GraphData{
			{Label: "2020", Value: 5},
			{Label: "2021", Value: 10},
		})

		require.Len(t, bars, 2)
		assert.Less(t, bars[0].BarHeight, bars[1].BarHeight)
		assert.Equal(t, 154, bars[1].BarHeight)
	})
}

func TestBestYearLabel(t *testing.T) {
	assert.Equal(t, "", bestYearLabel(nil))
	assert.Equal(t, "", bestYearLabel([]graph.GraphData{{Label: "2020", Value: 0}}))
	// Ties keep the first year with the maximum value
	assert.Equal(t, "2021", bestYearLabel([]graph.GraphData{
		{Label: "2020", Value: 3},
		{Label: "2021", Value: 8},
		{Label: "2022", Value: 8},
	}))
}

func TestStatsYearGraphTitles(t *testing.T) {
	currentYear := time.Now().Format("2006")

	tests := []struct {
		path  string
		mock  func(repo *mocks.MockStatsQuerier)
		title string
	}{
		{
			"/stats/ratings?year=" + currentYear,
			func(repo *mocks.MockStatsQuerier) {
				repo.On("GetRatingsThisYear", "user-123", mock.Anything).Return([]graph.GraphData{}, nil)
			},
			"Ratings this year",
		},
		{
			"/stats/by-month?year=" + currentYear,
			func(repo *mocks.MockStatsQuerier) {
				repo.On("GetWatchedThisYearByMonth", "user-123", mock.Anything).Return([]graph.GraphData{}, nil)
			},
			"Seen this year by month",
		},
		{
			"/stats/by-weekday?year=2020",
			func(repo *mocks.MockStatsQuerier) {
				repo.On("GetWatchedByWeekday", "user-123", mock.Anything).Return([]graph.GraphData{}, nil)
			},
			"Seen 2020 by weekday",
		},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			repo := mocks.NewMockStatsQuerier(t)
			repo.On("FirstWatchYear", "user-123").Return(2009, nil)
			tt.mock(repo)

			body := getBody(t, setupStatsApp(NewStatsHandler(repo)), tt.path)
			assert.Contains(t, body, tt.title)
		})
	}
}

func TestGetHighestRankedPersonByJob(t *testing.T) {
	repo := mocks.NewMockStatsQuerier(t)
	repo.On("GetHighestRankedPersonByJob", "user-123", "director").Return([]types.HighestRated{
		{ID: 1, Name: "Christopher Nolan", WeightedAverageRating: 8.5, Appearances: 4},
	}, nil)

	body := getBody(t, setupStatsApp(NewStatsHandler(repo)), "/stats/highest-ranked-person?job=Director")

	assert.Contains(t, body, "Highest ranked director")
	assert.Contains(t, body, "Christopher Nolan")
}

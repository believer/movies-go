package handlers

import (
	"believer/movies/db/mocks"
	"believer/movies/services/tmdb"
	"believer/movies/types"
	"believer/movies/views"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWatchProviders(t *testing.T) {
	request := func(t *testing.T, tmdbBody string, storedProviders string) (*http.Response, string) {
		t.Helper()

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(tmdbBody))
		}))
		t.Cleanup(srv.Close)
		t.Setenv("TMDB_BASE_URL", srv.URL)

		repo := mocks.NewMockMovieQuerier(t)
		repo.On("GetUserWatchProviders", "user-123").Return(storedProviders, nil)
		repo.On("GetMovieTitleAndImdbID", "456").Return(types.Movie{Title: "Inception", ImdbID: "tt1375666"}, nil)

		app := setupMovieApp(NewMovieHandler(repo, nil, nil))

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/movie/456/watch-providers", nil))
		require.NoError(t, err)

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)

		return resp, string(body)
	}

	t.Run("renders a movie only available on Free", func(t *testing.T) {
		resp, body := request(t, `{"results": {"SE": {"free": [{"provider_name": "SVT Play"}]}}}`, "SVT Play")

		assert.Equal(t, http.StatusOK, resp.StatusCode)

		doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
		require.NoError(t, err)

		providers := doc.Find(".watch-providers")
		require.Equal(t, 1, providers.Length())
		assert.Equal(t, "Free", strings.TrimSpace(providers.Find("h3").Text()))
		assert.Equal(t, "SVT Play", strings.TrimSpace(providers.Find("li").Text()))
		assert.Equal(t, 0, doc.Find("details").Length())
	})

	t.Run("renders a movie only available on Ads", func(t *testing.T) {
		resp, body := request(t, `{"results": {"SE": {"ads": [{"provider_name": "TV4 Play"}]}}}`, "Netflix")

		assert.Equal(t, http.StatusOK, resp.StatusCode)

		doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
		require.NoError(t, err)

		providers := doc.Find("details .watch-providers")
		require.Equal(t, 1, providers.Length())
		assert.Equal(t, "Ads", strings.TrimSpace(providers.Find("h3").Text()))
		assert.Equal(t, "TV4 Play", strings.TrimSpace(providers.Find("li").Text()))
	})

	t.Run("answers nothing for a movie without providers", func(t *testing.T) {
		resp, body := request(t, `{"results": {}}`, "")

		// A 200 with no body replaces the lazy section with nothing,
		// without the browser logging a failed request
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Empty(t, body)

		doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
		require.NoError(t, err)
		assert.Equal(t, 0, doc.Find(".watch-providers").Length())
	})
}

func TestSplitProviders(t *testing.T) {
	names := func(providers []tmdb.Provider) []string {
		var out []string

		for _, p := range providers {
			out = append(out, p.Name)
		}

		return out
	}

	country := tmdb.ProviderCountry{
		Ads:          []tmdb.Provider{{Name: "TV4 Play"}},
		Buy:          []tmdb.Provider{{Name: "Apple TV Store"}, {Name: "Rakuten TV"}, {Name: "SF Anytime"}},
		Free:         []tmdb.Provider{{Name: "SVT Play"}},
		Rent:         []tmdb.Provider{{Name: "SF Anytime"}},
		Subscription: []tmdb.Provider{{Name: "Apple TV"}, {Name: "Netflix"}, {Name: "Viaplay"}},
	}

	mine, others := splitProviders(country, "Netflix,SF Anytime,Apple TV Store,SVT Play")

	assert.Equal(t, []string{"Apple TV Store", "SF Anytime"}, names(mine.Buy))
	assert.Equal(t, []string{"Rakuten TV"}, names(others.Buy))
	assert.Equal(t, []string{"SVT Play"}, names(mine.Free))
	assert.Equal(t, []string{"SF Anytime"}, names(mine.Rent))
	assert.Equal(t, []string{"Netflix"}, names(mine.Subscription))
	// A provider is the user's only when its whole name was saved: the Apple
	// TV subscription isn't Apple TV Store
	assert.Equal(t, []string{"Apple TV", "Viaplay"}, names(others.Subscription))
	assert.Equal(t, []string{"TV4 Play"}, names(others.Ads))
	assert.Empty(t, mine.Ads)
	assert.Empty(t, others.Free)
	assert.Empty(t, others.Rent)
	assert.True(t, mine.Any())
	assert.True(t, others.Any())

	none, all := splitProviders(country, "")

	assert.False(t, none.Any())
	assert.True(t, all.Any())
	assert.False(t, views.WatchProviderCategories{}.Any())
}

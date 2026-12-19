package tmdb

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupServer(t *testing.T, handler http.HandlerFunc) {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	t.Setenv("TMDB_BASE_URL", server.URL)
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestBaseURL(t *testing.T) {
	t.Run("defaults to the TMDB API", func(t *testing.T) {
		t.Setenv("TMDB_BASE_URL", "")

		var requested string

		original := httpClient.Transport
		httpClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			requested = r.URL.Scheme + "://" + r.URL.Host + r.URL.Path

			return &http.Response{
				StatusCode: http.StatusNotFound,
				Body:       http.NoBody,
				Request:    r,
			}, nil
		})
		t.Cleanup(func() { httpClient.Transport = original })

		_, _, err := Client{}.Fetch("tt1375666")

		assert.ErrorIs(t, err, ErrNotFound)
		assert.Equal(t, "https://api.themoviedb.org/3/movie/tt1375666", requested)
	})
}

func TestFetch(t *testing.T) {
	t.Run("returns details and credits", func(t *testing.T) {
		setupServer(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/movie/tt1375666":
				w.Write([]byte(`{"id": 27205, "imdb_id": "tt1375666", "title": "Inception"}`))
			case "/movie/tt1375666/credits":
				w.Write([]byte(`{"cast": [{"id": 6193, "name": "Leonardo DiCaprio"}]}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		})

		details, credits, err := Client{}.Fetch("tt1375666")

		assert.NoError(t, err)
		assert.Equal(t, "Inception", details.Title)
		assert.Equal(t, 27205, details.TmdbId)
		assert.Len(t, credits.Cast, 1)
		assert.Equal(t, "Leonardo DiCaprio", credits.Cast[0].Name)
	})

	t.Run("returns ErrNotFound for unknown movie", func(t *testing.T) {
		setupServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		})

		_, _, err := Client{}.Fetch("tt0000000")

		assert.ErrorIs(t, err, ErrNotFound)
	})

	t.Run("returns error for unexpected status", func(t *testing.T) {
		setupServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		})

		_, _, err := Client{}.Fetch("tt1375666")

		assert.Error(t, err)
		assert.NotErrorIs(t, err, ErrNotFound)
	})

	t.Run("keeps the API key out of request errors", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		server.Close()

		t.Setenv("TMDB_BASE_URL", server.URL)
		t.Setenv("TMDB_API_KEY", "secret-key")

		_, err := New("").Search("inception")

		var urlErr *url.Error

		assert.ErrorAs(t, err, &urlErr)
		assert.NotContains(t, err.Error(), "secret-key")
		assert.Contains(t, err.Error(), "query=inception")
	})
}

func TestSearchYear(t *testing.T) {
	t.Run("searches movies released in the year", func(t *testing.T) {
		var query url.Values

		setupServer(t, func(w http.ResponseWriter, r *http.Request) {
			query = r.URL.Query()
			_, _ = w.Write([]byte(`{"results": [{"id": 27205, "title": "Inception"}]}`))
		})

		result, err := New("").SearchYear("inception", 2010)

		require.NoError(t, err)
		assert.Equal(t, "inception", query.Get("query"))
		assert.Equal(t, "2010", query.Get("year"))
		assert.Equal(t, 27205, result.Results[0].Id)
	})

	t.Run("searches every year without one", func(t *testing.T) {
		var query url.Values

		setupServer(t, func(w http.ResponseWriter, r *http.Request) {
			query = r.URL.Query()
			_, _ = w.Write([]byte(`{"results": []}`))
		})

		_, err := New("").SearchYear("inception", 0)

		require.NoError(t, err)
		assert.False(t, query.Has("year"))
	})
}

func TestWatchProviders(t *testing.T) {
	t.Run("returns empty response when not found", func(t *testing.T) {
		setupServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		})

		providers, err := New("tt1375666").WatchProviders()

		assert.NoError(t, err)
		assert.Empty(t, providers.Results.SE.Buy)
	})
}

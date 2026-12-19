package tmdb

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"
)

var httpClient = &http.Client{
	Timeout: 10 * time.Second,
}

const defaultBaseURL = "https://api.themoviedb.org/3"

// baseURL is the TMDB API, or TMDB_BASE_URL when set, so tests can point the
// app at a stub. It's read per request, after the env files have loaded.
func baseURL() string {
	if u := os.Getenv("TMDB_BASE_URL"); u != "" {
		return u
	}

	return defaultBaseURL
}

// ErrNotFound is returned when TMDB responds with 404.
var ErrNotFound = errors.New("tmdb: not found")

// Client fetches movies from TMDB over HTTP.
type Client struct{}

// Fetch returns a movie's details and credits. The id is an IMDb or TMDB ID.
// It returns ErrNotFound when TMDB doesn't know the movie.
func (Client) Fetch(id string) (MovieDetailsResponse, MovieCreditsResponse, error) {
	t := New(id)

	details, err := t.Movie()

	if err != nil {
		return MovieDetailsResponse{}, MovieCreditsResponse{}, fmt.Errorf("fetch movie %s: %w", id, err)
	}

	credits, err := t.Credits()

	if err != nil {
		return MovieDetailsResponse{}, MovieCreditsResponse{}, fmt.Errorf("fetch credits %s: %w", id, err)
	}

	return details, credits, nil
}

type Tmdb struct {
	ID string
}

func New(id string) *Tmdb {
	return &Tmdb{
		ID: id,
	}
}

func (t *Tmdb) Movie() (MovieDetailsResponse, error) {
	return fetchJSON[MovieDetailsResponse](
		[]string{"movie", t.ID},
		map[string]string{},
	)
}

func (t *Tmdb) Credits() (MovieCreditsResponse, error) {
	return fetchJSON[MovieCreditsResponse](
		[]string{"movie", t.ID, "credits"},
		map[string]string{},
	)
}

func (t *Tmdb) Search(query string) (SearchMovieResponse, error) {
	return t.SearchYear(query, 0)
}

// SearchYear searches movies released in year, or in any year when it is
// zero.
func (t *Tmdb) SearchYear(query string, year int) (SearchMovieResponse, error) {
	params := map[string]string{"query": query}

	if year != 0 {
		params["year"] = strconv.Itoa(year)
	}

	return fetchJSON[SearchMovieResponse]([]string{"search", "movie"}, params)
}

// WatchProviders returns an empty response when TMDB has no providers.
func (t *Tmdb) WatchProviders() (MovieWatchProvidersResponse, error) {
	providers, err := fetchJSON[MovieWatchProvidersResponse](
		[]string{"movie", t.ID, "watch", "providers"},
		map[string]string{},
	)

	if errors.Is(err, ErrNotFound) {
		return MovieWatchProvidersResponse{}, nil
	}

	return providers, err
}

// redactKey hides the api_key in the request URL that transport errors
// include, so the key doesn't reach logs or response bodies.
func redactKey(err error) error {
	var urlErr *url.Error

	if !errors.As(err, &urlErr) {
		return err
	}

	u, parseErr := url.Parse(urlErr.URL)

	if parseErr != nil {
		urlErr.URL = "<unparseable URL>"
		return err
	}

	q := u.Query()

	if q.Get("api_key") != "" {
		q.Set("api_key", "REDACTED")
		u.RawQuery = q.Encode()
		urlErr.URL = u.String()
	}

	return err
}

func fetchJSON[T any](path []string, additionalParams map[string]string) (result T, err error) {
	// Construct URL
	tmdbKey := os.Getenv("TMDB_API_KEY")

	u, err := url.JoinPath(baseURL(), path...)

	if err != nil {
		return result, err
	}

	params := url.Values{
		"api_key": {tmdbKey},
	}

	for k, v := range additionalParams {
		params.Add(k, v)
	}

	u = u + "?" + params.Encode()

	// Fetch data
	resp, err := httpClient.Get(u)

	if err != nil {
		return result, redactKey(err)
	}

	defer func() {
		cerr := resp.Body.Close()

		if err == nil {
			err = cerr
		}
	}()

	if resp.StatusCode == http.StatusNotFound {
		return result, ErrNotFound
	}

	if resp.StatusCode != http.StatusOK {
		return result, fmt.Errorf("TMDB API returned unexpected status code %d: %s", resp.StatusCode, resp.Status)
	}

	// Unmarshal JSON
	body, err := io.ReadAll(resp.Body)

	if err != nil {
		return result, err
	}

	if err := json.Unmarshal(body, &result); err != nil {
		return result, err
	}

	return result, nil
}

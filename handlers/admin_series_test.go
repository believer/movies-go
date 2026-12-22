package handlers

import (
	"believer/movies/db"
	"believer/movies/db/mocks"
	"believer/movies/types"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type adminSeriesTest struct {
	app    *fiber.App
	series *mocks.MockSeriesQuerier
}

// setupAdminSeriesApp signs in user 1 as an admin, with the routes behind
// RequireAdmin as in the router.
func setupAdminSeriesApp(t *testing.T) adminSeriesTest {
	t.Helper()

	series := mocks.NewMockSeriesQuerier(t)
	admin := mocks.NewMockAdminQuerier(t)
	admin.On("IsAdmin", "1").Return(true, nil)

	adminHandler := NewAdminHandler(admin, nil)
	h := NewAdminSeriesHandler(series)

	app := fiber.New()

	app.Use(func(c *fiber.Ctx) error {
		c.Locals("UserId", "1")
		c.Locals("IsAuthenticated", true)
		return c.Next()
	})

	group := app.Group("/admin", adminHandler.RequireAdmin)
	AdminSeriesRoutes(group, h)

	return adminSeriesTest{app, series}
}

func (at adminSeriesTest) request(t *testing.T, method string, path string, form url.Values) (*http.Response, string) {
	t.Helper()

	var body io.Reader

	if form != nil {
		body = strings.NewReader(form.Encode())
	}

	req := httptest.NewRequest(method, path, body)

	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	resp, err := at.app.Test(req)
	require.NoError(t, err)

	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return resp, string(b)
}

var adminTrilogy = types.AdminSeries{
	ID:      1,
	Name:    "The Dark Knight Trilogy",
	Parents: types.ParentSeriesMult{{ID: 3, Name: "Batman"}},
	Movies: types.Movies{
		{ID: 1, Title: "Batman Begins", NumberInSeries: 1},
		{ID: 2, Title: "The Dark Knight", NumberInSeries: 2.5},
	},
}

func TestAdminSearchSeries(t *testing.T) {
	at := setupAdminSeriesApp(t)
	at.series.On("SearchSeries", "knight").Return([]types.Series{{ID: 1, Name: "The Dark Knight Trilogy"}}, nil)

	resp, body := at.request(t, http.MethodGet, "/admin/series?series=knight", nil)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, body, `href="/admin/series/1"`)
	assert.Contains(t, body, "The Dark Knight Trilogy")
}

func TestAdminSeriesNames(t *testing.T) {
	at := setupAdminSeriesApp(t)
	at.series.On("GetSeriesNames").Return([]string{"Batman", "DC"}, nil)

	resp, body := at.request(t, http.MethodGet, "/admin/series/names", nil)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, body, `<datalist id="admin-series-names">`)
	assert.Contains(t, body, `<option value="DC">`)
}

func TestAdminCreateSeries(t *testing.T) {
	t.Run("creates the series and opens it", func(t *testing.T) {
		at := setupAdminSeriesApp(t)
		at.series.On("CreateSeries", "Batman", "DC").Return(4, nil)

		resp, _ := at.request(t, http.MethodPost, "/admin/series", url.Values{"name": {" Batman "}, "parent": {"DC "}})
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "/admin/series/4", resp.Header.Get("HX-Redirect"))
	})

	t.Run("rejects a taken name", func(t *testing.T) {
		at := setupAdminSeriesApp(t)
		at.series.On("CreateSeries", "<b>Batman</b>", "").Return(0, db.ErrSeriesNameTaken)

		resp, body := at.request(t, http.MethodPost, "/admin/series", url.Values{"name": {"<b>Batman</b>"}})
		assert.Equal(t, http.StatusConflict, resp.StatusCode)
		assert.Equal(t, "#admin-series-create-error", resp.Header.Get("HX-Retarget"))
		assert.Equal(t, "innerHTML", resp.Header.Get("HX-Reswap"))
		assert.Equal(t, "A series named &lt;b&gt;Batman&lt;/b&gt; already exists", body)
	})

	t.Run("rejects a blank name", func(t *testing.T) {
		at := setupAdminSeriesApp(t)

		resp, body := at.request(t, http.MethodPost, "/admin/series", url.Values{"name": {"  "}})
		assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		assert.Equal(t, "Enter a series name", body)
	})

	t.Run("rejects itself as its parent", func(t *testing.T) {
		at := setupAdminSeriesApp(t)
		at.series.On("CreateSeries", "Batman", "Batman").Return(0, db.ErrSeriesLoop)

		resp, body := at.request(t, http.MethodPost, "/admin/series", url.Values{"name": {"Batman"}, "parent": {"Batman"}})
		assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		assert.Equal(t, "Batman is this series or one of its child series", body)
	})
}

func TestAdminGetSeries(t *testing.T) {
	t.Run("shows the series", func(t *testing.T) {
		at := setupAdminSeriesApp(t)
		at.series.On("GetAdminSeries", 1).Return(adminTrilogy, nil)

		resp, body := at.request(t, http.MethodGet, "/admin/series/1", nil)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, body, `href="/series/the-dark-knight-trilogy-1"`)
		assert.Contains(t, body, `href="/admin/series/3"`)
		assert.Contains(t, body, "Batman Begins")
		assert.Contains(t, body, `value="2.5"`)
		assert.Contains(t, body, `hx-get="/admin/series/names"`)
		// It has movies and a parent, so it can't be deleted
		assert.NotContains(t, body, "Delete series")
	})

	t.Run("offers to delete an empty series", func(t *testing.T) {
		at := setupAdminSeriesApp(t)
		at.series.On("GetAdminSeries", 2).Return(types.AdminSeries{ID: 2, Name: "Empty"}, nil)

		_, body := at.request(t, http.MethodGet, "/admin/series/2", nil)
		assert.Contains(t, body, "Delete series")
	})

	t.Run("answers 404 for an unknown series", func(t *testing.T) {
		at := setupAdminSeriesApp(t)
		at.series.On("GetAdminSeries", 999).Return(types.AdminSeries{}, sql.ErrNoRows)

		resp, _ := at.request(t, http.MethodGet, "/admin/series/999", nil)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

// expectManage expects the series to be read again for the manage section
// a change answers with.
func (at adminSeriesTest) expectManage() {
	at.series.On("GetAdminSeries", 1).Return(adminTrilogy, nil)
}

func TestAdminRenameSeries(t *testing.T) {
	t.Run("renames the series", func(t *testing.T) {
		at := setupAdminSeriesApp(t)
		at.series.On("RenameSeries", 1, "The Dark Knight Saga").Return(nil)

		resp, _ := at.request(t, http.MethodPut, "/admin/series/1", url.Values{"name": {"The Dark Knight Saga"}})
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "true", resp.Header.Get("HX-Refresh"))
	})

	t.Run("rejects a taken name", func(t *testing.T) {
		at := setupAdminSeriesApp(t)
		at.series.On("RenameSeries", 1, "Batman").Return(db.ErrSeriesNameTaken)

		resp, body := at.request(t, http.MethodPut, "/admin/series/1", url.Values{"name": {"Batman"}})
		assert.Equal(t, http.StatusConflict, resp.StatusCode)
		assert.Equal(t, "#admin-series-name-error", resp.Header.Get("HX-Retarget"))
		assert.Equal(t, "A series named Batman already exists", body)
	})
}

func TestAdminDeleteSeries(t *testing.T) {
	t.Run("deletes the series and returns to the admin area", func(t *testing.T) {
		at := setupAdminSeriesApp(t)
		at.series.On("DeleteSeries", 2).Return(nil)

		resp, _ := at.request(t, http.MethodDelete, "/admin/series/2", nil)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "/admin", resp.Header.Get("HX-Redirect"))
	})

	t.Run("keeps a series that isn't empty", func(t *testing.T) {
		at := setupAdminSeriesApp(t)
		at.series.On("DeleteSeries", 1).Return(db.ErrSeriesNotEmpty)

		resp, _ := at.request(t, http.MethodDelete, "/admin/series/1", nil)
		assert.Equal(t, http.StatusConflict, resp.StatusCode)
		assert.Equal(t, "#admin-series-delete-error", resp.Header.Get("HX-Retarget"))
	})
}

func TestAdminSeriesParents(t *testing.T) {
	t.Run("adds a parent", func(t *testing.T) {
		at := setupAdminSeriesApp(t)
		at.series.On("AddSeriesParent", 1, "DC").Return(nil)
		at.expectManage()

		resp, _ := at.request(t, http.MethodPost, "/admin/series/1/parents", url.Values{"parent": {"DC"}})
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("rejects a loop", func(t *testing.T) {
		at := setupAdminSeriesApp(t)
		at.series.On("AddSeriesParent", 1, "Batman Begins").Return(db.ErrSeriesLoop)

		resp, body := at.request(t, http.MethodPost, "/admin/series/1/parents", url.Values{"parent": {"Batman Begins"}})
		assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		assert.Equal(t, "#admin-series-parent-error", resp.Header.Get("HX-Retarget"))
		assert.Equal(t, "Batman Begins is this series or one of its child series", body)
	})

	t.Run("removes a parent", func(t *testing.T) {
		at := setupAdminSeriesApp(t)
		at.series.On("RemoveSeriesParent", 1, 3).Return(nil)
		at.expectManage()

		resp, _ := at.request(t, http.MethodDelete, "/admin/series/1/parents/3", nil)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})
}

func TestAdminSeriesMovies(t *testing.T) {
	t.Run("finds movies to add", func(t *testing.T) {
		at := setupAdminSeriesApp(t)
		at.series.On("SearchMoviesToAdd", 1, "dark knight").Return(types.Movies{
			{ID: 5, Title: "The Dark Knight Rises"},
			{ID: 2, Title: "The Dark Knight"},
		}, nil)

		resp, body := at.request(t, http.MethodGet, "/admin/series/1/movies?search=dark+knight", nil)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, body, "The Dark Knight Rises")
		// One form adds them all
		assert.Equal(t, 1, strings.Count(body, `hx-post="/admin/series/1/movies"`))
		assert.Contains(t, body, `name="movie_id" value="5"`)
		assert.Contains(t, body, `name="movie_id" value="2"`)
		assert.Contains(t, body, "Add movies")
	})

	t.Run("adds the movies given a number", func(t *testing.T) {
		at := setupAdminSeriesApp(t)
		at.series.On("AddMoviesToSeries", 1, []db.MovieNumber{{MovieID: 5, Number: 3.5}, {MovieID: 7, Number: 4}}).Return(nil)
		at.expectManage()

		resp, _ := at.request(t, http.MethodPost, "/admin/series/1/movies", url.Values{
			"movie_id": {"5", "6", "7"},
			"number":   {"3.5", " ", "4"},
		})
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("rejects movies without a number", func(t *testing.T) {
		at := setupAdminSeriesApp(t)

		resp, body := at.request(t, http.MethodPost, "/admin/series/1/movies", url.Values{"movie_id": {"5", "6"}, "number": {"", ""}})
		assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		assert.Equal(t, "#admin-series-movie-error", resp.Header.Get("HX-Retarget"))
		assert.Equal(t, "Enter a number in the series for each movie", body)
		at.series.AssertNotCalled(t, "AddMoviesToSeries", mock.Anything, mock.Anything)
	})

	t.Run("rejects a movie already in the series", func(t *testing.T) {
		at := setupAdminSeriesApp(t)
		at.series.On("AddMoviesToSeries", 1, []db.MovieNumber{{MovieID: 1, Number: 4}}).Return(db.ErrAlreadyInSeries)

		resp, body := at.request(t, http.MethodPost, "/admin/series/1/movies", url.Values{"movie_id": {"1"}, "number": {"4"}})
		assert.Equal(t, http.StatusConflict, resp.StatusCode)
		assert.Equal(t, "#admin-series-movie-error", resp.Header.Get("HX-Retarget"))
		assert.Equal(t, "A movie is already in the series. Change its number instead.", body)
	})

	t.Run("rejects a number that isn't one", func(t *testing.T) {
		at := setupAdminSeriesApp(t)

		resp, body := at.request(t, http.MethodPost, "/admin/series/1/movies", url.Values{"movie_id": {"1", "2"}, "number": {"1", "two"}})
		assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		assert.Equal(t, "Enter a number in the series for each movie", body)
		at.series.AssertNotCalled(t, "AddMoviesToSeries", mock.Anything, mock.Anything)
	})

	t.Run("rejects movies and numbers that don't pair up", func(t *testing.T) {
		at := setupAdminSeriesApp(t)

		resp, body := at.request(t, http.MethodPost, "/admin/series/1/movies", url.Values{"movie_id": {"1", "x"}, "number": {"1", "2"}})
		assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		assert.Equal(t, "Pick a movie to add", body)

		resp, body = at.request(t, http.MethodPost, "/admin/series/1/movies", url.Values{"movie_id": {"1"}, "number": {"1", "2"}})
		assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		assert.Equal(t, "Pick a movie to add", body)
		at.series.AssertNotCalled(t, "AddMoviesToSeries", mock.Anything, mock.Anything)
	})

	t.Run("changes a movie's number", func(t *testing.T) {
		at := setupAdminSeriesApp(t)
		at.series.On("SetMovieNumber", 1, 2, 0.0).Return(nil)
		at.expectManage()

		resp, _ := at.request(t, http.MethodPut, "/admin/series/1/movies/2", url.Values{"number": {"0"}})
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("removes a movie", func(t *testing.T) {
		at := setupAdminSeriesApp(t)
		at.series.On("RemoveMovieFromSeries", 1, 2).Return(nil)
		at.expectManage()

		resp, _ := at.request(t, http.MethodDelete, "/admin/series/1/movies/2", nil)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})
}

// The series mock has no expectations, so a handler that reached the
// repository with a bad ID would fail the test
func TestAdminSeriesBadIDs(t *testing.T) {
	routes := []struct{ method, path string }{
		{http.MethodGet, "/admin/series/%s"},
		{http.MethodPut, "/admin/series/%s"},
		{http.MethodDelete, "/admin/series/%s"},
		{http.MethodPost, "/admin/series/%s/parents"},
		{http.MethodDelete, "/admin/series/%s/parents/1"},
		{http.MethodDelete, "/admin/series/1/parents/%s"},
		{http.MethodGet, "/admin/series/%s/movies"},
		{http.MethodPost, "/admin/series/%s/movies"},
		{http.MethodPut, "/admin/series/%s/movies/1"},
		{http.MethodPut, "/admin/series/1/movies/%s"},
		{http.MethodDelete, "/admin/series/%s/movies/1"},
		{http.MethodDelete, "/admin/series/1/movies/%s"},
	}

	for _, route := range routes {
		for _, bad := range []string{"foo", "2147483648"} {
			path := fmt.Sprintf(route.path, bad)

			t.Run(route.method+" "+path, func(t *testing.T) {
				resp, _ := setupAdminSeriesApp(t).request(t, route.method, path, url.Values{"name": {"Batman"}, "number": {"1"}})

				assert.Equal(t, http.StatusNotFound, resp.StatusCode)
			})
		}
	}
}

package handlers

import (
	"believer/movies/db/mocks"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRequestHelpersAuthenticated(t *testing.T) {
	app := fiber.New()

	app.Use(func(c *fiber.Ctx) error {
		c.Locals("UserId", "user-123")
		c.Locals("IsAuthenticated", true)
		return c.Next()
	})

	app.Get("/test", func(c *fiber.Ctx) error {
		req := NewRequest(c)

		assert.Equal(t, "user-123", req.UserID())
		assert.True(t, req.IsAuthenticated())
		assert.Equal(t, "2024", req.Year())
		assert.Equal(t, 2, req.Page())
		assert.Equal(t, 50, req.Offset())
		assert.Equal(t, "custom", req.QueryDefault("other", "fallback"))
		assert.Equal(t, "fallback2", req.QueryDefault("missing", "fallback2"))

		return c.SendStatus(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/test?year=2024&page=2&other=custom", nil)
	resp, err := app.Test(req)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestRequestHelpersUnauthenticated(t *testing.T) {
	app := fiber.New()

	app.Get("/test-unauth", func(c *fiber.Ctx) error {
		req := NewRequest(c)

		assert.Equal(t, "", req.UserID())
		assert.False(t, req.IsAuthenticated())
		assert.Equal(t, "All", req.Year())
		assert.Equal(t, 1, req.Page())
		assert.Equal(t, 0, req.Offset())

		return c.SendStatus(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/test-unauth", nil)
	resp, err := app.Test(req)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestRequestYears(t *testing.T) {
	thisYear := strconv.Itoa(time.Now().Year())

	t.Run("runs back to the user's first exact Watch's year, with All first or without", func(t *testing.T) {
		repo := mocks.NewMockWatchYearsQuerier(t)
		repo.On("FirstWatchYear", "user-123").Return(2009, nil)

		app := fiber.New()
		app.Use(func(c *fiber.Ctx) error {
			c.Locals("UserId", "user-123")
			return c.Next()
		})
		app.Get("/", func(c *fiber.Ctx) error {
			req := NewRequest(c)

			years, err := req.Years(repo)
			require.NoError(t, err)
			assert.Equal(t, thisYear, years[0])
			assert.Equal(t, "2009", years[len(years)-1])

			withAll, err := req.YearsWithAll(repo)
			require.NoError(t, err)
			assert.Equal(t, append([]string{"All"}, years...), withAll)

			return c.SendStatus(http.StatusOK)
		})

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("fails with the query", func(t *testing.T) {
		repo := mocks.NewMockWatchYearsQuerier(t)
		repo.On("FirstWatchYear", "user-123").Return(0, sql.ErrConnDone)

		app := fiber.New()
		app.Use(func(c *fiber.Ctx) error {
			c.Locals("UserId", "user-123")
			return c.Next()
		})
		app.Get("/", func(c *fiber.Ctx) error {
			_, err := NewRequest(c).YearsWithAll(repo)
			return err
		})

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/", nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	})
}

func TestRequestPageBelowOne(t *testing.T) {
	app := fiber.New()

	app.Get("/test-page", func(c *fiber.Ctx) error {
		req := NewRequest(c)

		assert.Equal(t, 1, req.Page())
		assert.Equal(t, 0, req.Offset())

		return c.SendStatus(http.StatusOK)
	})

	for _, page := range []string{"0", "-3"} {
		t.Run(page, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/test-page?page="+page, nil)
			resp, err := app.Test(req)
			assert.NoError(t, err)
			assert.Equal(t, http.StatusOK, resp.StatusCode)
		})
	}
}

func TestRequestAccepts(t *testing.T) {
	tests := []struct {
		accept string
		want   bool
	}{
		{"text/plain", true},
		{"text/plain; charset=utf-8", true},
		{"text/html, text/plain;q=0.9", true},
		{"Text/Plain", true},
		{"application/json", false},
		{"", false},
		{"*/*", false},
		{"text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8", false},
	}

	for _, tc := range tests {
		t.Run(tc.accept, func(t *testing.T) {
			app := fiber.New()

			app.Get("/test-accepts", func(c *fiber.Ctx) error {
				assert.Equal(t, tc.want, NewRequest(c).Accepts("text/plain"))
				return c.SendStatus(http.StatusOK)
			})

			req := httptest.NewRequest(http.MethodGet, "/test-accepts", nil)
			req.Header.Set("Accept", tc.accept)
			resp, err := app.Test(req)
			assert.NoError(t, err)
			assert.Equal(t, http.StatusOK, resp.StatusCode)
		})
	}
}

// A huge page would overflow the offset into a negative one
func TestRequestPageCapped(t *testing.T) {
	app := fiber.New()

	app.Get("/test-page", func(c *fiber.Ctx) error {
		req := NewRequest(c)

		assert.Equal(t, maxPage, req.Page())
		assert.Positive(t, req.Offset())

		return c.SendStatus(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/test-page?page=9223372036854775807", nil)
	resp, err := app.Test(req)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestRequestParamID(t *testing.T) {
	app := fiber.New()

	read := func(c *fiber.Ctx, n int, err error) error {
		if err != nil {
			return err
		}

		return c.SendString(strconv.Itoa(n))
	}

	app.Get("/id/:id", func(c *fiber.Ctx) error {
		id, err := NewRequest(c).ParamID("id")
		return read(c, id, err)
	})
	app.Get("/number/:n", func(c *fiber.Ctx) error {
		n, err := NewRequest(c).ParamNumber("n")
		return read(c, n, err)
	})

	for _, tc := range []struct {
		path string
		want int
		ok   bool
	}{
		{"/id/42", 42, true},
		{"/id/hugh-jackman-6968", 6968, true},
		{"/id/2147483647", 2147483647, true},
		{"/id/foo", 0, false},
		{"/id/0", 0, false},
		{"/id/heat-0", 0, false},
		{"/id/2147483648", 0, false},
		{"/id/99999999999999999999", 0, false},
		{"/number/2011", 2011, true},
		// A number has no self-healing URL
		{"/number/year-2011", 0, false},
		{"/number/-4", 0, false},
		{"/number/abc", 0, false},
		{"/number/2147483648", 0, false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			resp, err := app.Test(httptest.NewRequest(http.MethodGet, tc.path, nil))
			require.NoError(t, err)

			if !tc.ok {
				assert.Equal(t, http.StatusNotFound, resp.StatusCode)
				return
			}

			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			assert.Equal(t, http.StatusOK, resp.StatusCode)
			assert.Equal(t, strconv.Itoa(tc.want), string(body))
		})
	}
}

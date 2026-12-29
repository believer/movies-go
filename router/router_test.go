package router

import (
	"believer/movies/db"
	"believer/movies/db/dbtest"
	h "believer/movies/handlers"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// publicRoutes are the routes anonymous users may reach. Every other route
// must reject an anonymous request. Making a route public means adding it
// here.
var publicRoutes = map[string]bool{
	"GET /health": true,
	"GET /":       true,

	"GET /login":   true,
	"POST /login":  true,
	"POST /logout": true,
	"GET /signup":  true,
	"POST /signup": true,

	"GET /watchlist/":                  true,
	"GET /watchlist/movies":            true,
	"GET /watchlist/unreleased-movies": true,

	"GET /movie/":                true,
	"GET /movie/imdb":            true,
	"GET /movie/:id":             true,
	"GET /movie/:imdbId/awards":  true,
	"GET /movie/:id/seen/others": true,
	"GET /movie/:id/lists":       true,

	"GET /year/":      true,
	"GET /year/:year": true,

	"GET /person/":    true,
	"GET /person/:id": true,

	"GET /genre/":      true,
	"GET /genre/stats": true,
	"GET /genre/:id":   true,

	"GET /language/":      true,
	"GET /language/stats": true,
	"GET /language/:id":   true,

	"GET /production-company/":      true,
	"GET /production-company/stats": true,
	"GET /production-company/:id":   true,

	"GET /production-country/":      true,
	"GET /production-country/stats": true,
	"GET /production-country/:id":   true,

	"GET /awards/":           true,
	"GET /awards/:awards":    true,
	"GET /awards/year/:year": true,

	"GET /rating/":        true,
	"GET /rating/:rating": true,

	"GET /stats/":                         true,
	"GET /stats/ratings":                  true,
	"GET /stats/wilhelm-scream":           true,
	"GET /stats/ratings/:year":            true,
	"GET /stats/by-month":                 true,
	"GET /stats/by-weekday":               true,
	"GET /stats/movies-by-year":           true,
	"GET /stats/highest-ranked-person":    true,
	"GET /stats/best-of-the-year":         true,
	"GET /stats/most-watched-person/:job": true,
	"GET /stats/seen-with":                true,
	"GET /stats/hot-takes":                true,
	"GET /stats/streaks":                  true,
	"GET /stats/actor-director-pairs":     true,
	"GET /stats/own-productions":          true,
	"GET /stats/most-watched-series":      true,

	"GET /series/:id": true,

	"GET /now-playing/": true,

	"GET /list/":    true,
	"GET /list/:id": true,
}

var pathParam = regexp.MustCompile(`:[^/]+`)

// TestNonPublicRoutesRequireLogin sends every route outside publicRoutes an
// anonymous request and expects a 401, or for pages a redirect to the start
// page or the login page. It runs with a nil db.Client, so a guarded handler must
// reject the request before it touches a repository; one that doesn't panics
// into a 500 and fails the test.
func TestNonPublicRoutesRequireLogin(t *testing.T) {
	app := fiber.New()
	app.Use(recover.New())
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("IsAuthenticated", false)
		c.Locals("UserId", "1")
		return c.Next()
	})

	SetupRoutes(app)

	registered := map[string]bool{}

	for _, route := range app.GetRoutes(true) {
		// Fiber adds a HEAD route for each GET route, served by the same handler
		if route.Method == http.MethodHead {
			continue
		}

		key := route.Method + " " + route.Path
		registered[key] = true

		if publicRoutes[key] {
			continue
		}

		t.Run(key, func(t *testing.T) {
			path := pathParam.ReplaceAllString(route.Path, "1")
			req := httptest.NewRequest(route.Method, path, nil)
			resp, err := app.Test(req)

			assert.NoError(t, err)

			hint := "%s doesn't reject anonymous requests; if it's meant to be public, add it to publicRoutes"

			if resp.StatusCode == fiber.StatusFound {
				assert.Contains(t, []string{"/", "/login"}, resp.Header.Get("Location"), hint, key)
			} else {
				assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode, hint, key)
			}
		})
	}

	for key := range publicRoutes {
		assert.True(t, registered[key], "public route %q is not registered", key)
	}
}

// idParam matches the path parameters that hold a row's ID
var idParam = regexp.MustCompile(`:(id|seenId|movieId|parentId)\b`)

// notIDRoutes have an :id that isn't a numeric ID, or can't run without a
// database. RequireAdmin looks the user up, so the admin handlers' tests
// send them bad IDs instead: TestAdminBadIDs and TestAdminSeriesBadIDs.
var notIDRoutes = regexp.MustCompile(`^(GET /production-country/:id|\w+ /admin/|PATCH /movie/:id$)`)

// TestBadIDsAreNotFound sends every route with a numeric path parameter a
// value that can't be a row's: not a number, or past the integer range. Like
// TestNonPublicRoutesRequireLogin it runs with a nil db.Client, so a handler
// must reject the value before it touches a repository.
func TestBadIDsAreNotFound(t *testing.T) {
	app := fiber.New()
	app.Use(recover.New())
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("IsAuthenticated", true)
		c.Locals("UserId", "1")
		return c.Next()
	})

	SetupRoutes(app)

	// Routes that read a number other than an ID
	numbered := map[string]string{
		"GET /year/:year":          ":year",
		"GET /awards/:awards":      ":awards",
		"GET /awards/year/:year":   ":year",
		"GET /stats/ratings/:year": ":year",
	}
	tested := map[string]bool{}

	for _, route := range app.GetRoutes(true) {
		key := route.Method + " " + route.Path

		if route.Method == http.MethodHead || notIDRoutes.MatchString(key) {
			continue
		}

		params := idParam.FindAllString(route.Path, -1)

		if param, ok := numbered[key]; ok {
			params = append(params, param)
		}

		for _, param := range params {
			for _, bad := range []string{"foo", "2147483648"} {
				path := strings.Replace(route.Path, param, bad, 1)
				path = pathParam.ReplaceAllString(path, "1")

				t.Run(route.Method+" "+path, func(t *testing.T) {
					resp, err := app.Test(httptest.NewRequest(route.Method, path, nil))

					assert.NoError(t, err)
					assert.Equal(t, fiber.StatusNotFound, resp.StatusCode)
				})
			}
		}

		tested[key] = len(params) > 0
	}

	// The routes the issue (#334) named, so a renamed parameter can't skip them
	for _, key := range []string{
		"GET /series/:id", "GET /person/:id", "GET /genre/:id", "GET /language/:id",
		"GET /production-company/:id", "GET /movie/:id/lists", "GET /year/:year",
		"GET /awards/:awards", "GET /awards/year/:year", "GET /stats/ratings/:year",
		"POST /movie/:id/rating", "PUT /now-playing/:id",
	} {
		assert.True(t, tested[key], "%s isn't tested", key)
	}
}

// requireAdmin identifies RequireAdmin among a route's handlers: a method
// value's code is the same whichever handler it's bound to.
var requireAdmin = reflect.ValueOf((&h.AdminHandler{}).RequireAdmin).Pointer()

// isAdminRoute reports whether the route is behind RequireAdmin: every route
// under /admin, whose group adds it, and the routes that list it themselves.
func isAdminRoute(route fiber.Route) bool {
	if route.Path == "/admin" || strings.HasPrefix(route.Path, "/admin/") {
		return true
	}

	for _, handler := range route.Handlers {
		if reflect.ValueOf(handler).Pointer() == requireAdmin {
			return true
		}
	}

	return false
}

// TestAdminRoutesForbidOtherUsers sends every admin route a request from a
// logged-in user who isn't an admin and expects a 403: they're logged in, so
// a 401's "log in" would be wrong. RequireAdmin reads the role from the test
// database, and turns the user away before any other handler runs.
func TestAdminRoutesForbidOtherUsers(t *testing.T) {
	conn := dbtest.Open(t)
	dbtest.Truncate(t, conn, "user")

	var userID string
	require.NoError(t, conn.Get(&userID, `INSERT INTO "user" (username, password_hash, name) VALUES ('ada', '', 'Ada') RETURNING id`))

	previous := db.Client
	db.Client = conn
	t.Cleanup(func() { db.Client = previous })

	app := fiber.New()
	app.Use(recover.New())
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("IsAuthenticated", true)
		c.Locals("UserId", userID)
		return c.Next()
	})

	SetupRoutes(app)

	tested := map[string]bool{}

	for _, route := range app.GetRoutes(true) {
		if route.Method == http.MethodHead || !isAdminRoute(route) {
			continue
		}

		key := route.Method + " " + route.Path
		tested[key] = true

		t.Run(key, func(t *testing.T) {
			path := pathParam.ReplaceAllString(route.Path, "1")
			resp, err := app.Test(httptest.NewRequest(route.Method, path, nil))

			require.NoError(t, err)
			assert.Equal(t, fiber.StatusForbidden, resp.StatusCode)
		})
	}

	// Both ways a route gets RequireAdmin are found
	assert.True(t, tested["GET /admin/"], "GET /admin/ isn't tested")
	assert.True(t, tested["PATCH /movie/:id"], "PATCH /movie/:id isn't tested")
}

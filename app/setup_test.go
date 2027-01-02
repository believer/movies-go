package app

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A handler's error text can hold SQL, internal paths or secrets. The client
// gets a generic 500 body; the error only reaches the server log.
func TestErrorHandlerDoesNotLeakHandlerErrors(t *testing.T) {
	app := newApp()
	app.Get("/boom", func(c *fiber.Ctx) error {
		return errors.New("sentinel: postgres://admin:password@localhost/movies")
	})

	resp, err := app.Test(httptest.NewRequest("GET", "/boom", nil))
	assert.NoError(t, err)

	body, err := io.ReadAll(resp.Body)
	assert.NoError(t, err)

	assert.Equal(t, fiber.StatusInternalServerError, resp.StatusCode)
	assert.NotContains(t, string(body), "sentinel")
	assert.Equal(t, "Internal Server Error", string(body))
}

// Fiber errors describe a deliberate response, so they keep their status and
// message.
func TestErrorHandlerKeepsFiberErrors(t *testing.T) {
	app := newApp()
	app.Get("/missing", func(c *fiber.Ctx) error {
		return fiber.ErrNotFound
	})

	resp, err := app.Test(httptest.NewRequest("GET", "/missing", nil))
	assert.NoError(t, err)

	body, err := io.ReadAll(resp.Body)
	assert.NoError(t, err)

	assert.Equal(t, fiber.StatusNotFound, resp.StatusCode)
	assert.Equal(t, "Not Found", string(body))
}

// A page goes out compressed to a client that accepts it, and as it is to
// one that doesn't
func TestCompressesResponses(t *testing.T) {
	page := strings.Repeat("<li>The Dark Knight</li>", 100)
	app := newApp()
	app.Get("/", func(c *fiber.Ctx) error {
		c.Type("html")

		return c.SendString(page)
	})

	t.Run("accepts gzip", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set(fiber.HeaderAcceptEncoding, "gzip")

		resp, err := app.Test(req)
		require.NoError(t, err)

		assert.Equal(t, "gzip", resp.Header.Get(fiber.HeaderContentEncoding))
		assert.Contains(t, resp.Header.Get(fiber.HeaderVary), fiber.HeaderAcceptEncoding)

		body, err := gzip.NewReader(resp.Body)
		require.NoError(t, err)

		decoded, err := io.ReadAll(body)
		require.NoError(t, err)

		assert.Equal(t, page, string(decoded))
	})

	t.Run("accepts none", func(t *testing.T) {
		resp, err := app.Test(httptest.NewRequest("GET", "/", nil))
		require.NoError(t, err)

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)

		assert.Empty(t, resp.Header.Get(fiber.HeaderContentEncoding))
		assert.Equal(t, page, string(body))
	})
}

func newAuthApp(t *testing.T) *fiber.App {
	t.Helper()

	return newAuthAppWithEnv(t, "")
}

func newAuthAppWithEnv(t *testing.T, appEnv string) *fiber.App {
	t.Helper()
	t.Setenv("ADMIN_SECRET", "test-secret")

	app := newApp()
	app.Use(recover.New())
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("AppEnv", appEnv)

		return c.Next()
	})
	app.Use(authenticate)
	app.Get("/*", func(c *fiber.Ctx) error {
		return c.SendString(fmt.Sprintf("%v %v", c.Locals("IsAuthenticated"), c.Locals("UserId")))
	})

	return app
}

func signToken(t *testing.T, claims jwt.MapClaims, secret string) string {
	t.Helper()

	return signTokenWith(t, jwt.SigningMethodHS256, claims, secret)
}

func signTokenWith(t *testing.T, method jwt.SigningMethod, claims jwt.MapClaims, secret string) string {
	t.Helper()

	token, err := jwt.NewWithClaims(method, claims).SignedString([]byte(secret))
	assert.NoError(t, err)

	return token
}

func requestWithToken(t *testing.T, app *fiber.App, token string) (*http.Response, string) {
	t.Helper()

	return requestPathWithToken(t, app, "/", token)
}

func requestPathWithToken(t *testing.T, app *fiber.App, path string, token string) (*http.Response, string) {
	t.Helper()

	req := httptest.NewRequest("GET", path, nil)
	req.AddCookie(&http.Cookie{Name: "token", Value: token})

	resp, err := app.Test(req)
	require.NoError(t, err)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return resp, string(body)
}

func tokenCookie(t *testing.T, resp *http.Response) *http.Cookie {
	t.Helper()

	for _, cookie := range resp.Cookies() {
		if cookie.Name == "token" {
			return cookie
		}
	}

	t.Fatalf("no token cookie in Set-Cookie header: %q", resp.Header.Get(fiber.HeaderSetCookie))

	return nil
}

func TestAuthenticateAcceptsValidToken(t *testing.T) {
	app := newAuthApp(t)
	token := signToken(t, jwt.MapClaims{
		"id":  "42",
		"exp": time.Now().Add(time.Hour).Unix(),
	}, "test-secret")

	resp, body := requestWithToken(t, app, token)

	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
	assert.Equal(t, "true 42", body)
	assert.Empty(t, resp.Header.Get(fiber.HeaderSetCookie))
}

func TestAuthenticateAuthorizationHeader(t *testing.T) {
	app := newAuthApp(t)

	t.Run("accepts valid bearer token", func(t *testing.T) {
		token := signToken(t, jwt.MapClaims{
			"id":  "42",
			"exp": time.Now().Add(time.Hour).Unix(),
		}, "test-secret")

		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set(fiber.HeaderAuthorization, "Bearer "+token)

		resp, err := app.Test(req)
		require.NoError(t, err)

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)
		assert.Equal(t, "true 42", string(body))
		assert.Empty(t, resp.Header.Get(fiber.HeaderSetCookie))
	})

	t.Run("ignores invalid bearer token without clearing cookie", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set(fiber.HeaderAuthorization, "Bearer not-a-token")

		resp, err := app.Test(req)
		require.NoError(t, err)

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)
		assert.Equal(t, "false 1", string(body))
		assert.Empty(t, resp.Header.Get(fiber.HeaderSetCookie))
	})
}

// A token that doesn't validate counts as logged out, and its cookie is
// cleared so the browser stops sending it
func TestAuthenticateTreatsInvalidTokenAsLoggedOut(t *testing.T) {
	tests := []struct {
		name   string
		claims jwt.MapClaims
		secret string
	}{
		{"expired", jwt.MapClaims{"id": "42", "exp": time.Now().Add(-time.Hour).Unix()}, "test-secret"},
		{"signed with another secret", jwt.MapClaims{"id": "42"}, "other-secret"},
		{"missing id claim", jwt.MapClaims{"exp": time.Now().Add(time.Hour).Unix()}, "test-secret"},
		{"non-string id claim", jwt.MapClaims{"id": 42}, "test-secret"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := newAuthApp(t)
			resp, body := requestWithToken(t, app, signToken(t, tt.claims, tt.secret))

			assert.Equal(t, fiber.StatusOK, resp.StatusCode)
			assert.Equal(t, "false 1", body)
			assert.Contains(t, resp.Header.Get(fiber.HeaderSetCookie), "token=;")
		})
	}

	// The login form signs with HS256 alone
	t.Run("signed with HS384", func(t *testing.T) {
		app := newAuthApp(t)
		token := signTokenWith(t, jwt.SigningMethodHS384, jwt.MapClaims{
			"id":  "42",
			"exp": time.Now().Add(time.Hour).Unix(),
		}, "test-secret")
		resp, body := requestWithToken(t, app, token)

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)
		assert.Equal(t, "false 1", body)
	})

	t.Run("malformed", func(t *testing.T) {
		app := newAuthApp(t)
		resp, body := requestWithToken(t, app, "not-a-token")

		assert.Equal(t, fiber.StatusOK, resp.StatusCode)
		assert.Equal(t, "false 1", body)
		assert.Contains(t, resp.Header.Get(fiber.HeaderSetCookie), "token=;")
	})
}

// Clearing an invalid or expired token cookie on a nested path must set
// Path=/ so the browser replaces the root-scoped cookie rather than writing a
// second cookie scoped to the nested directory.
func TestAuthenticateClearsInvalidTokenOnNestedPath(t *testing.T) {
	expiredToken := signToken(t, jwt.MapClaims{
		"id":  "42",
		"exp": time.Now().Add(-time.Hour).Unix(),
	}, "test-secret")

	tests := []struct {
		name       string
		appEnv     string
		token      string
		wantSecure bool
	}{
		{"expired token in production", "production", expiredToken, true},
		{"expired token in development", "development", expiredToken, false},
		{"malformed token when AppEnv is unset", "", "not-a-token", true},
		{"malformed token in development", "development", "not-a-token", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := newAuthAppWithEnv(t, tt.appEnv)
			resp, body := requestPathWithToken(t, app, "/movie/inception-1", tt.token)

			assert.Equal(t, fiber.StatusOK, resp.StatusCode)
			assert.Equal(t, "false 1", body)

			cookie := tokenCookie(t, resp)
			assert.Empty(t, cookie.Value)
			assert.Equal(t, "/", cookie.Path)
			assert.True(t, cookie.HttpOnly)
			assert.Equal(t, tt.wantSecure, cookie.Secure)
			assert.True(t, cookie.Expires.Before(time.Now()))
		})
	}
}

// Tokens are signed with ADMIN_SECRET, so without one anyone could sign a
// token for any user
func TestCheckEnv(t *testing.T) {
	t.Run("refuses an empty ADMIN_SECRET", func(t *testing.T) {
		t.Setenv("ADMIN_SECRET", "")
		assert.ErrorContains(t, checkEnv(), "ADMIN_SECRET")
	})

	t.Run("accepts an ADMIN_SECRET", func(t *testing.T) {
		t.Setenv("ADMIN_SECRET", "test-secret")
		assert.NoError(t, checkEnv())
	})
}

package handlers

import (
	"believer/movies/db"
	"believer/movies/db/mocks"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func setupAuthApp(h *AuthHandler) *fiber.App {
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("IsAuthenticated", false)
		c.Locals("UserId", "")
		return c.Next()
	})
	app.Get("/login", h.GetLogin)
	app.Post("/login", h.Login)
	app.Post("/logout", h.Logout)
	app.Get("/signup", h.GetSignup)
	app.Post("/signup", h.Signup)
	return app
}

func TestGetLogin(t *testing.T) {
	repo := mocks.NewMockAuthQuerier(t)
	app := setupAuthApp(NewAuthHandler(repo))

	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	resp, err := app.Test(req)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestLogin(t *testing.T) {
	t.Run("invalid username", func(t *testing.T) {
		repo := mocks.NewMockAuthQuerier(t)
		repo.On("GetUserForLogin", "nonexistent").Return(db.UserAuth{}, assert.AnError)

		app := setupAuthApp(NewAuthHandler(repo))

		form := url.Values{}
		form.Add("username", "nonexistent")
		form.Add("password", "pass")

		req := httptest.NewRequest(http.MethodPost, "/login", bytes.NewBufferString(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		resp, err := app.Test(req)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("valid credentials", func(t *testing.T) {
		t.Setenv("ADMIN_SECRET", "super-secret-key")

		hashed, _ := bcrypt.GenerateFromPassword([]byte("secretpassword"), bcrypt.DefaultCost)

		repo := mocks.NewMockAuthQuerier(t)
		repo.On("GetUserForLogin", "validuser").Return(db.UserAuth{
			ID:           "123",
			PasswordHash: string(hashed),
		}, nil)

		app := setupAuthApp(NewAuthHandler(repo))

		form := url.Values{}
		form.Add("username", "validuser")
		form.Add("password", "secretpassword")

		req := httptest.NewRequest(http.MethodPost, "/login", bytes.NewBufferString(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		resp, err := app.Test(req)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusSeeOther, resp.StatusCode)
		assert.Equal(t, "/", resp.Header.Get("Location"))
	})
}

func TestGetSignup(t *testing.T) {
	app := setupAuthApp(NewAuthHandler(mocks.NewMockAuthQuerier(t)))

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/signup", nil))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Contains(t, string(body), `hx-post="/signup"`)
	assert.Contains(t, string(body), `href="/login"`)
}

// tokenUserID is the user the response's token cookie logs in.
func tokenUserID(t *testing.T, resp *http.Response, secret string) string {
	t.Helper()

	for _, cookie := range resp.Cookies() {
		if cookie.Name != "token" {
			continue
		}

		token, err := jwt.Parse(cookie.Value, func(*jwt.Token) (any, error) {
			return []byte(secret), nil
		})
		require.NoError(t, err)

		return token.Claims.(jwt.MapClaims)["id"].(string)
	}

	t.Fatal("no token cookie")

	return ""
}

func TestSignup(t *testing.T) {
	t.Run("adds the user and logs them in", func(t *testing.T) {
		t.Setenv("ADMIN_SECRET", "super-secret-key")

		repo := mocks.NewMockAuthQuerier(t)
		// The password keeps its spaces, while the name and username lose
		// theirs
		repo.On("CreateUser", "Ada Lovelace", "ada", mock.MatchedBy(func(hash string) bool {
			return bcrypt.CompareHashAndPassword([]byte(hash), []byte(" correct horse ")) == nil
		})).Return("7", nil)

		app := setupAuthApp(NewAuthHandler(repo))
		resp := postForm(t, app, "/signup", url.Values{
			"name":     {" Ada Lovelace "},
			"username": {" ada "},
			"password": {" correct horse "},
		})

		assert.Equal(t, http.StatusSeeOther, resp.StatusCode)
		assert.Equal(t, "/", resp.Header.Get("Location"))
		assert.Equal(t, "7", tokenUserID(t, resp, "super-secret-key"))
	})

	tests := []struct {
		name    string
		form    url.Values
		status  int
		message string
	}{
		{
			"a missing name",
			url.Values{"name": {"  "}, "username": {"ada"}, "password": {"pass"}},
			http.StatusUnprocessableEntity,
			"Enter your name",
		},
		{
			"a missing username",
			url.Values{"name": {"Ada"}, "username": {"  "}, "password": {"pass"}},
			http.StatusUnprocessableEntity,
			"Pick a username",
		},
		{
			"a missing password",
			url.Values{"name": {"Ada"}, "username": {"ada"}, "password": {""}},
			http.StatusUnprocessableEntity,
			"Pick a password",
		},
		{
			"a password bcrypt can't hash",
			url.Values{"name": {"Ada"}, "username": {"ada"}, "password": {strings.Repeat("a", 73)}},
			http.StatusUnprocessableEntity,
			"Pick a shorter password",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The mock fails the test if the handler adds a user
			app := setupAuthApp(NewAuthHandler(mocks.NewMockAuthQuerier(t)))
			resp := postForm(t, app, "/signup", tt.form)

			assert.Equal(t, tt.status, resp.StatusCode)
			assert.Equal(t, "#error", resp.Header.Get("HX-Retarget"))

			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			assert.Equal(t, tt.message, string(body))
		})
	}

	t.Run("a username that's taken", func(t *testing.T) {
		repo := mocks.NewMockAuthQuerier(t)
		repo.On("CreateUser", "Ada", "ada", mock.Anything).Return("", db.ErrUsernameTaken)

		app := setupAuthApp(NewAuthHandler(repo))
		resp := postForm(t, app, "/signup", url.Values{"name": {"Ada"}, "username": {"ada"}, "password": {"pass"}})

		assert.Equal(t, http.StatusConflict, resp.StatusCode)
		assert.Empty(t, resp.Cookies())

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Equal(t, "That username is taken", string(body))
	})
}

func TestLogout(t *testing.T) {
	repo := mocks.NewMockAuthQuerier(t)
	app := setupAuthApp(NewAuthHandler(repo))

	req := httptest.NewRequest(http.MethodPost, "/logout", nil)
	resp, err := app.Test(req)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestRequireAuth(t *testing.T) {
	send := func(t *testing.T, login func(c *fiber.Ctx)) int {
		t.Helper()

		app := fiber.New()
		app.Use(func(c *fiber.Ctx) error {
			login(c)
			return c.Next()
		})
		app.Get("/", RequireAuth, func(c *fiber.Ctx) error {
			return c.SendString("reached")
		})

		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/", nil))
		assert.NoError(t, err)

		return resp.StatusCode
	}

	t.Run("lets a logged-in request through", func(t *testing.T) {
		assert.Equal(t, http.StatusOK, send(t, func(c *fiber.Ctx) { c.Locals("IsAuthenticated", true) }))
	})

	t.Run("answers 401 to an anonymous request", func(t *testing.T) {
		assert.Equal(t, http.StatusUnauthorized, send(t, func(c *fiber.Ctx) { c.Locals("IsAuthenticated", false) }))
	})

	t.Run("answers 401 without a login state", func(t *testing.T) {
		assert.Equal(t, http.StatusUnauthorized, send(t, func(c *fiber.Ctx) {}))
	})
}

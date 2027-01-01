package handlers

import (
	"believer/movies/db"
	"believer/movies/db/mocks"
	"bytes"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func setupAuthApp(h *AuthHandler) *fiber.App {
	return setupAuthAppWithEnv(h, "")
}

func setupAuthAppWithEnv(h *AuthHandler, appEnv string) *fiber.App {
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("AppEnv", appEnv)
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
		tests := []struct {
			name       string
			appEnv     string
			wantSecure bool
		}{
			{"production", "production", true},
			{"unset AppEnv", "", true},
			{"development", "development", false},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				t.Setenv("ADMIN_SECRET", "super-secret-key")

				hashed, _ := bcrypt.GenerateFromPassword([]byte("secretpassword"), bcrypt.DefaultCost)

				repo := mocks.NewMockAuthQuerier(t)
				repo.On("GetUserForLogin", "validuser").Return(db.UserAuth{
					ID:           "123",
					PasswordHash: string(hashed),
				}, nil)

				app := setupAuthAppWithEnv(NewAuthHandler(repo), tt.appEnv)

				form := url.Values{}
				form.Add("username", "validuser")
				form.Add("password", "secretpassword")

				req := httptest.NewRequest(http.MethodPost, "/login", bytes.NewBufferString(form.Encode()))
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

				resp, err := app.Test(req)
				require.NoError(t, err)
				assert.Equal(t, http.StatusSeeOther, resp.StatusCode)
				assert.Equal(t, "/", resp.Header.Get("Location"))

				cookie := tokenCookie(t, resp)
				assert.Equal(t, "/", cookie.Path)
				assert.True(t, cookie.HttpOnly)
				assert.Equal(t, tt.wantSecure, cookie.Secure)
				assert.Equal(t, "123", tokenUserID(t, resp, "super-secret-key"))
			})
		}
	})

	t.Run("trims the username, as sign up does", func(t *testing.T) {
		repo := mocks.NewMockAuthQuerier(t)
		repo.On("GetUserForLogin", "ada").Return(db.UserAuth{}, assert.AnError)

		app := setupAuthApp(NewAuthHandler(repo))
		resp := postForm(t, app, "/login", url.Values{"username": {" ada "}, "password": {"pass"}})

		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})
}

func TestLimitAuth(t *testing.T) {
	setup := func(t *testing.T) *fiber.App {
		repo := mocks.NewMockAuthQuerier(t)
		repo.On("GetUserForLogin", mock.Anything).Return(db.UserAuth{}, assert.AnError).Maybe()

		app := fiber.New()
		app.Post("/login", limitAuth(2), NewAuthHandler(repo).Login)

		return app
	}

	login := func(t *testing.T, app *fiber.App, clientIP string) *http.Response {
		t.Helper()

		req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("username=ada&password=pass"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		if clientIP != "" {
			req.Header.Set("Fly-Client-IP", clientIP)
		}

		resp, err := app.Test(req)
		require.NoError(t, err)

		return resp
	}

	t.Run("turns away a client over the limit, failed tries included", func(t *testing.T) {
		app := setup(t)

		for range 2 {
			assert.Equal(t, http.StatusUnauthorized, login(t, app, "203.0.113.1").StatusCode)
		}

		resp := login(t, app, "203.0.113.1")
		assert.Equal(t, http.StatusTooManyRequests, resp.StatusCode)
		assert.Equal(t, "#error", resp.Header.Get("HX-Retarget"))

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Equal(t, "Too many tries. Wait a minute and try again", string(body))
	})

	t.Run("counts each client IP Fly's proxy names on its own", func(t *testing.T) {
		app := setup(t)

		for range 2 {
			login(t, app, "203.0.113.1")
		}

		assert.Equal(t, http.StatusUnauthorized, login(t, app, "203.0.113.2").StatusCode)
	})

	t.Run("counts by the connection's IP without Fly's proxy", func(t *testing.T) {
		app := setup(t)

		for range 2 {
			login(t, app, "")
		}

		assert.Equal(t, http.StatusTooManyRequests, login(t, app, "").StatusCode)
	})
}

func TestAuthRateLimit(t *testing.T) {
	tests := []struct {
		env  string
		want int
	}{
		{"", 10},
		{"1000", 1000},
		{"many", 10},
		{"0", 10},
	}

	for _, tt := range tests {
		t.Run(tt.env, func(t *testing.T) {
			t.Setenv("AUTH_RATE_LIMIT", tt.env)
			assert.Equal(t, tt.want, authRateLimit())
		})
	}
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

func tokenCookie(t *testing.T, resp *http.Response) *http.Cookie {
	t.Helper()

	for _, cookie := range resp.Cookies() {
		if cookie.Name == "token" {
			return cookie
		}
	}

	t.Fatal("no token cookie")

	return nil
}

// tokenUserID is the user the response's token cookie logs in.
func tokenUserID(t *testing.T, resp *http.Response, secret string) string {
	t.Helper()

	cookie := tokenCookie(t, resp)

	token, err := jwt.Parse(cookie.Value, func(*jwt.Token) (any, error) {
		return []byte(secret), nil
	})
	require.NoError(t, err)

	return token.Claims.(jwt.MapClaims)["id"].(string)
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

		cookie := tokenCookie(t, resp)
		assert.Equal(t, "/", cookie.Path)
		assert.True(t, cookie.HttpOnly)
		assert.True(t, cookie.Secure)
	})

	t.Run("omits Secure on the token cookie in development", func(t *testing.T) {
		t.Setenv("ADMIN_SECRET", "super-secret-key")

		repo := mocks.NewMockAuthQuerier(t)
		repo.On("CreateUser", "Ada", "ada", mock.Anything).Return("7", nil)

		app := setupAuthAppWithEnv(NewAuthHandler(repo), "development")
		resp := postForm(t, app, "/signup", url.Values{
			"name":     {"Ada"},
			"username": {"ada"},
			"password": {"correct horse"},
		})

		assert.Equal(t, http.StatusSeeOther, resp.StatusCode)

		cookie := tokenCookie(t, resp)
		assert.Equal(t, "/", cookie.Path)
		assert.True(t, cookie.HttpOnly)
		assert.False(t, cookie.Secure)
	})

	t.Run("counts a name's length in characters, not bytes", func(t *testing.T) {
		t.Setenv("ADMIN_SECRET", "super-secret-key")

		name := strings.Repeat("å", 64)
		repo := mocks.NewMockAuthQuerier(t)
		repo.On("CreateUser", name, "a.b_c-1", mock.Anything).Return("7", nil)

		app := setupAuthApp(NewAuthHandler(repo))
		resp := postForm(t, app, "/signup", url.Values{"name": {name}, "username": {"a.b_c-1"}, "password": {"åäöåäöåä"}})

		assert.Equal(t, http.StatusSeeOther, resp.StatusCode)
	})

	const usernameRule = "Use a username of 2 to 32 letters, digits, ., _ or -"

	tests := []struct {
		name    string
		form    url.Values
		status  int
		message string
	}{
		{
			"a missing name",
			url.Values{"name": {"  "}, "username": {"ada"}, "password": {"correct horse"}},
			http.StatusUnprocessableEntity,
			"Enter your name",
		},
		{
			"a name over 64 characters",
			url.Values{"name": {strings.Repeat("å", 65)}, "username": {"ada"}, "password": {"correct horse"}},
			http.StatusUnprocessableEntity,
			"Use a name of 64 characters or fewer",
		},
		{
			"a name with a control character",
			url.Values{"name": {"Ada\nLovelace"}, "username": {"ada"}, "password": {"correct horse"}},
			http.StatusUnprocessableEntity,
			"That name has characters we can't use",
		},
		{
			"a missing username",
			url.Values{"name": {"Ada"}, "username": {"  "}, "password": {"correct horse"}},
			http.StatusUnprocessableEntity,
			usernameRule,
		},
		{
			"a one-character username",
			url.Values{"name": {"Ada"}, "username": {"a"}, "password": {"correct horse"}},
			http.StatusUnprocessableEntity,
			usernameRule,
		},
		{
			"a username over 32 characters",
			url.Values{"name": {"Ada"}, "username": {strings.Repeat("a", 33)}, "password": {"correct horse"}},
			http.StatusUnprocessableEntity,
			usernameRule,
		},
		{
			"a username with a space",
			url.Values{"name": {"Ada"}, "username": {"ada lovelace"}, "password": {"correct horse"}},
			http.StatusUnprocessableEntity,
			usernameRule,
		},
		{
			"a username with a letter outside a to z",
			url.Values{"name": {"Åsa"}, "username": {"åsa"}, "password": {"correct horse"}},
			http.StatusUnprocessableEntity,
			usernameRule,
		},
		{
			"a missing password",
			url.Values{"name": {"Ada"}, "username": {"ada"}, "password": {""}},
			http.StatusUnprocessableEntity,
			"Use a password of at least 8 characters",
		},
		{
			"a password under 8 characters",
			url.Values{"name": {"Ada"}, "username": {"ada"}, "password": {"åäöåäöå"}},
			http.StatusUnprocessableEntity,
			"Use a password of at least 8 characters",
		},
		{
			"a password bcrypt can't hash",
			url.Values{"name": {"Ada"}, "username": {"ada"}, "password": {strings.Repeat("a", 73)}},
			http.StatusUnprocessableEntity,
			"That password is too long",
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
			assert.Equal(t, tt.message, html.UnescapeString(string(body)))
		})
	}

	t.Run("a username that's taken", func(t *testing.T) {
		repo := mocks.NewMockAuthQuerier(t)
		repo.On("CreateUser", "Ada", "ada", mock.Anything).Return("", db.ErrUsernameTaken)

		app := setupAuthApp(NewAuthHandler(repo))
		resp := postForm(t, app, "/signup", url.Values{"name": {"Ada"}, "username": {"ada"}, "password": {"correct horse"}})

		assert.Equal(t, http.StatusConflict, resp.StatusCode)
		assert.Empty(t, resp.Cookies())

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Equal(t, "That username is taken", string(body))
	})
}

func TestLogout(t *testing.T) {
	tests := []struct {
		name       string
		appEnv     string
		wantSecure bool
	}{
		{"production", "production", true},
		{"unset AppEnv", "", true},
		{"development", "development", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockAuthQuerier(t)
			app := setupAuthAppWithEnv(NewAuthHandler(repo), tt.appEnv)

			req := httptest.NewRequest(http.MethodPost, "/logout", nil)
			resp, err := app.Test(req)
			require.NoError(t, err)
			assert.Equal(t, http.StatusOK, resp.StatusCode)
			assert.Equal(t, "/", resp.Header.Get("HX-Redirect"))

			cookie := tokenCookie(t, resp)
			assert.Empty(t, cookie.Value)
			assert.Equal(t, "/", cookie.Path)
			assert.True(t, cookie.HttpOnly)
			assert.Equal(t, tt.wantSecure, cookie.Secure)
			assert.True(t, cookie.Expires.Before(time.Now()))
		})
	}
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

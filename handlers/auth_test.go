package handlers

import (
	"believer/movies/db"
	"believer/movies/db/mocks"
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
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

package handlers

import (
	"believer/movies/db"
	"believer/movies/views"
	"errors"
	"log/slog"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

type AuthHandler struct {
	repo db.AuthQuerier
}

func NewAuthHandler(repo db.AuthQuerier) *AuthHandler {
	return &AuthHandler{repo}
}

type authFormData struct {
	Password string `form:"password"`
	Username string `form:"username"`
}

// Display the login view
func (h *AuthHandler) GetLogin(c *fiber.Ctx) error {
	return Render(c, views.Login())
}

// Login
func (h *AuthHandler) Login(c *fiber.Ctx) error {
	var user db.UserAuth

	data := new(authFormData)

	// Parse the form data
	if err := c.BodyParser(data); err != nil {
		return err
	}

	// Get the password hash of the user from the database
	var err error
	user, err = h.repo.GetUserForLogin(strings.TrimSpace(data.Username))

	if err != nil {
		return setHXError(c, "Invalid username or password")
	}

	// Check if the password is correct
	err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(data.Password))

	if err != nil {
		return setHXError(c, "Invalid username or password")
	}

	if err := logIn(c, user.ID); err != nil {
		return setHXError(c, "Something went wrong. Try again")
	}

	return c.Redirect("/", 303)
}

// logIn gives the browser a token that logs in the user for 30 days.
func logIn(c *fiber.Ctx, userID string) error {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"id":  userID,
		"exp": time.Now().Add(30 * 24 * time.Hour).Unix(),
	})
	tokenString, err := token.SignedString([]byte(os.Getenv("ADMIN_SECRET")))

	if err != nil {
		return err
	}

	c.Cookie(&fiber.Cookie{
		Name:     "token",
		Value:    tokenString,
		Path:     "/",
		Expires:  time.Now().AddDate(0, 0, 30),
		HTTPOnly: true,
		Secure:   c.Locals("AppEnv") != "development",
	})

	return nil
}

// RequireAuth lets logged-in users through and answers 401 to everyone else.
// The router puts it in front of every route that needs a login, so the
// handlers behind it don't check.
func RequireAuth(c *fiber.Ctx) error {
	if !NewRequest(c).IsAuthenticated() {
		return c.SendStatus(fiber.StatusUnauthorized)
	}

	return c.Next()
}

// Logout and remove the token from the cookie
func (h *AuthHandler) Logout(c *fiber.Ctx) error {
	c.Cookie(&fiber.Cookie{
		Name:     "token",
		Value:    "",
		Path:     "/",
		Expires:  time.Now().AddDate(0, 0, -1),
		HTTPOnly: true,
		Secure:   c.Locals("AppEnv") != "development",
	})

	c.Set("HX-Redirect", "/")

	return c.SendStatus(200)
}

// usernamePattern matches a username other users can read and type: a to
// z, in any case, digits, ., _ and -. Letters outside a to z are left out, so
// no username looks like another's in a different alphabet.
var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{2,32}$`)

type signupFormData struct {
	Name     string `form:"name"`
	Username string `form:"username"`
	Password string `form:"password"`
}

// GetSignup shows the form that creates an account.
func (h *AuthHandler) GetSignup(c *fiber.Ctx) error {
	return Render(c, views.Signup())
}

// Signup creates an account and logs its user in.
func (h *AuthHandler) Signup(c *fiber.Ctx) error {
	var data signupFormData

	if err := c.BodyParser(&data); err != nil {
		return err
	}

	name := strings.TrimSpace(data.Name)
	username := strings.TrimSpace(data.Username)

	switch {
	case name == "":
		return formError(c, fiber.StatusUnprocessableEntity, "#error", "Enter your name")
	case utf8.RuneCountInString(name) > 64:
		return formError(c, fiber.StatusUnprocessableEntity, "#error", "Use a name of 64 characters or fewer")
	case strings.IndexFunc(name, unicode.IsControl) >= 0:
		return formError(c, fiber.StatusUnprocessableEntity, "#error", "That name has characters we can't use")
	case !usernamePattern.MatchString(username):
		return formError(c, fiber.StatusUnprocessableEntity, "#error", "Use a username of 2 to 32 letters, digits, ., _ or -")
	case utf8.RuneCountInString(data.Password) < 8:
		return formError(c, fiber.StatusUnprocessableEntity, "#error", "Use a password of at least 8 characters")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(data.Password), bcrypt.DefaultCost)

	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		return formError(c, fiber.StatusUnprocessableEntity, "#error", "That password is too long")
	}

	if err != nil {
		return err
	}

	userID, err := h.repo.CreateUser(name, username, string(hash))

	if errors.Is(err, db.ErrUsernameTaken) {
		return formError(c, fiber.StatusConflict, "#error", "That username is taken")
	}

	if err != nil {
		return err
	}

	if err := logIn(c, userID); err != nil {
		return err
	}

	return c.Redirect("/", fiber.StatusSeeOther)
}

func setHXError(c *fiber.Ctx, message string) error {
	c.Set("HX-Retarget", "#error")
	c.Set("HX-Reswap", "innerHTML")

	return c.Status(fiber.StatusUnauthorized).SendString(message)
}

// LimitAuth limits logins and sign ups from each client to AUTH_RATE_LIMIT a
// minute, failed ones included, so passwords can't be guessed and accounts
// made without limit.
func LimitAuth() fiber.Handler {
	return limitAuth(authRateLimit())
}

// authRateLimit is AUTH_RATE_LIMIT, or 10 when it's unset or not a positive
// number. The E2E server sets it high: its tests all log in from one IP.
func authRateLimit() int {
	const fallback = 10

	value := os.Getenv("AUTH_RATE_LIMIT")

	if value == "" {
		return fallback
	}

	limit, err := strconv.Atoi(value)

	if err != nil || limit < 1 {
		slog.Warn("AUTH_RATE_LIMIT isn't a positive number", "value", value)
		return fallback
	}

	return limit
}

func limitAuth(limit int) fiber.Handler {
	return limiter.New(limiter.Config{
		Max:          limit,
		Expiration:   time.Minute,
		KeyGenerator: func(c *fiber.Ctx) string { return NewRequest(c).ClientIP() },
		LimitReached: func(c *fiber.Ctx) error {
			return formError(c, fiber.StatusTooManyRequests, "#error", "Too many tries. Wait a minute and try again")
		},
	})
}

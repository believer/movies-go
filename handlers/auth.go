package handlers

import (
	"believer/movies/db"
	"believer/movies/views"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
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
	user, err = h.repo.GetUserForLogin(data.Username)

	if err != nil {
		return setHXError(c, "Invalid username or password")
	}

	// Check if the password is correct
	err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(data.Password))

	if err != nil {
		return setHXError(c, "Invalid username or password")
	}

	if err := logIn(c, user.ID); err != nil {
		return setHXError(c, "Something went wrong")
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
		Expires:  time.Now().AddDate(0, 0, -1),
		HTTPOnly: true,
	})

	c.Set("HX-Redirect", "/")

	return c.SendStatus(200)
}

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
	case username == "":
		return formError(c, fiber.StatusUnprocessableEntity, "#error", "Pick a username")
	case data.Password == "":
		return formError(c, fiber.StatusUnprocessableEntity, "#error", "Pick a password")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(data.Password), bcrypt.DefaultCost)

	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		return formError(c, fiber.StatusUnprocessableEntity, "#error", "Pick a shorter password")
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

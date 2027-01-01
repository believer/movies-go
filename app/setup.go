package app

import (
	"believer/movies/components/layout"
	"believer/movies/db"
	"believer/movies/handlers"
	"believer/movies/router"
	"believer/movies/services/importer"
	"believer/movies/timezone"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/compress"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"

	"github.com/golang-jwt/jwt/v5"
)

type Headers struct {
	Authorization string `reqHeader:"Authorization"`
}

// shutdownTimeout is how long the requests in flight get to finish once the
// app is told to stop. It stays under fly.toml's kill_timeout, after which
// Fly stops the Machine anyway.
const shutdownTimeout = 4 * time.Second

// newApp builds the Fiber app. It is separate from SetupAndRunApp so the error
// handler and compression can be tested without a database or a listener.
func newApp() *fiber.App {
	app := fiber.New(fiber.Config{
		DisableStartupMessage: true,
		ErrorHandler:          handleError,
		// Room for the largest diary export and its multipart form
		BodyLimit: importer.MaxExportBytes + 1<<20,
	})

	// Compress responses for clients that accept it: pages, htmx partials,
	// the stylesheet and the files in public/. Fiber's static Compress isn't
	// used: it saves the compressed files beside the originals, and the app
	// can't write to /app.
	app.Use(compress.New())

	return app
}

// handleError logs unexpected errors and sends a generic body. Fiber's default
// handler sends err.Error() to the client, which can leak SQL, internal paths
// or secrets carried in the error. Fiber errors are deliberate responses, so
// they keep their status and message.
func handleError(c *fiber.Ctx, err error) error {
	code := fiber.StatusInternalServerError
	message := "Internal Server Error"

	var fiberErr *fiber.Error
	if errors.As(err, &fiberErr) {
		code = fiberErr.Code
		message = fiberErr.Message
	}

	if code >= fiber.StatusInternalServerError {
		slog.Error("request failed", "method", c.Method(), "path", c.OriginalURL(), "error", err)
		message = "Internal Server Error"
	}

	c.Set(fiber.HeaderContentType, fiber.MIMETextPlainCharsetUTF8)

	return c.Status(code).SendString(message)
}

// SetupAndRunApp starts the app. cssSources holds the CSS files the
// stylesheet is built from.
func SetupAndRunApp(cssSources fs.FS) error {
	loadEnv()
	appEnv := os.Getenv("APP_ENV")

	if err := checkEnv(); err != nil {
		return err
	}

	// Build the stylesheet and version its URL by its contents to bust caches
	css, err := layout.BuildStylesheet(cssSources)

	if err != nil {
		return err
	}

	layout.VersionStylesheet(css)

	// Initialize database connection
	err = db.InitializeConnection()

	if err != nil {
		return err
	}

	// Close database connection when the app exits
	defer db.CloseConnection()

	// Apply pending migrations before serving, so new code never meets an
	// old schema. A failure stops the app, which fails the deploy.
	_, err = db.Migrate(context.Background(), db.Client.DB)

	if err != nil {
		return err
	}

	// Setup the app
	app := newApp()

	// Recover middleware recovers from panics anywhere in
	// the chain and handles the control to the centralized ErrorHandler.
	app.Use(recover.New())

	// Logger middleware will log the HTTP requests.
	app.Use(logger.New())

	// Pass app environment to all views
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("AppEnv", appEnv)

		return c.Next()
	})

	app.Use(authenticate)

	// Pages show times in the viewer's time zone, which the layout's script
	// names in a cookie
	app.Use(func(c *fiber.Ctx) error {
		c.Locals(timezone.Key, timezone.Parse(c.Cookies(timezone.Cookie)))

		return c.Next()
	})

	// Serve static files. The stylesheet URL is versioned, so it can be
	// cached for good
	app.Get("/styles.css", func(c *fiber.Ctx) error {
		c.Type("css")
		c.Set(fiber.HeaderCacheControl, "public, max-age=31536000, immutable")

		return c.Send(css)
	})
	app.Static("/robots.txt", "./public/robots.txt")
	app.Static("/public", "./public", fiber.Static{
		MaxAge: 31_536_000, // 1 year
	})

	// Setup routes
	router.SetupRoutes(app)

	app.Use(handlers.NotFound)

	// Start the app
	port := os.Getenv("PORT")

	if port == "" {
		port = "8080"
	}

	ln, err := net.Listen("tcp", ":"+port)

	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	// Fly sends SIGINT on a deploy or stop, and docker stop SIGTERM. After
	// the first, a second signal gets Go's default handling and ends the app
	// at once.
	stop, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	context.AfterFunc(stop, cancel)

	return serve(stop, app, ln, shutdownTimeout)
}

// serve serves app on ln until stop is done. It then closes the listener and
// waits up to timeout for the requests in flight to finish, so a deploy
// doesn't drop a Watch being saved. Past the timeout it returns an error, and
// the requests left end with the process.
func serve(stop context.Context, app *fiber.App, ln net.Listener, timeout time.Duration) error {
	served := make(chan error, 1)

	go func() { served <- app.Listener(ln) }()

	select {
	case err := <-served:
		return err
	case <-stop.Done():
	}

	slog.Info("Shutting down")

	if err := app.ShutdownWithTimeout(timeout); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}

	return <-served
}

// checkEnv fails when a variable the app can't run safely without is unset.
// Tokens are signed with ADMIN_SECRET, so without it anyone could sign one
// for any user.
func checkEnv() error {
	if os.Getenv("ADMIN_SECRET") == "" {
		return errors.New("ADMIN_SECRET is not set")
	}

	return nil
}

// authenticate sets IsAuthenticated and UserId from the token cookie or the
// Authorization header. A token that doesn't validate counts as logged out,
// and an invalid cookie is cleared so the browser stops sending it.
func authenticate(c *fiber.Ctx) error {
	tokenString := c.Cookies("token")
	c.Locals("IsAuthenticated", false)

	h := new(Headers)

	if err := c.ReqHeaderParser(h); err != nil {
		return err
	}

	if tokenString == "" && h.Authorization != "" {
		_, token, _ := strings.Cut(h.Authorization, " ")
		tokenString = token
	}

	// Set me as default user
	userId := "1"

	if tokenString != "" {
		id, err := userIdFromToken(tokenString, os.Getenv("ADMIN_SECRET"))

		if err != nil {
			slog.Warn("invalid auth token", "path", c.OriginalURL(), "error", err)

			if c.Cookies("token") != "" {
				c.Cookie(&fiber.Cookie{
					Name:     "token",
					Value:    "",
					Path:     "/",
					Expires:  time.Now().AddDate(0, 0, -1),
					HTTPOnly: true,
					Secure:   c.Locals("AppEnv") != "development",
				})
			}
		} else {
			userId = id
			c.Locals("IsAuthenticated", true)
		}
	}

	c.Locals("UserId", userId)

	return c.Next()
}

// userIdFromToken returns the id claim of a token signed with secret. It
// fails for a token that is malformed, expired, signed with another secret or
// without a string id.
func userIdFromToken(tokenString string, secret string) (string, error) {
	// The login form signs with HS256, so no other method is accepted
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (any, error) {
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))

	if err != nil {
		return "", err
	}

	claims, ok := token.Claims.(jwt.MapClaims)

	if !ok {
		return "", errors.New("unexpected claims type")
	}

	id, ok := claims["id"].(string)

	if !ok || id == "" {
		return "", errors.New("token has no id claim")
	}

	return id, nil
}

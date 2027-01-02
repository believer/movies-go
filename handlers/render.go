package handlers

import (
	"believer/movies/views"
	"database/sql"
	"errors"
	"html"

	"github.com/a-h/templ"
	"github.com/gofiber/fiber/v2"
)

func Render(c *fiber.Ctx, component templ.Component) error {
	c.Set("Content-Type", "text/html")
	return component.Render(c.Context(), c.Response().BodyWriter())
}

// NotFound answers 404 with the Not found page, for unknown paths and for
// pages whose row doesn't exist
func NotFound(c *fiber.Ctx) error {
	c.Status(fiber.StatusNotFound)
	return Render(c, views.NotFound())
}

// formError answers a form with a message for its error element, target.
// htmx swaps error responses too, so the status can say what went wrong.
func formError(c *fiber.Ctx, status int, target string, message string) error {
	c.Set("HX-Retarget", target)
	c.Set("HX-Reswap", "innerHTML")
	c.Set("Content-Type", "text/html")

	return c.Status(status).SendString(html.EscapeString(message))
}

// hxRedirect tells htmx to navigate to path.
func hxRedirect(c *fiber.Ctx, path string) error {
	c.Set("HX-Redirect", path)
	return c.SendStatus(fiber.StatusOK)
}

// notFound turns sql.ErrNoRows into fiber.ErrNotFound, leaving every other
// error as is.
func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return fiber.ErrNotFound
	}
	return err
}

// pageError answers sql.ErrNoRows with the Not found page, leaving every
// other error as is.
func pageError(c *fiber.Ctx, err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return NotFound(c)
	}
	return err
}

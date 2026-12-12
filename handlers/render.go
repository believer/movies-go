package handlers

import (
	"believer/movies/views"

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

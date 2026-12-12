package handlers

import (
	"fmt"

	"github.com/a-h/templ"
	"github.com/gofiber/fiber/v2"
)

// A paged list loads its next page when it's scrolled to the end, and
// appends the rows the page renders.

// nextPage returns the URL of the page after the request's in the paged list
// at path. A page with fewer rows than a full one is the last, so it gets "".
func nextPage(req Request, path string, rows int) string {
	if rows < pageSize {
		return ""
	}

	return fmt.Sprintf("%s?page=%d", path, req.Page()+1)
}

// renderPage renders a page of a paged list. A page past the last one
// renders nothing, rather than the list's empty state, which would be
// appended to the list.
func renderPage(c *fiber.Ctx, rows int, component templ.Component) error {
	if rows == 0 && NewRequest(c).Page() > 1 {
		return nil
	}

	return Render(c, component)
}

package handlers

import (
	"believer/movies/db"
	"believer/movies/views"
	"fmt"

	"github.com/gofiber/fiber/v2"
)

type RatingsHandler struct {
	repo db.RatingsQuerier
}

func NewRatingsHandler(repo db.RatingsQuerier) *RatingsHandler {
	return &RatingsHandler{repo}
}

func (h *RatingsHandler) GetMoviesByRating(c *fiber.Ctx) error {
	req := NewRequest(c)
	rating, err := req.ParamsInt("rating")

	if err != nil {
		return c.Status(fiber.StatusBadRequest).SendString("Enter a rating from 1 to 10")
	}

	movies, err := h.repo.GetMoviesByRating(req.UserID(), rating, req.Offset())

	if err != nil {
		return fiber.ErrInternalServerError
	}

	return renderPage(c, len(movies), views.ListView(views.ListViewProps{
		EmptyState: "No movies for this rating",
		Name:       fmt.Sprintf("Movies rated %d", rating),
		NextPage:   nextPage(req, fmt.Sprintf("/rating/%d", rating), len(movies)),
		Movies:     movies,
	}))
}

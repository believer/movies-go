package handlers

import (
	"believer/movies/db"
	"believer/movies/views"
	"strconv"

	"github.com/gofiber/fiber/v2"
)

type YearsHandler struct {
	repo db.YearsQuerier
}

func NewYearsHandler(repo db.YearsQuerier) *YearsHandler {
	return &YearsHandler{repo}
}

func (h *YearsHandler) GetMoviesByYear(c *fiber.Ctx) error {
	req := NewRequest(c)
	yearNumber, err := req.ParamNumber("year")

	if err != nil {
		return NotFound(c)
	}

	year := strconv.Itoa(yearNumber)

	movies, err := h.repo.GetMoviesByYear(req.UserID(), year, req.Offset())

	if err != nil {
		return err
	}

	return renderPage(c, len(movies), views.ListView(views.ListViewProps{
		EmptyState: "No movies this year",
		NextPage:   nextPage(req, "/year/"+year, len(movies)),
		Movies:     movies,
		Name:       year,
	}))
}

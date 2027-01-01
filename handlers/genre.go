package handlers

import (
	"believer/movies/db"

	"github.com/gofiber/fiber/v2"
)

type GenreHandler struct {
	repo db.GenreQuerier
}

func NewGenreHandler(repo db.GenreQuerier) *GenreHandler {
	return &GenreHandler{repo}
}

func (h *GenreHandler) ListGenres(c *fiber.Ctx) error {
	return renderCategoryList(c, h.repo.ListGenres, "Genres", "No genres")
}

func (h *GenreHandler) GetGenre(c *fiber.Ctx) error {
	return renderNumericCategoryMovies(
		c,
		h.repo.GetGenreName,
		h.repo.GetGenreMovies,
		"genre",
		"No movies for this genre",
	)
}

func (h *GenreHandler) GetGenreStats(c *fiber.Ctx) error {
	return renderCategoryStats(c, h.repo, h.repo.GetGenreStats, "genre", "Genre")
}

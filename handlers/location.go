package handlers

import (
	"believer/movies/db"

	"github.com/gofiber/fiber/v2"
)

type LocationHandler struct {
	repo db.LocationQuerier
}

func NewLocationHandler(repo db.LocationQuerier) *LocationHandler {
	return &LocationHandler{repo}
}

func (h *LocationHandler) ListLocations(c *fiber.Ctx) error {
	userID := NewRequest(c).UserID()
	return renderCategoryList(
		c,
		func() ([]db.LocationItem, error) { return h.repo.ListLocations(userID) },
		"Locations",
		"No locations",
	)
}

func (h *LocationHandler) GetLocation(c *fiber.Ctx) error {
	userID := NewRequest(c).UserID()
	return renderNumericCategoryMovies(
		c,
		func(id string) (string, error) { return h.repo.GetLocationName(id, userID) },
		h.repo.GetLocationMovies,
		"location",
		"No movies watched at this location",
	)
}

func (h *LocationHandler) GetLocationStats(c *fiber.Ctx) error {
	return renderCategoryStats(c, h.repo, h.repo.GetLocationStats, "location", "Locations")
}

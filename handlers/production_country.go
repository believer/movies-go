package handlers

import (
	"believer/movies/db"

	"github.com/gofiber/fiber/v2"
)

type ProductionCountryHandler struct {
	repo db.ProductionCountryQuerier
}

func NewProductionCountryHandler(repo db.ProductionCountryQuerier) *ProductionCountryHandler {
	return &ProductionCountryHandler{repo}
}

func (h *ProductionCountryHandler) ListProductionCountries(c *fiber.Ctx) error {
	return renderCategoryList(c, h.repo.ListProductionCountries, "Production countries", "No production countries")
}

func (h *ProductionCountryHandler) GetProductionCountry(c *fiber.Ctx) error {
	return renderCategoryMovies(
		c,
		NewRequest(c).IDString(),
		h.repo.GetProductionCountryName,
		h.repo.GetProductionCountryMovies,
		"production-country",
		"No movies for this production country",
	)
}

func (h *ProductionCountryHandler) GetProductionCountryStats(c *fiber.Ctx) error {
	return renderCategoryStats(c, h.repo, h.repo.GetProductionCountryStats, "production-country", "Production countries")
}

package handlers

import (
	"believer/movies/db"
	"believer/movies/views"
	"strconv"

	"github.com/gofiber/fiber/v2"
)

type ProductionCompanyHandler struct {
	repo db.ProductionCompanyQuerier
}

func NewProductionCompanyHandler(repo db.ProductionCompanyQuerier) *ProductionCompanyHandler {
	return &ProductionCompanyHandler{repo}
}

func (h *ProductionCompanyHandler) ListProductionCompanies(c *fiber.Ctx) error {
	req := NewRequest(c)
	companies, err := h.repo.ListProductionCompanies(req.Page())
	if err != nil {
		return err
	}

	return renderPage(c, len(companies), views.RootView(views.RootViewProps{
		EmptyState: "No production companies",
		NextPage:   nextPage(req, "/production-company", len(companies)),
		Title:      "Production companies",
		Items:      views.ToViewItems(companies),
	}))
}

func (h *ProductionCompanyHandler) GetProductionCompany(c *fiber.Ctx) error {
	paramID, err := NewRequest(c).ParamID("id")
	if err != nil {
		return NotFound(c)
	}

	id := strconv.Itoa(paramID)
	props, ok, err := loadCategoryMovies(
		c,
		id,
		h.repo.GetProductionCompanyName,
		h.repo.GetProductionCompanyMovies,
		"production-company",
		"No movies for this production company",
	)
	if err != nil || !ok {
		return err
	}

	owners, err := h.repo.GetCompanyOwners(id)
	if err != nil {
		return err
	}

	return renderPage(c, len(props.Movies), views.ProductionCompany(props, owners))
}

func (h *ProductionCompanyHandler) GetProductionCompanyStats(c *fiber.Ctx) error {
	return renderCategoryStats(c, h.repo, h.repo.GetProductionCompanyStats, "production-company", "Production companies")
}

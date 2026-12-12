package handlers

import (
	"believer/movies/db"
	"believer/movies/views"
	"database/sql"
	"errors"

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

	if req.IsJSON() {
		return c.JSON(companies)
	}

	return renderPage(c, len(companies), views.RootView(views.RootViewProps{
		EmptyState: "No production companies",
		NextPage:   nextPage(req, "/production-company", len(companies)),
		Title:      "Production companies",
		Items:      views.ToViewItems(companies),
	}))
}

func (h *ProductionCompanyHandler) GetProductionCompany(c *fiber.Ctx) error {
	req := NewRequest(c)
	id := req.IDString()
	company, err := h.repo.GetProductionCompanyName(id)

	if errors.Is(err, sql.ErrNoRows) {
		return NotFound(c)
	}

	if err != nil {
		return err
	}

	movies, err := h.repo.GetProductionCompanyMovies(id, req.UserID(), req.Offset())

	if err != nil {
		return err
	}

	owners, err := h.repo.GetCompanyOwners(id)

	if err != nil {
		return err
	}

	if req.IsJSON() {
		return c.JSON(map[string]any{
			"company": company,
			"movies":  movies,
			"owners":  owners,
		})
	}

	return renderPage(c, len(movies), views.ProductionCompany(views.ListViewProps{
		EmptyState: "No movies for this production company",
		Name:       company.Name,
		NextPage:   nextPage(req, "/production-company/"+id, len(movies)),
		Movies:     movies,
	}, owners))
}

func (h *ProductionCompanyHandler) GetProductionCompanyStats(c *fiber.Ctx) error {
	req := NewRequest(c)
	productionCompanies, err := h.repo.GetProductionCompanyStats(req.UserID(), req.Year())

	if err != nil {
		return err
	}

	return Render(c, views.StatsSection(views.StatsSectionProps{
		Data:  productionCompanies,
		Href:  "/production-company",
		Route: "/production-company/stats",
		Root:  "production-company",
		Title: "Production companies",
		Year:  req.Year(),
		Years: req.AvailableYears(),
	}))
}

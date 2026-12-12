package handlers

import (
	"believer/movies/db"
	"believer/movies/views"
	"database/sql"
	"errors"

	"github.com/gofiber/fiber/v2"
)

type ProductionCountryHandler struct {
	repo db.ProductionCountryQuerier
}

func NewProductionCountryHandler(repo db.ProductionCountryQuerier) *ProductionCountryHandler {
	return &ProductionCountryHandler{repo}
}

func (h *ProductionCountryHandler) ListProductionCountries(c *fiber.Ctx) error {
	req := NewRequest(c)
	countries, err := h.repo.ListProductionCountries()

	if err != nil {
		return err
	}

	if req.IsJSON() {
		return c.JSON(countries)
	}

	return Render(c, views.RootView(views.RootViewProps{
		EmptyState: "No production countries",
		Title:      "Production countries",
		Items:      views.ToViewItems(countries),
	}))
}

func (h *ProductionCountryHandler) GetProductionCountry(c *fiber.Ctx) error {
	req := NewRequest(c)
	id := req.IDString()
	country, err := h.repo.GetProductionCountryName(id)

	if errors.Is(err, sql.ErrNoRows) {
		return NotFound(c)
	}

	if err != nil {
		return err
	}

	movies, err := h.repo.GetProductionCountryMovies(id, req.UserID(), req.Offset())

	if err != nil {
		return err
	}

	if req.IsJSON() {
		return c.JSON(map[string]any{
			"country": country,
			"movies":  movies,
		})
	}

	return renderPage(c, len(movies), views.ListView(views.ListViewProps{
		EmptyState: "No movies for this production country",
		Name:       country.Name,
		NextPage:   nextPage(req, "/production-country/"+id, len(movies)),
		Movies:     movies,
	}))
}

func (h *ProductionCountryHandler) GetProductionCountryStats(c *fiber.Ctx) error {
	req := NewRequest(c)
	productionCountries, err := h.repo.GetProductionCountryStats(req.UserID(), req.Year())

	if err != nil {
		return err
	}

	return Render(c, views.StatsSection(views.StatsSectionProps{
		Data:  productionCountries,
		Href:  "/production-country",
		Route: "/production-country/stats",
		Root:  "production-country",
		Title: "Production countries",
		Year:  req.Year(),
		Years: req.AvailableYears(),
	}))
}

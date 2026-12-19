package handlers

import (
	"believer/movies/db"
	"believer/movies/services/intake"
	"believer/movies/views"
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v2"
)

type AdminHandler struct {
	repo   db.AdminQuerier
	intake *intake.Intake
}

func NewAdminHandler(repo db.AdminQuerier, intake *intake.Intake) *AdminHandler {
	return &AdminHandler{repo, intake}
}

// RequireAdmin lets admins through. It answers 401 to a visitor, who may log
// in as an admin, and 403 to a user who isn't one.
func (h *AdminHandler) RequireAdmin(c *fiber.Ctx) error {
	req := NewRequest(c)

	if !req.IsAuthenticated() {
		return c.SendStatus(fiber.StatusUnauthorized)
	}

	isAdmin, err := h.repo.IsAdmin(req.UserID())

	if err != nil {
		return err
	}

	if !isAdmin {
		return c.SendStatus(fiber.StatusForbidden)
	}

	return c.Next()
}

func (h *AdminHandler) GetAdmin(c *fiber.Ctx) error {
	movies, err := h.repo.GetStaleWatchlistMovies()

	if err != nil {
		return err
	}

	return Render(c, views.Admin(views.AdminProps{StaleMovies: movies}))
}

func (h *AdminHandler) SearchMovies(c *fiber.Ctx) error {
	movies, err := h.repo.SearchMovies(c.Query("search"))

	if err != nil {
		return err
	}

	return Render(c, views.AdminSearchResults(movies))
}

func (h *AdminHandler) RefreshMovie(c *fiber.Ctx) error {
	req := NewRequest(c)
	id, err := req.ParamID("id")

	if err != nil {
		return err
	}

	err = h.intake.RefreshMovie(id)

	if errors.Is(err, intake.ErrMovieNotFound) {
		return fiber.ErrNotFound
	}

	if err != nil {
		return err
	}

	InvalidateStatsCache(req.UserID())

	return Render(c, views.AdminRefreshed())
}

// RefreshStaleMovies refreshes every stale watchlist movie and shows the
// ones left. A movie that fails to refresh is logged and stays on the list.
func (h *AdminHandler) RefreshStaleMovies(c *fiber.Ctx) error {
	req := NewRequest(c)
	movies, err := h.repo.GetStaleWatchlistMovies()

	if err != nil {
		return err
	}

	for _, m := range movies {
		if err := h.intake.RefreshMovie(m.ID); err != nil {
			slog.Warn("Refresh failed", "id", m.ID, "title", m.Title, "error", err)
		}
	}

	InvalidateStatsCache(req.UserID())

	movies, err = h.repo.GetStaleWatchlistMovies()

	if err != nil {
		return err
	}

	return Render(c, views.AdminStaleMovies(movies))
}

package handlers

import (
	"believer/movies/db"
	"believer/movies/types"
	"believer/movies/views"

	"github.com/gofiber/fiber/v2"
)

type WatchlistHandler struct {
	repo db.WatchlistQuerier
}

func NewWatchlistHandler(repo db.WatchlistQuerier) *WatchlistHandler {
	return &WatchlistHandler{repo}
}

func (h *WatchlistHandler) GetWatchlist(c *fiber.Ctx) error {
	req := NewRequest(c)
	movies, err := h.repo.GetReleasedMovies(req.UserID(), "Date added")

	if err != nil {
		return err
	}

	unreleasedMovies, err := h.repo.GetUnreleasedMovies(req.UserID(), "Release date")

	if err != nil {
		return err
	}

	moviesWithoutReleaseDate, err := h.repo.GetTBDMovies(req.UserID())

	if err != nil {
		return err
	}

	return Render(c, views.Watchlist(views.WatchlistProps{
		Movies:                   movies,
		UnreleasedMovies:         unreleasedMovies,
		MoviesWithoutReleaseDate: moviesWithoutReleaseDate,
	}))
}

func (h *WatchlistHandler) GetWatchlistMovies(c *fiber.Ctx) error {
	return h.renderWatchlistList(c, "Date added", "Movies", "/watchlist/movies", views.Released, h.repo.GetReleasedMovies)
}

func (h *WatchlistHandler) GetWatchlistUnreleasedMovies(c *fiber.Ctx) error {
	return h.renderWatchlistList(c, "Release date", "Unreleased movies", "/watchlist/unreleased-movies", views.Unreleased, h.repo.GetUnreleasedMovies)
}

func (h *WatchlistHandler) renderWatchlistList(
	c *fiber.Ctx,
	defaultSort, title, route string,
	releaseDate views.ReleaseDate,
	fetch func(userID, sortOrder string) (types.Movies, error),
) error {
	req := NewRequest(c)
	sortOrder := req.QueryDefault("sortOrder", defaultSort)

	movies, err := fetch(req.UserID(), sortOrder)
	if err != nil {
		return err
	}

	return Render(c, views.WatchlistList(views.WatchlistListProps{
		Movies:      movies,
		Title:       title,
		Action:      views.SortWatchlist(route, sortOrder),
		Order:       sortOrder,
		ReleaseDate: releaseDate,
	}))
}

func (h *WatchlistHandler) DeleteFromWatchlist(c *fiber.Ctx) error {
	req := NewRequest(c)
	movieID, err := req.ParamIDString("id")
	if err != nil {
		return err
	}

	if err := h.repo.DeleteFromWatchlist(movieID, req.UserID()); err != nil {
		return err
	}

	return c.SendString("")
}

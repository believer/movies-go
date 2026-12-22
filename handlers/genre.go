package handlers

import (
	"believer/movies/db"
	"believer/movies/views"
	"database/sql"
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"
)

type GenreHandler struct {
	repo db.GenreQuerier
}

func NewGenreHandler(repo db.GenreQuerier) *GenreHandler {
	return &GenreHandler{repo}
}

func (h *GenreHandler) ListGenres(c *fiber.Ctx) error {
	genres, err := h.repo.ListGenres()

	if err != nil {
		return err
	}

	return Render(c, views.RootView(views.RootViewProps{
		EmptyState: "No genres",
		Title:      "Genres",
		Items:      views.ToViewItems(genres),
	}))
}

func (h *GenreHandler) GetGenre(c *fiber.Ctx) error {
	req := NewRequest(c)
	paramID, err := req.ParamID("id")

	if err != nil {
		return NotFound(c)
	}

	id := strconv.Itoa(paramID)
	genre, err := h.repo.GetGenreName(id)

	if errors.Is(err, sql.ErrNoRows) {
		return NotFound(c)
	}

	if err != nil {
		return err
	}

	movies, err := h.repo.GetGenreMovies(id, req.UserID(), req.Offset())

	if err != nil {
		return err
	}

	return renderPage(c, len(movies), views.ListView(views.ListViewProps{
		EmptyState: "No movies for this genre",
		Name:       genre,
		NextPage:   nextPage(req, "/genre/"+id, len(movies)),
		Movies:     movies,
	}))
}

func (h *GenreHandler) GetGenreStats(c *fiber.Ctx) error {
	req := NewRequest(c)
	genres, err := h.repo.GetGenreStats(req.UserID(), req.Year())

	if err != nil {
		return err
	}

	years, err := req.YearsWithAll(h.repo)

	if err != nil {
		return err
	}

	return Render(c, views.StatsSection(views.StatsSectionProps{
		Data:  genres,
		Title: "Genre",
		Href:  "/genre",
		Route: "/genre/stats",
		Root:  "genre",
		Year:  req.Year(),
		Years: years,
	}))
}

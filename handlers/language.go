package handlers

import (
	"believer/movies/db"
	"believer/movies/views"
	"database/sql"
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"
)

type LanguageHandler struct {
	repo db.LanguageQuerier
}

func NewLanguageHandler(repo db.LanguageQuerier) *LanguageHandler {
	return &LanguageHandler{repo}
}

func (h *LanguageHandler) ListLanguages(c *fiber.Ctx) error {
	languages, err := h.repo.ListLanguages()

	if err != nil {
		return err
	}

	return Render(c, views.RootView(views.RootViewProps{
		EmptyState: "No languages",
		Title:      "Languages",
		Items:      views.ToViewItems(languages),
	}))
}

func (h *LanguageHandler) GetLanguage(c *fiber.Ctx) error {
	req := NewRequest(c)
	paramID, err := req.ParamID("id")

	if err != nil {
		return NotFound(c)
	}

	id := strconv.Itoa(paramID)
	language, err := h.repo.GetLanguageName(id)

	if errors.Is(err, sql.ErrNoRows) {
		return NotFound(c)
	}

	if err != nil {
		return err
	}

	movies, err := h.repo.GetLanguageMovies(id, req.UserID(), req.Offset())

	if err != nil {
		return err
	}

	return renderPage(c, len(movies), views.ListView(views.ListViewProps{
		EmptyState: "No movies for this language",
		Name:       language,
		NextPage:   nextPage(req, "/language/"+id, len(movies)),
		Movies:     movies,
	}))
}

func (h *LanguageHandler) GetLanguageStats(c *fiber.Ctx) error {
	req := NewRequest(c)
	languages, err := h.repo.GetLanguageStats(req.UserID(), req.Year())

	if err != nil {
		return err
	}

	years, err := req.YearsWithAll(h.repo)

	if err != nil {
		return err
	}

	return Render(c, views.StatsSection(views.StatsSectionProps{
		Data:  languages,
		Title: "Language",
		Root:  "language",
		Href:  "/language",
		Route: "/language/stats",
		Year:  req.Year(),
		Years: years,
	}))
}

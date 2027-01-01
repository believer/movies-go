package handlers

import (
	"believer/movies/db"

	"github.com/gofiber/fiber/v2"
)

type LanguageHandler struct {
	repo db.LanguageQuerier
}

func NewLanguageHandler(repo db.LanguageQuerier) *LanguageHandler {
	return &LanguageHandler{repo}
}

func (h *LanguageHandler) ListLanguages(c *fiber.Ctx) error {
	return renderCategoryList(c, h.repo.ListLanguages, "Languages", "No languages")
}

func (h *LanguageHandler) GetLanguage(c *fiber.Ctx) error {
	return renderNumericCategoryMovies(
		c,
		h.repo.GetLanguageName,
		h.repo.GetLanguageMovies,
		"language",
		"No movies for this language",
	)
}

func (h *LanguageHandler) GetLanguageStats(c *fiber.Ctx) error {
	return renderCategoryStats(c, h.repo, h.repo.GetLanguageStats, "language", "Language")
}

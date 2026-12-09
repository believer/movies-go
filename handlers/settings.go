package handlers

import (
	"believer/movies/components/checkbox"
	"believer/movies/db"
	"believer/movies/slug"
	"believer/movies/views"
	"strings"

	"github.com/gofiber/fiber/v2"
)

type SettingsHandler struct {
	repo   db.SettingsQuerier
	admins db.AdminQuerier
}

func NewSettingsHandler(repo db.SettingsQuerier, admins db.AdminQuerier) *SettingsHandler {
	return &SettingsHandler{repo, admins}
}

func (h *SettingsHandler) Settings(c *fiber.Ctx) error {
	req := NewRequest(c)

	if !req.IsAuthenticated() {
		return c.SendStatus(fiber.StatusUnauthorized)
	}

	userId := req.UserID()
	storedProviders, err := h.repo.GetWatchProviders(userId)

	if err != nil {
		return err
	}

	return h.render(c, userId, storedProviders)
}

func (h *SettingsHandler) SettingsWatchProviders(c *fiber.Ctx) error {
	req := NewRequest(c)

	if !req.IsAuthenticated() {
		return c.SendStatus(fiber.StatusUnauthorized)
	}

	userId := req.UserID()
	formData := new(struct {
		Providers []string `form:"providers"`
	})

	if err := c.BodyParser(formData); err != nil {
		return err
	}

	selectedProviders := strings.Join(formData.Providers, ",")

	err := h.repo.UpdateWatchProviders(userId, selectedProviders)

	if err != nil {
		return err
	}

	return h.render(c, userId, selectedProviders)
}

func (h *SettingsHandler) render(c *fiber.Ctx, userID string, selectedProviders string) error {
	isAdmin, err := h.admins.IsAdmin(userID)

	if err != nil {
		return err
	}

	return Render(c, views.Settings(views.SettingsProps{
		IsAdmin:   isAdmin,
		Providers: watchProviders(selectedProviders),
	}))
}

func watchProviders(selectedProviders string) []checkbox.Props {
	var providers []checkbox.Props

	companies := []string{
		"Amazon Video",
		"Apple TV",
		"Disney Plus",
		"HBO Max",
		"Netflix",
		"SF Anytime",
		"SVT",
		"TV4 Play",
		"Viaplay",
	}

	for _, c := range companies {
		providers = append(providers, checkbox.Props{
			Checked: strings.Contains(selectedProviders, c),
			ID:      strings.ToLower(slug.Make(c)),
			Label:   c,
			Name:    "providers",
			Value:   c,
		})
	}

	return providers
}

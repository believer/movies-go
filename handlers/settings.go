package handlers

import (
	"believer/movies/components/list"
	"believer/movies/components/multi-select"
	"believer/movies/db"
	"believer/movies/views"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
)

type SettingsHandler struct {
	repo    db.SettingsQuerier
	admins  db.AdminQuerier
	friends db.FriendQuerier
	imports ImportService
}

func NewSettingsHandler(repo db.SettingsQuerier, admins db.AdminQuerier, friends db.FriendQuerier, imports ImportService) *SettingsHandler {
	return &SettingsHandler{repo, admins, friends, imports}
}

// SettingsRoutes adds the settings routes to the settings group, so the
// router and the tests share them.
func SettingsRoutes(r fiber.Router, h *SettingsHandler) {
	r.Get("/", h.Settings)
	r.Put("/watch-providers", h.SettingsWatchProviders)
	r.Post("/friends", h.AddFriend)
	r.Post("/friends/link", h.LinkFriend)
	r.Put("/friends/:id", h.RenameFriend)
	r.Delete("/friends/:id", h.DeleteFriend)
	r.Delete("/friends/:id/link", h.UnlinkFriend)
	r.Post("/import", h.Import)
	r.Post("/import/:id/step", h.ImportStep)
}

func (h *SettingsHandler) Settings(c *fiber.Ctx) error {
	req := NewRequest(c)

	userId := req.UserID()
	storedProviders, err := h.repo.GetWatchProviders(userId)

	if err != nil {
		return err
	}

	return h.render(c, userId, storedProviders)
}

func (h *SettingsHandler) SettingsWatchProviders(c *fiber.Ctx) error {
	req := NewRequest(c)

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

	return Render(c, views.SettingsWatchProviders(watchProviders(selectedProviders)))
}

func (h *SettingsHandler) render(c *fiber.Ctx, userID string, selectedProviders string) error {
	isAdmin, err := h.admins.IsAdmin(userID)

	if err != nil {
		return err
	}

	friends, err := h.friends.GetFriends(userID)

	if err != nil {
		return err
	}

	job, err := h.imports.Latest(userID)

	if err != nil {
		return err
	}

	return Render(c, views.Settings(views.SettingsProps{
		Friends:   friends,
		Import:    job,
		IsAdmin:   isAdmin,
		Providers: watchProviders(selectedProviders),
	}))
}

// friendError answers a Friends form with the message for a Friend write
// error, or returns the error when it has none.
func friendError(c *fiber.Ctx, target string, name string, err error) error {
	switch {
	case errors.Is(err, db.ErrFriendNameTaken):
		return formError(c, fiber.StatusConflict, target, fmt.Sprintf("You already have a friend called %s", name))
	case errors.Is(err, db.ErrUsernameAsked):
		return formError(c, fiber.StatusConflict, target, fmt.Sprintf("%s is already linked to another friend, or has a pending request", name))
	case errors.Is(err, sql.ErrNoRows):
		return fiber.ErrNotFound
	}

	return err
}

// renderFriends answers a change with the user's Friends, read again.
// Adding keeps the form for a new Friend open, for the next one.
func (h *SettingsHandler) renderFriends(c *fiber.Ctx, userID string, adding bool) error {
	friends, err := h.friends.GetFriends(userID)

	if err != nil {
		return err
	}

	return Render(c, views.SettingsFriends(friends, adding))
}

func (h *SettingsHandler) AddFriend(c *fiber.Ctx) error {
	const target = "#friends-add-error"

	userID := NewRequest(c).UserID()
	name := strings.TrimSpace(c.FormValue("name"))

	if name == "" {
		return formError(c, fiber.StatusUnprocessableEntity, target, "Enter a friend's name")
	}

	if err := h.friends.AddFriend(userID, name); err != nil {
		return friendError(c, target, name, err)
	}

	return h.renderFriends(c, userID, true)
}

func (h *SettingsHandler) RenameFriend(c *fiber.Ctx) error {
	const target = "#friends-rename-error"

	req := NewRequest(c)
	userID := req.UserID()
	id, err := req.ParamID("id")

	if err != nil {
		return err
	}

	name := strings.TrimSpace(c.FormValue("name"))

	if name == "" {
		return formError(c, fiber.StatusUnprocessableEntity, target, "Enter a friend's name")
	}

	if err := h.friends.RenameFriend(id, userID, name); err != nil {
		return friendError(c, target, name, err)
	}

	return h.renderFriends(c, userID, false)
}

// LinkFriend asks an account to link with one of the user's Friends. The
// answer is the same whether the username exists or not.
func (h *SettingsHandler) LinkFriend(c *fiber.Ctx) error {
	const target = "#friends-link-error"

	userID := NewRequest(c).UserID()
	id, err := strconv.Atoi(c.FormValue("friend"))

	if err != nil {
		return formError(c, fiber.StatusUnprocessableEntity, target, "Pick a friend to link")
	}

	username := strings.TrimSpace(c.FormValue("username"))

	if username == "" {
		return formError(c, fiber.StatusUnprocessableEntity, target, "Enter their username")
	}

	if err := h.friends.RequestLink(id, userID, username); err != nil {
		return friendError(c, target, username, err)
	}

	return h.renderFriends(c, userID, false)
}

// UnlinkFriend takes back a request, or unlinks a Friend on both sides.
func (h *SettingsHandler) UnlinkFriend(c *fiber.Ctx) error {
	req := NewRequest(c)
	userID := req.UserID()
	id, err := req.ParamID("id")

	if err != nil {
		return err
	}

	if err := h.friends.Unlink(id, userID); err != nil {
		return friendError(c, "#friends-rename-error", "", err)
	}

	return h.renderFriends(c, userID, false)
}

func (h *SettingsHandler) DeleteFriend(c *fiber.Ctx) error {
	req := NewRequest(c)
	userID := req.UserID()
	id, err := req.ParamID("id")

	if err != nil {
		return err
	}

	if err := h.friends.DeleteFriend(id, userID); err != nil {
		return friendError(c, "#friends-rename-error", "", err)
	}

	return h.renderFriends(c, userID, false)
}

// watchProviders are the providers to pick from, as TMDB and JustWatch name
// them, with the stored ones picked
func watchProviders(selectedProviders string) multiselect.MultiSelectProps {
	companies := []string{
		"Amazon Video",
		"Apple TV",
		"Apple TV Store",
		"Disney Plus",
		"HBO Max",
		"Netflix",
		"SF Anytime",
		"SVT Play",
		"TV4 Play",
		"Viaplay",
	}

	providers := multiselect.MultiSelectProps{Label: "Watch providers", Name: "providers"}

	for _, c := range companies {
		providers.Options = append(providers.Options, list.DataListItem{Label: c, Value: c})

		if hasProvider(selectedProviders, c) {
			providers.Selected = append(providers.Selected, c)
		}
	}

	return providers
}

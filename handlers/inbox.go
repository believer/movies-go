package handlers

import (
	"believer/movies/db"
	"believer/movies/views"
	"database/sql"
	"errors"

	"github.com/gofiber/fiber/v2"
)

type InboxHandler struct {
	friends db.FriendQuerier
}

func NewInboxHandler(friends db.FriendQuerier) *InboxHandler {
	return &InboxHandler{friends}
}

// InboxRoutes adds the Inbox routes to the inbox group, so the router and
// the tests share them.
func InboxRoutes(r fiber.Router, h *InboxHandler) {
	r.Get("/", h.Inbox)
	r.Get("/count", h.Count)
	r.Post("/links/:id", h.AcceptLink)
	r.Delete("/links/:id", h.DeclineLink)
	r.Delete("/suggestions/:id", h.DismissSuggestion)
}

func (h *InboxHandler) Inbox(c *fiber.Ctx) error {
	userID := NewRequest(c).UserID()
	requests, err := h.friends.GetLinkRequests(userID)

	if err != nil {
		return err
	}

	suggestions, err := h.friends.GetWatchSuggestions(userID)

	if err != nil {
		return err
	}

	return Render(c, views.Inbox(requests, suggestions))
}

// Count answers with the nav's link to the Inbox, or nothing when nothing
// waits.
func (h *InboxHandler) Count(c *fiber.Ctx) error {
	userID := NewRequest(c).UserID()
	requests, err := h.friends.CountLinkRequests(userID)

	if err != nil {
		return err
	}

	suggestions, err := h.friends.CountWatchSuggestions(userID)

	if err != nil {
		return err
	}

	return Render(c, views.InboxLink(requests+suggestions))
}

// inboxAnswered tells the nav's badge to count what waits again.
func inboxAnswered(c *fiber.Ctx) {
	c.Set("HX-Trigger", "inbox-answered")
}

// DismissSuggestion answers a Suggested Watch without logging it.
func (h *InboxHandler) DismissSuggestion(c *fiber.Ctx) error {
	userID := NewRequest(c).UserID()
	id, err := NewRequest(c).ParamID("id")

	if err != nil {
		return c.SendStatus(fiber.StatusNotFound)
	}

	err = h.friends.DismissWatchSuggestion(id, userID)

	if errors.Is(err, sql.ErrNoRows) {
		return c.SendStatus(fiber.StatusNotFound)
	}

	if err != nil {
		return err
	}

	suggestions, err := h.friends.GetWatchSuggestions(userID)

	if err != nil {
		return err
	}

	inboxAnswered(c)

	return Render(c, views.InboxSuggestions(suggestions))
}

// renderLinks answers a change with the user's link requests, read again.
func (h *InboxHandler) renderLinks(c *fiber.Ctx, userID string) error {
	requests, err := h.friends.GetLinkRequests(userID)

	if err != nil {
		return err
	}

	inboxAnswered(c)

	return Render(c, views.InboxLinks(requests))
}

func (h *InboxHandler) AcceptLink(c *fiber.Ctx) error {
	return h.answerLink(c, h.friends.AcceptLink)
}

func (h *InboxHandler) DeclineLink(c *fiber.Ctx) error {
	return h.answerLink(c, h.friends.DeclineLink)
}

// answerLink accepts or declines the request of the Friend in the path.
func (h *InboxHandler) answerLink(c *fiber.Ctx, answer func(friendID int, userID string) error) error {
	userID := NewRequest(c).UserID()
	id, err := NewRequest(c).ParamID("id")

	if err != nil {
		return c.SendStatus(fiber.StatusNotFound)
	}

	err = answer(id, userID)

	if errors.Is(err, sql.ErrNoRows) {
		return c.SendStatus(fiber.StatusNotFound)
	}

	if err != nil {
		return err
	}

	return h.renderLinks(c, userID)
}

package handlers

import (
	"believer/movies/db"
	"believer/movies/slug"
	"believer/movies/views"
	"database/sql"
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"
)

type ProfileHandler struct {
	repo db.ProfileQuerier
}

func NewProfileHandler(repo db.ProfileQuerier) *ProfileHandler {
	return &ProfileHandler{repo}
}

// GetProfile shows the Profile of one of the user's linked Friends. Another
// user's Friend, or one not linked both ways, is not found.
func (h *ProfileHandler) GetProfile(c *fiber.Ctx) error {
	userID := NewRequest(c).UserID()
	id, err := slug.NumericID(c.Params("id"))

	if err != nil {
		return NotFound(c)
	}

	friendID, err := strconv.Atoi(id)

	if err != nil {
		return NotFound(c)
	}

	profile, err := h.repo.GetProfile(friendID, userID)

	if errors.Is(err, sql.ErrNoRows) {
		return NotFound(c)
	}

	if err != nil {
		return err
	}

	watches, err := h.repo.GetProfileWatches(friendID, userID)

	if err != nil {
		return err
	}

	genres, err := h.repo.GetProfileGenres(friendID, userID)

	if err != nil {
		return err
	}

	return Render(c, views.Profile(views.ProfileProps{
		Profile: profile,
		Watches: watches,
		Genres:  genres,
	}))
}

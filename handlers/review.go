package handlers

import (
	"believer/movies/components/review"
	"believer/movies/db"
	"believer/movies/types"
	"database/sql"
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"
)

type ReviewHandler struct {
	repo db.ReviewQuerier
}

func NewReviewHandler(repo db.ReviewQuerier) *ReviewHandler {
	return &ReviewHandler{repo}
}

func (h *ReviewHandler) AddMovieReview(c *fiber.Ctx) error {
	req := NewRequest(c)
	movieID := req.Query("movieId")

	return Render(c, review.AddReview(movieID))
}

func (h *ReviewHandler) InsertMovieReview(c *fiber.Ctx) error {
	req := NewRequest(c)
	movieID := req.QueryInt("movieId")
	userID := req.UserID()

	data := new(struct {
		IsPrivate bool   `form:"review_private"`
		Review    string `form:"review"`
	})

	if err := c.BodyParser(data); err != nil {
		return err
	}

	if strings.TrimSpace(data.Review) == "" {
		return formError(c, fiber.StatusUnprocessableEntity, "#"+review.ErrorID, "The review is empty")
	}

	reviewData, err := h.repo.InsertReview(data.Review, data.IsPrivate, userID, movieID)
	if errors.Is(err, db.ErrReviewExists) {
		return formError(c, fiber.StatusConflict, "#"+review.ErrorID, "You've already reviewed this movie")
	}

	if err != nil {
		return err
	}

	InvalidateStatsCache(userID)

	return Render(c, review.Review(reviewData, movieID))
}

func (h *ReviewHandler) EditMovieReview(c *fiber.Ctx) error {
	req := NewRequest(c)
	movieID := req.QueryInt("movieId")
	id := req.Params("id")

	reviewData, err := h.repo.GetReviewByID(id, req.UserID())
	if errors.Is(err, sql.ErrNoRows) {
		return c.SendStatus(fiber.StatusNotFound)
	}

	if err != nil {
		return err
	}

	return Render(c, review.EditReview(reviewData, movieID))
}

func (h *ReviewHandler) UpdateMovieReview(c *fiber.Ctx) error {
	req := NewRequest(c)
	movieID := req.QueryInt("movieId")
	id := req.Params("id")

	data := new(struct {
		Review          string `form:"review"`
		IsPrivateReview bool   `form:"review_private"`
	})

	if err := c.BodyParser(data); err != nil {
		return err
	}

	// Editing a Review down to nothing deletes it
	if strings.TrimSpace(data.Review) == "" {
		c.Set("HX-Retarget", "closest section")
		c.Set("HX-Reswap", "outerHTML")

		return h.DeleteMovieReview(c)
	}

	reviewData, err := h.repo.UpdateReview(id, req.UserID(), data.Review, data.IsPrivateReview)
	if errors.Is(err, sql.ErrNoRows) {
		return c.SendStatus(fiber.StatusNotFound)
	}

	if err != nil {
		return err
	}

	if userID := req.UserID(); userID != "" {
		InvalidateStatsCache(userID)
	}

	return Render(c, review.ReviewContent(reviewData, movieID))
}

func (h *ReviewHandler) DeleteMovieReview(c *fiber.Ctx) error {
	req := NewRequest(c)
	id := req.Params("id")
	movieID := req.QueryInt("movieId")

	err := h.repo.DeleteReview(id, req.UserID())
	if errors.Is(err, sql.ErrNoRows) {
		return c.SendStatus(fiber.StatusNotFound)
	}

	if err != nil {
		return err
	}

	if userID := req.UserID(); userID != "" {
		InvalidateStatsCache(userID)
	}

	return Render(c, review.Review(types.Review{}, movieID))
}

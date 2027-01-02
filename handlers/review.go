package handlers

import (
	"believer/movies/components/review"
	"believer/movies/db"
	"believer/movies/types"
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"
)

type reviewFormData struct {
	Review    string `form:"review"`
	IsPrivate bool   `form:"review_private"`
}

type ReviewHandler struct {
	repo db.ReviewQuerier
}

func NewReviewHandler(repo db.ReviewQuerier) *ReviewHandler {
	return &ReviewHandler{repo}
}

// blankReview reports whether a review's text is empty or only whitespace,
// which is no Review
func blankReview(content string) bool {
	return strings.TrimSpace(content) == ""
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

	var data reviewFormData
	if err := c.BodyParser(&data); err != nil {
		return err
	}

	if blankReview(data.Review) {
		return formError(c, fiber.StatusUnprocessableEntity, "#"+review.ErrorID, "Write a review")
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
	id, err := req.ParamIDString("id")
	if err != nil {
		return err
	}

	reviewData, err := h.repo.GetReviewByID(id, req.UserID())
	if err != nil {
		return notFound(err)
	}

	return Render(c, review.EditReview(reviewData, movieID))
}

func (h *ReviewHandler) UpdateMovieReview(c *fiber.Ctx) error {
	req := NewRequest(c)
	movieID := req.QueryInt("movieId")
	id, err := req.ParamIDString("id")
	if err != nil {
		return err
	}

	var data reviewFormData
	if err := c.BodyParser(&data); err != nil {
		return err
	}

	// Editing a Review down to nothing deletes it, and the whole section
	// goes back to Add review, as for the Delete button
	if blankReview(data.Review) {
		c.Set("HX-Retarget", "closest section")
		c.Set("HX-Reswap", "outerHTML")

		return h.deleteReview(c, id, req.UserID(), movieID)
	}

	reviewData, err := h.repo.UpdateReview(id, req.UserID(), data.Review, data.IsPrivate)
	if err != nil {
		return notFound(err)
	}

	if userID := req.UserID(); userID != "" {
		InvalidateStatsCache(userID)
	}

	return Render(c, review.ReviewContent(reviewData, movieID))
}

func (h *ReviewHandler) DeleteMovieReview(c *fiber.Ctx) error {
	req := NewRequest(c)
	id, err := req.ParamIDString("id")
	if err != nil {
		return err
	}

	return h.deleteReview(c, id, req.UserID(), req.QueryInt("movieId"))
}

// deleteReview deletes the user's Review and renders the movie's Review
// section without it, for the handlers that delete one
func (h *ReviewHandler) deleteReview(c *fiber.Ctx, id string, userID string, movieID int) error {
	if err := h.repo.DeleteReview(id, userID); err != nil {
		return notFound(err)
	}

	if userID != "" {
		InvalidateStatsCache(userID)
	}

	return Render(c, review.Review(types.Review{}, movieID))
}

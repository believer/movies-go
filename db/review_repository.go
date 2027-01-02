package db

import (
	"believer/movies/types"
	"errors"

	"github.com/jmoiron/sqlx"
)

// ErrReviewExists is returned when the user has already reviewed the movie.
// A Review is one per user and movie.
var ErrReviewExists = errors.New("review exists")

type ReviewQuerier interface {
	GetReviewByID(id string, userID string) (types.Review, error)
	InsertReview(content string, private bool, userID string, movieID int) (types.Review, error)
	DeleteReview(id string, userID string) error
	UpdateReview(id string, userID string, content string, private bool) (types.Review, error)
}

type ReviewRepository struct {
	db *sqlx.DB
}

func NewReviewRepository(db *sqlx.DB) *ReviewRepository {
	return &ReviewRepository{db}
}

// GetReviewByID returns the user's Review, or sql.ErrNoRows when the user
// has no Review with the ID.
func (r *ReviewRepository) GetReviewByID(id string, userID string) (types.Review, error) {
	return getRow[types.Review](r.db, `
SELECT
    id,
    content,
    private
FROM
    review
WHERE
    id = $1
    AND user_id = $2
	`, id, userID)
}

// InsertReview adds the user's Review of the movie, or returns
// ErrReviewExists when they have one.
func (r *ReviewRepository) InsertReview(content string, private bool, userID string, movieID int) (types.Review, error) {
	review, err := getRow[types.Review](r.db, `
INSERT INTO review (content, private, user_id, movie_id)
    VALUES ($1, $2, $3, $4)
RETURNING
    id,
    content,
    private
	`, content, private, userID, movieID)
	if isPQError(err, uniqueViolation) {
		return types.Review{}, ErrReviewExists
	}

	return review, err
}

// UpdateReview updates the user's Review, or returns sql.ErrNoRows when the
// user has no Review with the ID.
func (r *ReviewRepository) UpdateReview(id string, userID string, content string, private bool) (types.Review, error) {
	return getRow[types.Review](r.db, `
UPDATE
    review
SET
    content = $1,
    private = $2
WHERE
    id = $3
    AND user_id = $4
RETURNING
    id,
    content,
    private
	`, content, private, id, userID)
}

// DeleteReview deletes the user's Review, or returns sql.ErrNoRows when the
// user has no Review with the ID.
func (r *ReviewRepository) DeleteReview(id string, userID string) error {
	return execRequireRow(r.db, `
DELETE FROM review
WHERE id = $1
    AND user_id = $2
	`, id, userID)
}

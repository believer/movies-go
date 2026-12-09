package db

import (
	"believer/movies/types"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
)

type AdminQuerier interface {
	IsAdmin(userID string) (bool, error)
	SearchMovies(query string) (types.Movies, error)
	GetStaleWatchlistMovies() (types.Movies, error)
}

type AdminRepository struct {
	db *sqlx.DB
}

func NewAdminRepository(db *sqlx.DB) *AdminRepository {
	return &AdminRepository{db}
}

// IsAdmin reports whether the user's role is admin. A missing user isn't.
func (r *AdminRepository) IsAdmin(userID string) (bool, error) {
	var isAdmin bool
	err := r.db.Get(&isAdmin, `SELECT role = 'admin' FROM "user" WHERE id = $1`, userID)

	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}

	return isAdmin, err
}

// SearchMovies finds movies by title or original title, latest release
// first.
func (r *AdminRepository) SearchMovies(query string) (types.Movies, error) {
	var movies types.Movies
	err := r.db.Select(&movies, `
SELECT
    id,
    title,
    release_date,
    updated_at
FROM
    movie
WHERE
    title ILIKE '%' || $1 || '%'
    OR original_title ILIKE '%' || $1 || '%'
ORDER BY
    release_date DESC NULLS LAST,
    id
LIMIT 20`, query)
	return movies, err
}

// GetStaleWatchlistMovies returns movies on anyone's watchlist that have been
// released since their details were last fetched, latest release first.
func (r *AdminRepository) GetStaleWatchlistMovies() (types.Movies, error) {
	var movies types.Movies
	err := r.db.Select(&movies, `
SELECT
    m.id,
    m.title,
    m.release_date,
    m.updated_at
FROM
    movie m
WHERE
    m.release_date <= CURRENT_DATE
    AND m.updated_at < m.release_date
    AND EXISTS (
        SELECT
            1
        FROM
            watchlist w
        WHERE
            w.movie_id = m.id)
ORDER BY
    m.release_date DESC,
    m.id`)
	return movies, err
}

package db

import (
	"believer/movies/types"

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
	return getRowOrZero[bool](r.db, `SELECT role = 'admin' FROM "user" WHERE id = $1`, userID)
}

// SearchMovies finds movies by title or original title, latest release
// first.
func (r *AdminRepository) SearchMovies(query string) (types.Movies, error) {
	return selectRows[types.Movies](r.db, `
SELECT
    id,
    title,
    release_date
FROM
    movie
WHERE
    title ILIKE '%' || $1 || '%'
    OR original_title ILIKE '%' || $1 || '%'
ORDER BY
    release_date DESC NULLS LAST,
    id
LIMIT 20`, query)
}

// GetStaleWatchlistMovies returns movies on anyone's watchlist that have been
// released since their details were last fetched, latest release first.
func (r *AdminRepository) GetStaleWatchlistMovies() (types.Movies, error) {
	return selectRows[types.Movies](r.db, `
SELECT
    m.id,
    m.title,
    m.release_date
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
}

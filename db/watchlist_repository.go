package db

import (
	"believer/movies/types"

	"github.com/jmoiron/sqlx"
)

type WatchlistQuerier interface {
	GetUnreleasedMovies(userID, sortOrder string) (types.Movies, error)
	GetReleasedMovies(userID, sortOrder string) (types.Movies, error)
	GetTBDMovies(userID string) (types.Movies, error)
	DeleteFromWatchlist(id, userID string) error
}

type WatchlistRepository struct {
	db *sqlx.DB
}

func NewWatchlistRepository(db *sqlx.DB) *WatchlistRepository {
	return &WatchlistRepository{db}
}

// watchlistMoviesQuery returns the user's watchlist movies in one section
// ($2: 'unreleased', 'released', or 'tbd'), ordered by release date when $3 is
// true or date added otherwise.
const watchlistMoviesQuery = `
SELECT
    m.id,
    m.title,
    m.imdb_id,
    m.release_date,
    w.created_at
FROM
    watchlist w
    INNER JOIN movie m ON m.id = w.movie_id
WHERE
    w.user_id = $1
    AND CASE $2
        WHEN 'unreleased' THEN m.release_date > CURRENT_DATE
        WHEN 'released' THEN m.release_date <= CURRENT_DATE
        WHEN 'tbd' THEN m.release_date IS NULL
    END
ORDER BY
    CASE WHEN $3 THEN
        m.release_date
    ELSE
        w.created_at
    END ASC,
    w.id
`

func (r *WatchlistRepository) GetUnreleasedMovies(userID, sortOrder string) (types.Movies, error) {
	return selectRows[types.Movies](r.db, watchlistMoviesQuery, userID, "unreleased", sortOrder != "Date added")
}

func (r *WatchlistRepository) GetReleasedMovies(userID, sortOrder string) (types.Movies, error) {
	return selectRows[types.Movies](r.db, watchlistMoviesQuery, userID, "released", sortOrder == "Release date")
}

func (r *WatchlistRepository) GetTBDMovies(userID string) (types.Movies, error) {
	return selectRows[types.Movies](r.db, watchlistMoviesQuery, userID, "tbd", false)
}

func (r *WatchlistRepository) DeleteFromWatchlist(id, userID string) error {
	_, err := r.db.Exec(`
DELETE FROM watchlist
WHERE movie_id = $1
    AND user_id = $2
`, id, userID)
	return err
}

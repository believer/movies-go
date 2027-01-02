package db

import (
	"believer/movies/slug"
	"believer/movies/types"
	"strconv"

	"github.com/jmoiron/sqlx"
)

type Genre struct {
	ID   int    `db:"id"`
	Name string `db:"name"`
}

func (g Genre) Title() string {
	return g.Name
}

func (g Genre) Subtitle() string {
	return ""
}

func (g Genre) Trailing() string {
	return ""
}

func (g Genre) Href() string {
	return slug.URL("genre", g.Name, strconv.Itoa(g.ID))
}

type GenreQuerier interface {
	WatchYearsQuerier
	ListGenres() ([]Genre, error)
	GetGenreName(id string) (string, error)
	GetGenreMovies(id, userID string, offset int) (types.Movies, error)
	GetGenreStats(userID, year string) ([]types.ListItem, error)
}

type GenreRepository struct {
	db *sqlx.DB
	WatchYears
}

func NewGenreRepository(db *sqlx.DB) *GenreRepository {
	return &GenreRepository{db, NewWatchYears(db)}
}

func (r *GenreRepository) ListGenres() ([]Genre, error) {
	return selectRows[[]Genre](r.db, `
		SELECT
		    id,
		    name
		FROM
		    genre
		ORDER BY
		    name ASC
`)
}

func (r *GenreRepository) GetGenreName(id string) (string, error) {
	return getRow[string](r.db, `
SELECT
    name
FROM
    genre
WHERE
    id = $1
`, id)
}

func (r *GenreRepository) GetGenreMovies(id, userID string, offset int) (types.Movies, error) {
	return selectRows[types.Movies](r.db, `
SELECT DISTINCT
    (m.id),
    m.title,
    m.release_date,
    (w.movie_id IS NOT NULL) AS "seen"
FROM
    movie_genre AS t
    INNER JOIN movie m ON m.id = t.movie_id
    LEFT JOIN watched_movie AS w ON w.movie_id = m.id
        AND w.user_id = $2
WHERE
    t.genre_id = $1
ORDER BY
    m.release_date DESC,
    m.id OFFSET $3
LIMIT 50
	`, id, userID, offset)
}

func (r *GenreRepository) GetGenreStats(userID, year string) ([]types.ListItem, error) {
	return selectRows[[]types.ListItem](r.db, `
SELECT
    pc.id,
    pc."name",
    COUNT(DISTINCT s.movie_id) AS count
FROM ( SELECT DISTINCT ON (movie_id)
        movie_id
    FROM
        seen
    WHERE
        user_id = $1
        AND ($2 = 'All'
            OR (NOT approximate_date
                AND EXTRACT(YEAR FROM date) = $2::int))) AS s
    INNER JOIN movie_genre t ON t.movie_id = s.movie_id
    INNER JOIN genre pc ON pc.id = t.genre_id
GROUP BY
    pc.id
ORDER BY
    count DESC,
    pc.id
LIMIT 10
	`, userID, year)
}

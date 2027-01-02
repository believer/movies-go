package db

import (
	"believer/movies/slug"
	"believer/movies/types"

	"github.com/jmoiron/sqlx"
)

type ProductionCountry struct {
	ID   string `db:"id"`
	Name string `db:"name"`
}

func (p ProductionCountry) Title() string {
	return p.Name
}

func (p ProductionCountry) Subtitle() string {
	return ""
}

func (p ProductionCountry) Trailing() string {
	return ""
}

func (p ProductionCountry) Href() string {
	return slug.URL("production-country", p.Name, p.ID)
}

type ProductionCountryQuerier interface {
	WatchYearsQuerier
	ListProductionCountries() ([]ProductionCountry, error)
	GetProductionCountryName(id string) (string, error)
	GetProductionCountryMovies(id, userID string, offset int) (types.Movies, error)
	GetProductionCountryStats(userID, year string) ([]types.ListItem, error)
}

type ProductionCountryRepository struct {
	db *sqlx.DB
	WatchYears
}

func NewProductionCountryRepository(db *sqlx.DB) *ProductionCountryRepository {
	return &ProductionCountryRepository{db, NewWatchYears(db)}
}

func (r *ProductionCountryRepository) ListProductionCountries() ([]ProductionCountry, error) {
	return selectRows[[]ProductionCountry](r.db, `
SELECT
    id,
    name
FROM
    production_country
ORDER BY
    name ASC
`)
}

func (r *ProductionCountryRepository) GetProductionCountryName(id string) (string, error) {
	return getRow[string](r.db, `
SELECT
    name
FROM
    production_country
WHERE
    id = $1
`, id)
}

func (r *ProductionCountryRepository) GetProductionCountryMovies(id, userID string, offset int) (types.Movies, error) {
	return selectRows[types.Movies](r.db, `
SELECT DISTINCT
    (m.id),
    m.title,
    m.release_date,
    (w.movie_id IS NOT NULL) AS "seen"
FROM
    movie_country AS t
    INNER JOIN movie m ON m.id = t.movie_id
    LEFT JOIN watched_movie AS w ON w.movie_id = m.id
        AND w.user_id = $2
WHERE
    t.country_id = $1
ORDER BY
    m.release_date DESC,
    m.id OFFSET $3
LIMIT 50
	`, id, userID, offset)
}

func (r *ProductionCountryRepository) GetProductionCountryStats(userID, year string) ([]types.ListItem, error) {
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
    INNER JOIN movie_country t ON t.movie_id = s.movie_id
    INNER JOIN production_country pc ON pc.id = t.country_id
GROUP BY
    pc.id
ORDER BY
    count DESC,
    pc.id
LIMIT 10
	`, userID, year)
}

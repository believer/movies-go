package db

import (
	"believer/movies/slug"
	"believer/movies/types"

	"github.com/jmoiron/sqlx"
)

type ProductionCompany struct {
	ID   string `db:"id"`
	Name string `db:"name"`
}

func (p ProductionCompany) Title() string {
	return p.Name
}

func (p ProductionCompany) Subtitle() string {
	return ""
}

func (p ProductionCompany) Trailing() string {
	return ""
}

func (p ProductionCompany) Href() string {
	return slug.URL("production-company", p.Name, p.ID)
}

type ProductionCompanyQuerier interface {
	WatchYearsQuerier
	ListProductionCompanies(page int) ([]ProductionCompany, error)
	GetProductionCompanyName(id string) (string, error)
	GetProductionCompanyMovies(id, userID string, offset int) (types.Movies, error)
	GetProductionCompanyStats(userID, year string) ([]types.ListItem, error)
	GetCompanyOwners(id string) ([]types.CompanyOwner, error)
}

type ProductionCompanyRepository struct {
	db *sqlx.DB
	WatchYears
}

func NewProductionCompanyRepository(db *sqlx.DB) *ProductionCompanyRepository {
	return &ProductionCompanyRepository{db, NewWatchYears(db)}
}

func (r *ProductionCompanyRepository) ListProductionCompanies(page int) ([]ProductionCompany, error) {
	return selectRows[[]ProductionCompany](r.db, `
		SELECT
		    id,
		    name
		FROM
		    production_company
		ORDER BY
		    name ASC,
		    id OFFSET $1
		LIMIT 50
`, (page-1)*50)
}

func (r *ProductionCompanyRepository) GetProductionCompanyName(id string) (string, error) {
	return getRow[string](r.db, `
SELECT
    name
FROM
    production_company
WHERE
    id = $1
`, id)
}

func (r *ProductionCompanyRepository) GetProductionCompanyMovies(id, userID string, offset int) (types.Movies, error) {
	return selectRows[types.Movies](r.db, `
SELECT DISTINCT
    (m.id),
    m.title,
    m.release_date,
    (w.movie_id IS NOT NULL) AS "seen"
FROM
    movie_company AS t
    INNER JOIN movie m ON m.id = t.movie_id
    LEFT JOIN watched_movie AS w ON w.movie_id = m.id
        AND w.user_id = $2
WHERE
    t.company_id = $1
ORDER BY
    m.release_date DESC,
    m.id OFFSET $3
LIMIT 50
	`, id, userID, offset)
}

func (r *ProductionCompanyRepository) GetProductionCompanyStats(userID, year string) ([]types.ListItem, error) {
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
    INNER JOIN movie_company t ON t.movie_id = s.movie_id
    INNER JOIN production_company pc ON pc.id = t.company_id
GROUP BY
    pc.id
ORDER BY
    count DESC,
    pc.id
LIMIT 10
	`, userID, year)
}

func (r *ProductionCompanyRepository) GetCompanyOwners(id string) ([]types.CompanyOwner, error) {
	return selectRows[[]types.CompanyOwner](r.db, `
SELECT
    p.id,
    p.name,
    o.founded,
    o.owned
FROM
    production_company AS pc
    INNER JOIN own_company AS o ON o.company_tmdb_id = pc.tmdb_id
    INNER JOIN person AS p ON p.original_id = o.person_tmdb_id
WHERE
    pc.id = $1
ORDER BY
    p.name,
    p.id
`, id)
}

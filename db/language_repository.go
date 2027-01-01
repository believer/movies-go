package db

import (
	"believer/movies/slug"
	"believer/movies/types"
	"strconv"

	"github.com/jmoiron/sqlx"
)

type Language struct {
	ID          int    `db:"id"`
	Name        string `db:"name"`
	EnglishName string `db:"english_name"`
}

func (l Language) Title() string {
	return l.EnglishName
}

func (l Language) Subtitle() string {
	return l.Name
}

func (l Language) Trailing() string {
	return l.Name
}

func (l Language) Href() string {
	return slug.URL("language", l.EnglishName, strconv.Itoa(l.ID))
}

// Repo
// =====================================================

type LanguageQuerier interface {
	WatchYearsQuerier
	ListLanguages() ([]Language, error)
	GetLanguageName(id string) (string, error)
	GetLanguageMovies(id, userID string, offset int) (types.Movies, error)
	GetLanguageStats(userID, year string) ([]types.ListItem, error)
}

type LanguageRepository struct {
	db *sqlx.DB
	WatchYears
}

func NewLanguageRepository(db *sqlx.DB) *LanguageRepository {
	return &LanguageRepository{db, NewWatchYears(db)}
}

func (r *LanguageRepository) ListLanguages() ([]Language, error) {
	var items []Language
	err := r.db.Select(&items, listLanguagesQuery)
	return items, err
}

func (r *LanguageRepository) GetLanguageName(id string) (string, error) {
	var name string
	err := r.db.Get(&name, languageNameQuery, id)
	return name, err
}

func (r *LanguageRepository) GetLanguageMovies(id, userID string, offset int) (types.Movies, error) {
	var movies types.Movies
	err := r.db.Select(&movies, languageMoviesQuery, id, userID, offset)
	return movies, err
}

func (r *LanguageRepository) GetLanguageStats(userID, year string) ([]types.ListItem, error) {
	var stats []types.ListItem
	err := r.db.Select(&stats, languageStatsQuery, userID, year)
	return stats, err
}

// Queries
// =====================================================

const listLanguagesQuery = `
		SELECT
		    id,
		    name,
		    english_name
		FROM
		    "language"
		ORDER BY
		    english_name ASC
`

const languageNameQuery = `
SELECT
    name
FROM
    LANGUAGE
WHERE
    id = $1
`

const languageMoviesQuery = `
SELECT DISTINCT
    (m.id),
    m.title,
    m.release_date,
    (w.movie_id IS NOT NULL) AS "seen"
FROM
    movie_language AS t
    INNER JOIN movie m ON m.id = t.movie_id
    LEFT JOIN watched_movie AS w ON w.movie_id = m.id
        AND w.user_id = $2
WHERE
    t.language_id = $1
ORDER BY
    m.release_date DESC,
    m.id OFFSET $3
LIMIT 50
	`

const languageStatsQuery = `
SELECT
    pc.id,
    pc."name",
    pc.english_name AS link_name,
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
    INNER JOIN movie_language t ON t.movie_id = s.movie_id
    INNER JOIN
    LANGUAGE pc
    ON pc.id = t.language_id
GROUP BY
    pc.id
ORDER BY
    count DESC,
    pc.id
LIMIT 10
	`

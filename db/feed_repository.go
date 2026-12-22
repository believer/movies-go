package db

import (
	"believer/movies/types"

	"github.com/jmoiron/sqlx"
)

type FeedQuerier interface {
	SearchMovies(query string) (types.Movies, error)
	SearchPersons(query string, job string) (types.Persons, error)
	SearchMoviesByRating(rating string, userID string) (types.Movies, error)
	GetFeedMovies(userID string, offset int) (types.Movies, error)
}

type FeedRepository struct {
	db *sqlx.DB
}

func NewFeedRepository(db *sqlx.DB) *FeedRepository {
	return &FeedRepository{db}
}

func (r *FeedRepository) SearchMovies(query string) (types.Movies, error) {
	var movies types.Movies
	err := r.db.Select(&movies, `
SELECT
    m.id,
    m.title,
    COALESCE(m.overview, '') AS overview,
    m.release_date AS watched_at,
    COALESCE(ARRAY_TO_JSON(ARRAY (
                SELECT
                    jsonb_build_object('id', s2.id::text, 'name', s2.name, 'number_in_series', ms2.number_in_series)
                FROM movie_series ms2
                JOIN series s2 ON s2.id = ms2.series_id
                WHERE
                    ms2.movie_id = m.id ORDER BY s2.name ASC)), '[]') AS all_series
FROM
    movie AS m
WHERE
    m.title ILIKE '%' || $1 || '%'
    OR m.original_title ILIKE '%' || $1 || '%'
    OR EXISTS (
        SELECT
            1
        FROM
            movie_series ms
            INNER JOIN series se ON se.id = ms.series_id
        WHERE
            ms.movie_id = m.id
            AND se.name ILIKE '%' || $1 || '%')
ORDER BY
    CASE
        WHEN lower(m.title) = lower($1) THEN 0
        WHEN m.title ILIKE $1 || '%' THEN 1
        WHEN m.original_title ILIKE $1 || '%' THEN 2
        WHEN m.title ILIKE '%' || $1 || '%' OR m.original_title ILIKE '%' || $1 || '%' THEN 3
        ELSE 4
    END,
    m.release_date DESC,
    m.id
	`, query)
	return movies, err
}

func (r *FeedRepository) SearchPersons(query string, job string) (types.Persons, error) {
	var persons types.Persons
	err := r.db.Select(&persons, `
SELECT
    p.id,
    p.name,
    count(DISTINCT mp.movie_id)
FROM
    person p
    INNER JOIN movie_person mp ON mp.person_id = p.id
WHERE
    p."name" ILIKE '%' || $1 || '%'
    AND ($2 = '' OR mp.job::text = $2)
GROUP BY
    p.id
ORDER BY
    CASE
        WHEN lower(p.name) = lower($1) THEN 0
        WHEN p.name ILIKE $1 || '%' THEN 1
        ELSE 2
    END,
    COUNT(DISTINCT mp.movie_id) DESC,
    p.id
LIMIT 100
	`, query, job)
	return persons, err
}

func (r *FeedRepository) SearchMoviesByRating(rating string, userID string) (types.Movies, error) {
	var movies types.Movies
	err := r.db.Select(&movies, `
SELECT
    m.id,
    m.title,
    COALESCE(m.overview, '') AS overview,
    m.release_date AS watched_at,
    COALESCE(ARRAY_TO_JSON(ARRAY (
                SELECT
                    jsonb_build_object('id', s2.id::text, 'name', s2.name, 'number_in_series', ms2.number_in_series)
                FROM movie_series ms2
                JOIN series s2 ON s2.id = ms2.series_id
                WHERE
                    ms2.movie_id = m.id ORDER BY s2.name ASC)), '[]') AS all_series
FROM
    movie AS m
    INNER JOIN latest_rating AS r ON r.movie_id = m.id
        AND r.user_id = $2
WHERE
    r.rating = $1
ORDER BY
    m.release_date DESC,
    m.id
	`, rating, userID)
	return movies, err
}

func (r *FeedRepository) GetFeedMovies(userID string, offset int) (types.Movies, error) {
	var movies types.Movies
	err := r.db.Select(&movies, `
SELECT
    m.id,
    m.title,
    COALESCE(m.overview, '') AS overview,
    m.release_date,
    s.date AS watched_at,
    s.approximate_date,
    COALESCE(ARRAY_TO_JSON(ARRAY (
                SELECT
                    jsonb_build_object('id', s2.id::text, 'name', s2.name, 'number_in_series', ms2.number_in_series)
                FROM movie_series ms2
                JOIN series s2 ON s2.id = ms2.series_id
                WHERE
                    ms2.movie_id = m.id ORDER BY s2.name ASC)), '[]') AS all_series
FROM
    seen AS s
    INNER JOIN movie AS m ON m.id = s.movie_id
WHERE
    user_id = $2
ORDER BY
    s.date DESC,
    -- Of two Watches at one time, the one logged last
    s.id DESC OFFSET $1
LIMIT 20
	`, offset, userID)
	return movies, err
}

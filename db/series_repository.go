package db

import (
	"believer/movies/types"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

var (
	// ErrSeriesNameTaken is returned when another series has the name.
	ErrSeriesNameTaken = errors.New("series name taken")
	// ErrSeriesLoop is returned when a series would become its own
	// ancestor, which would loop the recursive series queries.
	ErrSeriesLoop = errors.New("series would be its own ancestor")
	// ErrSeriesNotEmpty is returned when deleting a series that has movies,
	// parents or child series.
	ErrSeriesNotEmpty = errors.New("series not empty")
	// ErrAlreadyInSeries is returned when the movie is already in the
	// series, under any number.
	ErrAlreadyInSeries = errors.New("movie already in series")
)

// Repo
// =====================================================

type SeriesQuerier interface {
	GetSeriesByID(id string) (types.Series, error)
	GetSeriesMovies(id, userID string) ([]types.SeriesMovies, error)
	SearchSeries(query string) ([]types.Series, error)
	GetSeriesNames() ([]string, error)
	GetAdminSeries(id int) (types.AdminSeries, error)
	CreateSeries(name, parentName string) (int, error)
	RenameSeries(id int, name string) error
	DeleteSeries(id int) error
	AddSeriesParent(id int, parentName string) error
	RemoveSeriesParent(id, parentID int) error
	SearchMoviesToAdd(id int, query string) (types.Movies, error)
	AddMoviesToSeries(id int, movies []MovieNumber) error
	SetMovieNumber(id, movieID int, number float64) error
	RemoveMovieFromSeries(id, movieID int) error
}

type SeriesRepository struct {
	db *sqlx.DB
}

func NewSeriesRepository(db *sqlx.DB) *SeriesRepository {
	return &SeriesRepository{db}
}

func (r *SeriesRepository) GetSeriesByID(id string) (types.Series, error) {
	var series types.Series
	err := r.db.Get(&series, seriesByIDQuery, id)
	return series, err
}

func (r *SeriesRepository) GetSeriesMovies(id, userID string) ([]types.SeriesMovies, error) {
	var movies []types.SeriesMovies
	err := r.db.Select(&movies, seriesMoviesQuery, id, userID)
	return movies, err
}

// SearchSeries finds series by name, in name order.
func (r *SeriesRepository) SearchSeries(query string) ([]types.Series, error) {
	var series []types.Series
	err := r.db.Select(&series, `
SELECT
    id,
    name
FROM
    series
WHERE
    name ILIKE '%' || $1 || '%'
ORDER BY
    name,
    id
LIMIT 20`, query)
	return series, err
}

// GetSeriesNames returns the names of all series, in name order.
func (r *SeriesRepository) GetSeriesNames() ([]string, error) {
	var names []string
	err := r.db.Select(&names, `SELECT name FROM series ORDER BY name`)
	return names, err
}

// GetAdminSeries returns the series with its parents and child series in
// name order, and its own movies in series order.
func (r *SeriesRepository) GetAdminSeries(id int) (types.AdminSeries, error) {
	var series types.AdminSeries
	err := r.db.Get(&series, adminSeriesQuery, id)
	return series, err
}

// CreateSeries creates a series and returns its ID. A parentName places it
// under that series, which is created when no series has the name.
func (r *SeriesRepository) CreateSeries(name, parentName string) (int, error) {
	if name == parentName {
		return 0, ErrSeriesLoop
	}

	var id int

	err := r.inTx(func(tx *sqlx.Tx) error {
		err := tx.Get(&id, `INSERT INTO series (name) VALUES ($1) RETURNING id`, name)

		if isPQError(err, uniqueViolation) {
			return ErrSeriesNameTaken
		}

		if err != nil || parentName == "" {
			return err
		}

		return addParent(tx, id, parentName)
	})

	return id, err
}

func (r *SeriesRepository) RenameSeries(id int, name string) error {
	result, err := r.db.Exec(`UPDATE series SET name = $2 WHERE id = $1`, id, name)

	if isPQError(err, uniqueViolation) {
		return ErrSeriesNameTaken
	}

	if err != nil {
		return err
	}

	return requireRow(result)
}

// DeleteSeries deletes a series without movies, parents or child series.
func (r *SeriesRepository) DeleteSeries(id int) error {
	result, err := r.db.Exec(`
DELETE FROM series s
WHERE s.id = $1
    AND NOT EXISTS (
        SELECT
            1
        FROM
            movie_series ms
        WHERE
            ms.series_id = s.id)
    AND NOT EXISTS (
        SELECT
            1
        FROM
            series_parents sp
        WHERE
            sp.series_id = s.id
            OR sp.parent_id = s.id)`, id)

	if err != nil {
		return err
	}

	if err := requireRow(result); !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	var exists bool

	if err := r.db.Get(&exists, `SELECT EXISTS (SELECT 1 FROM series WHERE id = $1)`, id); err != nil {
		return err
	}

	if exists {
		return ErrSeriesNotEmpty
	}

	return sql.ErrNoRows
}

// AddSeriesParent places the series under the series named parentName,
// which is created when no series has the name.
func (r *SeriesRepository) AddSeriesParent(id int, parentName string) error {
	return r.inTx(func(tx *sqlx.Tx) error {
		return addParent(tx, id, parentName)
	})
}

func (r *SeriesRepository) RemoveSeriesParent(id, parentID int) error {
	_, err := r.db.Exec(`DELETE FROM series_parents WHERE series_id = $1 AND parent_id = $2`, id, parentID)
	return err
}

// SearchMoviesToAdd finds movies by title or original title, latest release
// first, leaving out the series' own movies.
func (r *SeriesRepository) SearchMoviesToAdd(id int, query string) (types.Movies, error) {
	var movies types.Movies
	err := r.db.Select(&movies, `
SELECT
    m.id,
    m.title,
    m.release_date
FROM
    movie m
WHERE (m.title ILIKE '%' || $2 || '%'
    OR m.original_title ILIKE '%' || $2 || '%')
AND NOT EXISTS (
    SELECT
        1
    FROM
        movie_series ms
    WHERE
        ms.series_id = $1
        AND ms.movie_id = m.id)
ORDER BY
    m.release_date DESC NULLS LAST,
    m.id
LIMIT 20`, id, query)
	return movies, err
}

// MovieNumber is a movie and its number in a series.
type MovieNumber struct {
	MovieID int
	Number  float64
}

// AddMoviesToSeries adds the movies under their numbers, all of them or none.
func (r *SeriesRepository) AddMoviesToSeries(id int, movies []MovieNumber) error {
	return r.inTx(func(tx *sqlx.Tx) error {
		for _, m := range movies {
			if err := addMovieToSeries(tx, id, m.MovieID, m.Number); err != nil {
				return err
			}
		}

		return nil
	})
}

func addMovieToSeries(tx *sqlx.Tx, id, movieID int, number float64) error {
	result, err := tx.Exec(`
INSERT INTO movie_series (series_id, movie_id, number_in_series)
SELECT
    $1,
    $2,
    $3
WHERE
    NOT EXISTS (
        SELECT
            1
        FROM
            movie_series
        WHERE
            series_id = $1
            AND movie_id = $2)`, id, movieID, number)

	if isPQError(err, foreignKeyViolation) {
		return sql.ErrNoRows
	}

	if err != nil {
		return err
	}

	// No row means the NOT EXISTS found the movie
	if err := requireRow(result); errors.Is(err, sql.ErrNoRows) {
		return ErrAlreadyInSeries
	} else {
		return err
	}
}

func (r *SeriesRepository) SetMovieNumber(id, movieID int, number float64) error {
	result, err := r.db.Exec(`
UPDATE
    movie_series
SET
    number_in_series = $3
WHERE
    series_id = $1
    AND movie_id = $2`, id, movieID, number)

	if err != nil {
		return err
	}

	return requireRow(result)
}

func (r *SeriesRepository) RemoveMovieFromSeries(id, movieID int) error {
	_, err := r.db.Exec(`DELETE FROM movie_series WHERE series_id = $1 AND movie_id = $2`, id, movieID)
	return err
}

func (r *SeriesRepository) inTx(fn func(tx *sqlx.Tx) error) error {
	tx, err := r.db.Beginx()

	if err != nil {
		return err
	}

	defer tx.Rollback()

	if err := fn(tx); err != nil {
		return err
	}

	return tx.Commit()
}

// addParent places the series under the series named parentName, creating
// that series when it's missing. Adding a parent twice changes nothing.
func addParent(tx *sqlx.Tx, id int, parentName string) error {
	var parentID int

	err := tx.Get(&parentID, `
INSERT INTO series (name)
    VALUES ($1)
ON CONFLICT (name)
    DO UPDATE SET
        name = EXCLUDED.name
    RETURNING
        id`, parentName)

	if err != nil {
		return err
	}

	var loops bool

	if err := tx.Get(&loops, seriesLoopQuery, id, parentID); err != nil {
		return err
	}

	if loops {
		return ErrSeriesLoop
	}

	_, err = tx.Exec(`
INSERT INTO series_parents (series_id, parent_id)
    VALUES ($1, $2)
ON CONFLICT
    DO NOTHING`, id, parentID)

	if isPQError(err, foreignKeyViolation) {
		return sql.ErrNoRows
	}

	return err
}

const (
	uniqueViolation     = "23505"
	foreignKeyViolation = "23503"
)

func isPQError(err error, code string) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && string(pqErr.Code) == code
}

// Queries
// =====================================================

// seriesLoopQuery reports whether placing series $1 under series $2 would
// make $1 its own ancestor: $2 is $1 or one of its descendants.
const seriesLoopQuery = `
WITH RECURSIVE descendants AS (
    SELECT
        $1::integer AS id
    UNION
    SELECT
        sp.series_id
    FROM
        series_parents sp
        INNER JOIN descendants d ON sp.parent_id = d.id
)
SELECT
    EXISTS (
        SELECT
            1
        FROM
            descendants
        WHERE
            id = $2)
`

const adminSeriesQuery = `
SELECT
    s.id,
    s.name,
    COALESCE((
        SELECT
            json_agg(json_build_object('id', p.id, 'name', p.name) ORDER BY p.name, p.id)
        FROM series_parents sp
        INNER JOIN series p ON p.id = sp.parent_id
    WHERE
        sp.series_id = s.id), '[]') AS parents,
    COALESCE((
        SELECT
            json_agg(json_build_object('id', c.id, 'name', c.name) ORDER BY c.name, c.id)
        FROM series_parents sp
        INNER JOIN series c ON c.id = sp.series_id
    WHERE
        sp.parent_id = s.id), '[]') AS children,
    COALESCE((
        SELECT
            json_agg(json_build_object('id', m.id, 'title', m.title, 'releaseDate', to_char(m.release_date, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), 'numberInSeries', ms.number_in_series) ORDER BY ms.number_in_series, m.id)
        FROM movie_series ms
        INNER JOIN movie m ON m.id = ms.movie_id
    WHERE
        ms.series_id = s.id), '[]') AS movies
FROM
    series s
WHERE
    s.id = $1
`

const seriesByIDQuery = `
SELECT
    s.id,
    s.name,
    array_to_json(coalesce(array_agg(json_build_object('id', sp.parent_id, 'name', spp.name)) FILTER (WHERE sp.parent_id IS NOT NULL), '{}'::json[])) AS parent_series
FROM
    series AS s
    LEFT JOIN series_parents AS sp ON sp.series_id = s.id
    LEFT JOIN series AS spp ON spp.id = sp.parent_id
WHERE
    s.id = $1
GROUP BY
    s.id
`

const seriesMoviesQuery = `
WITH RECURSIVE series_hierarchy AS (
    -- Base case: Start with the specified series
    SELECT
        $1::integer AS series_id,
        0 AS depth
    UNION ALL
    -- Recursive case: Find all child series using the join table
    SELECT
        sp.series_id,
        sh.depth + 1
    FROM
        series_parents sp
        INNER JOIN series_hierarchy sh ON sp.parent_id = sh.series_id
),
-- A series under two parents is reached twice: keep it once, at the
-- shallowest depth
descendants AS (
    SELECT
        series_id,
        MIN(depth) AS depth
    FROM
        series_hierarchy
    GROUP BY
        series_id
)
SELECT
    sh.series_id AS "id",
    s.name AS "name",
    ARRAY_TO_JSON(COALESCE(array_agg(json_build_object('id', m.id, 'title', m.title, 'releaseDate', to_char(m.release_date, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), 'numberInSeries', ms.number_in_series, 'seen', (w.movie_id IS NOT NULL), 'runtime', m.runtime, 'rating', r.rating)
            ORDER BY ms.number_in_series ASC, m.id ASC) FILTER (WHERE m.id IS NOT NULL), '{}'::json[])) AS movies
FROM
    descendants sh
    INNER JOIN series s ON s.id = sh.series_id
    LEFT JOIN movie_series ms ON ms.series_id = sh.series_id
    LEFT JOIN movie m ON m.id = ms.movie_id
    LEFT JOIN latest_rating AS r ON r.movie_id = m.id
        AND r.user_id = $2
    LEFT JOIN watched_movie AS w ON w.movie_id = m.id
        AND w.user_id = $2
GROUP BY
    sh.series_id,
    sh.depth,
    s.name
ORDER BY
    sh.depth,
    s.name,
    sh.series_id
`

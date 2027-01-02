package db

import (
	"believer/movies/types"
	"database/sql"
	"errors"
	"strings"

	"github.com/jmoiron/sqlx"
)

// ErrLocationNameTaken is returned when another of the user's Locations has
// the name, in any case.
var ErrLocationNameTaken = errors.New("location name taken")

type LocationItem struct {
	ID   int    `db:"id"`
	Name string `db:"name"`
}

func (l LocationItem) Title() string    { return l.Name }
func (l LocationItem) Subtitle() string { return "" }
func (l LocationItem) Trailing() string { return "" }
func (l LocationItem) Href() string {
	return types.Location{ID: l.ID, Name: l.Name}.LinkTo()
}

type LocationQuerier interface {
	WatchYearsQuerier
	GetLocations(userID string) ([]types.Location, error)
	ListLocations(userID string) ([]LocationItem, error)
	AddLocation(userID string, name string) error
	RenameLocation(id int, userID string, name string) error
	DeleteLocation(id int, userID string) error
	GetLocationName(id string, userID string) (string, error)
	GetLocationMovies(id string, userID string, offset int) (types.Movies, error)
	GetLocationStats(userID string, year string) ([]types.ListItem, error)
}

type LocationRepository struct {
	db *sqlx.DB
	WatchYears
}

func NewLocationRepository(db *sqlx.DB) *LocationRepository {
	return &LocationRepository{db, NewWatchYears(db)}
}

// GetLocations returns the user's Locations by name, with how many Watches
// list each.
func (r *LocationRepository) GetLocations(userID string) ([]types.Location, error) {
	return selectRows[[]types.Location](r.db, `
SELECT
    l.id,
    l.name,
    COUNT(s.id) AS watches
FROM
    location l
    LEFT JOIN seen s ON s.location_id = l.id
        AND s.user_id = l.user_id
WHERE
    l.user_id = $1
GROUP BY
    l.id
ORDER BY
    lower(l.name),
    l.id
`, userID)
}

// ListLocations returns the user's Locations by name for the index page.
func (r *LocationRepository) ListLocations(userID string) ([]LocationItem, error) {
	return selectRows[[]LocationItem](r.db, `
SELECT
    id,
    name
FROM
    location
WHERE
    user_id = $1
ORDER BY
    lower(name),
    id
`, userID)
}

func (r *LocationRepository) AddLocation(userID string, name string) error {
	_, err := r.db.Exec(`INSERT INTO location (user_id, name) VALUES ($1, $2)`, userID, name)

	if isPQError(err, uniqueViolation) {
		return ErrLocationNameTaken
	}

	return err
}

// RenameLocation renames the user's Location, or returns sql.ErrNoRows when
// the user has no Location with the ID.
func (r *LocationRepository) RenameLocation(id int, userID string, name string) error {
	err := execRequireRow(r.db, `UPDATE location SET name = $3 WHERE id = $1 AND user_id = $2`, id, userID, name)

	if isPQError(err, uniqueViolation) {
		return ErrLocationNameTaken
	}

	return err
}

// DeleteLocation removes the user's Location, or returns sql.ErrNoRows when
// the user has no Location with the ID. Watches referencing it keep their
// rows with location_id set to NULL.
func (r *LocationRepository) DeleteLocation(id int, userID string) error {
	return execRequireRow(r.db, `DELETE FROM location WHERE id = $1 AND user_id = $2`, id, userID)
}

// GetLocationName returns the name of the user's Location, or sql.ErrNoRows
// when the user has no Location with the ID.
func (r *LocationRepository) GetLocationName(id string, userID string) (string, error) {
	return getRow[string](r.db, `
SELECT
    name
FROM
    location
WHERE
    id = $1
    AND user_id = $2
`, id, userID)
}

// GetLocationMovies returns the distinct movies the user watched at the
// Location, newest release first.
func (r *LocationRepository) GetLocationMovies(id string, userID string, offset int) (types.Movies, error) {
	return selectRows[types.Movies](r.db, `
SELECT
    m.id,
    m.title,
    m.release_date,
    TRUE AS "seen"
FROM
    seen s
    INNER JOIN location l ON l.id = s.location_id
    INNER JOIN movie m ON m.id = s.movie_id
WHERE
    s.location_id = $1
    AND s.user_id = $2
    AND l.user_id = $2
GROUP BY
    m.id
ORDER BY
    m.release_date DESC,
    m.id OFFSET $3
LIMIT 50
`, id, userID, offset)
}

// GetLocationStats returns the user's top Locations by Watch count, filtered
// by year when year is not "All". Approximate Watches are excluded when
// filtering by year.
func (r *LocationRepository) GetLocationStats(userID string, year string) ([]types.ListItem, error) {
	return selectRows[[]types.ListItem](r.db, `
SELECT
    l.id,
    l.name,
    COUNT(*) AS count
FROM
    seen s
    INNER JOIN location l ON l.id = s.location_id
WHERE
    s.user_id = $1
    AND l.user_id = $1
    AND ($2 = 'All'
        OR (NOT s.approximate_date
            AND EXTRACT(YEAR FROM s.date) = $2::int))
GROUP BY
    l.id
ORDER BY
    count DESC,
    l.id
LIMIT 10
`, userID, year)
}

// ResolveLocationID returns the ID of the user's Location with name in any
// case, creating it when missing. An empty or blank name returns NULL.
func ResolveLocationID(tx *sqlx.Tx, userID string, name string) (sql.NullInt64, error) {
	name = strings.TrimSpace(name)

	if name == "" {
		return sql.NullInt64{}, nil
	}

	if _, err := tx.Exec(`
INSERT INTO location (user_id, name)
    VALUES ($1, $2)
ON CONFLICT (user_id, lower(name))
    DO NOTHING`, userID, name); err != nil {
		return sql.NullInt64{}, err
	}

	var id int64
	if err := tx.Get(&id, `
SELECT
    id
FROM
    location
WHERE
    user_id = $1
    AND lower(name) = lower($2)`, userID, name); err != nil {
		return sql.NullInt64{}, err
	}

	return sql.NullInt64{Int64: id, Valid: true}, nil
}

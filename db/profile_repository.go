package db

import (
	"believer/movies/types"

	"github.com/jmoiron/sqlx"
)

// ProfileQuerier reads a linked Friend's Profile. Each method takes the
// user's Friend and reads through linked_friend, so it finds nothing unless
// the Friend is the user's and linked both ways.
type ProfileQuerier interface {
	GetProfile(friendID int, userID string) (types.Profile, error)
	GetProfileWatches(friendID int, userID string) (types.Movies, error)
	GetProfileGenres(friendID int, userID string) ([]types.ListItem, error)
}

type ProfileRepository struct {
	db *sqlx.DB
}

func NewProfileRepository(db *sqlx.DB) *ProfileRepository {
	return &ProfileRepository{db}
}

// GetProfile returns the Profile of the user's linked Friend, or
// sql.ErrNoRows when the user has no Friend with the ID linked both ways.
func (r *ProfileRepository) GetProfile(friendID int, userID string) (types.Profile, error) {
	var profile types.Profile
	err := r.db.Get(&profile, `
SELECT
    lf.id AS friend_id,
    lf.name,
    lf.username,
    (
        SELECT
            COUNT(*)
        FROM
            seen_with sw
            INNER JOIN seen s ON s.id = sw.seen_id
        WHERE
            sw.friend_id = lf.id
            AND s.user_id = lf.user_id) AS watched_together,
    (
        SELECT
            MAX(s.date)
        FROM
            seen_with sw
            INNER JOIN seen s ON s.id = sw.seen_id
        WHERE
            sw.friend_id = lf.id
            AND s.user_id = lf.user_id) AS last_together,
    (
        SELECT
            COUNT(*)
        FROM
            watched_movie w
        WHERE
            w.user_id = lf.linked_user_id) AS movies,
    (
        SELECT
            COUNT(DISTINCT s.movie_id)
        FROM
            seen s
        WHERE
            s.user_id = lf.linked_user_id
            AND s.date >= date_trunc('year', now())
            AND NOT s.approximate_date) AS movies_this_year,
    (
        SELECT
            COALESCE(AVG(r.rating), 0)
        FROM
            latest_rating r
        WHERE
            r.user_id = lf.linked_user_id) AS average_rating
FROM
    linked_friend lf
WHERE
    lf.id = $1
    AND lf.user_id = $2
`, friendID, userID)
	return profile, err
}

// GetProfileWatches returns the last 10 Watches of the user's linked Friend,
// with the Friend's Ratings.
func (r *ProfileRepository) GetProfileWatches(friendID int, userID string) (types.Movies, error) {
	var movies types.Movies
	err := r.db.Select(&movies, `
SELECT
    m.id,
    m.title,
    s.date AS watched_at,
    r.rating
FROM
    linked_friend lf
    INNER JOIN seen s ON s.user_id = lf.linked_user_id
    INNER JOIN movie m ON m.id = s.movie_id
    LEFT JOIN latest_rating r ON r.movie_id = m.id
        AND r.user_id = lf.linked_user_id
WHERE
    lf.id = $1
    AND lf.user_id = $2
ORDER BY
    s.date DESC,
    s.id DESC
LIMIT 10
`, friendID, userID)
	return movies, err
}

// GetProfileGenres returns the genres of the most movies the user's linked
// Friend watched, up to 5.
func (r *ProfileRepository) GetProfileGenres(friendID int, userID string) ([]types.ListItem, error) {
	var genres []types.ListItem
	err := r.db.Select(&genres, `
SELECT
    g.name,
    g.id::text AS id,
    COUNT(*) AS count
FROM
    linked_friend lf
    INNER JOIN watched_movie w ON w.user_id = lf.linked_user_id
    INNER JOIN movie_genre mg ON mg.movie_id = w.movie_id
    INNER JOIN genre g ON g.id = mg.genre_id
WHERE
    lf.id = $1
    AND lf.user_id = $2
GROUP BY
    g.id
ORDER BY
    count DESC,
    g.name,
    g.id
LIMIT 5
`, friendID, userID)
	return genres, err
}

package db

import (
	"believer/movies/types"

	"github.com/jmoiron/sqlx"
)

// Suggested Watches (see GLOSSARY.md). A user sees theirs through the
// open_watch_suggestion view.

// suggestWatch suggests the Watch to the users its linked Friends are, and
// takes back unanswered suggestions to users no longer on it.
func suggestWatch(tx *sqlx.Tx, seenID string) error {
	_, err := tx.Exec(`
DELETE FROM watch_suggestion
WHERE seen_id = $1
    AND answered_at IS NULL
    AND user_id NOT IN (
        SELECT
            lf.linked_user_id
        FROM
            seen_with sw
            INNER JOIN linked_friend lf ON lf.id = sw.friend_id
        WHERE
            sw.seen_id = $1)`, seenID)

	if err != nil {
		return err
	}

	_, err = tx.Exec(`
INSERT INTO watch_suggestion (seen_id, user_id)
SELECT
    sw.seen_id,
    lf.linked_user_id
FROM
    seen_with sw
    INNER JOIN linked_friend lf ON lf.id = sw.friend_id
WHERE
    sw.seen_id = $1
ON CONFLICT
    DO NOTHING`, seenID)

	return err
}

// GetWatchSuggestions returns the Watches suggested to the user, latest
// first.
func (r *FriendRepository) GetWatchSuggestions(userID string) ([]types.WatchSuggestion, error) {
	var suggestions []types.WatchSuggestion
	err := r.db.Select(&suggestions, `
SELECT
    o.id,
    o.movie_id,
    m.title,
    m.imdb_id,
    o.watched_at,
    o.friend_id,
    o.friend_name,
    o.logged_at
FROM
    open_watch_suggestion o
    INNER JOIN movie m ON m.id = o.movie_id
WHERE
    o.user_id = $1
ORDER BY
    o.watched_at DESC,
    o.id
`, userID)
	return suggestions, err
}

func (r *FriendRepository) CountWatchSuggestions(userID string) (int, error) {
	var count int
	err := r.db.Get(&count, `SELECT COUNT(*) FROM open_watch_suggestion WHERE user_id = $1`, userID)
	return count, err
}

// DismissWatchSuggestion answers the user's suggestion without a Watch, or
// returns sql.ErrNoRows when the user has no unanswered suggestion with the
// ID.
func (r *FriendRepository) DismissWatchSuggestion(id int, userID string) error {
	result, err := r.db.Exec(`
UPDATE
    watch_suggestion
SET
    answered_at = now()
WHERE
    id = $1
    AND user_id = $2
    AND answered_at IS NULL`, id, userID)

	if err != nil {
		return err
	}

	return requireRow(result)
}

// GetWatchSuggestion returns the user's suggestion, to fill in the Watch
// form, or sql.ErrNoRows when the user has no open suggestion with the ID.
func (r *MovieRepository) GetWatchSuggestion(id int, userID string) (types.WatchSuggestion, error) {
	var suggestion types.WatchSuggestion
	err := r.db.Get(&suggestion, `
SELECT
    o.id,
    o.movie_id,
    m.title,
    m.imdb_id,
    o.watched_at,
    o.friend_id,
    o.friend_name,
    o.logged_at
FROM
    open_watch_suggestion o
    INNER JOIN movie m ON m.id = o.movie_id
WHERE
    o.id = $1
    AND o.user_id = $2
`, id, userID)
	return suggestion, err
}

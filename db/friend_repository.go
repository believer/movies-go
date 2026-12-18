package db

import (
	"believer/movies/types"
	"errors"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

var (
	// ErrFriendNameTaken is returned when another of the user's Friends has
	// the name, in any case.
	ErrFriendNameTaken = errors.New("friend name taken")
	// ErrUsernameAsked is returned when another of the user's Friends is
	// linked to the username, or asked to be.
	ErrUsernameAsked = errors.New("username asked")
)

type FriendQuerier interface {
	GetFriends(userID string) ([]types.Friend, error)
	AddFriend(userID string, name string) error
	RenameFriend(id int, userID string, name string) error
	DeleteFriend(id int, userID string) error
	RequestLink(id int, userID string, username string) error
	Unlink(id int, userID string) error
	GetLinkRequests(userID string) ([]types.LinkRequest, error)
	CountLinkRequests(userID string) (int, error)
	AcceptLink(friendID int, userID string) error
	DeclineLink(friendID int, userID string) error
	GetWatchSuggestions(userID string) ([]types.WatchSuggestion, error)
	CountWatchSuggestions(userID string) (int, error)
	DismissWatchSuggestion(id int, userID string) error
}

type FriendRepository struct {
	db *sqlx.DB
}

func NewFriendRepository(db *sqlx.DB) *FriendRepository {
	return &FriendRepository{db}
}

// GetFriends returns the user's Friends by name, with how many Watches list
// each.
func (r *FriendRepository) GetFriends(userID string) ([]types.Friend, error) {
	var friends []types.Friend
	err := r.db.Select(&friends, `
SELECT
    f.id,
    f.name,
    COUNT(sw.seen_id) AS watches,
    COALESCE(f.link_username, '') AS username,
    f.linked_user_id IS NOT NULL AS linked
FROM
    friend f
    LEFT JOIN seen_with sw ON sw.friend_id = f.id
WHERE
    f.user_id = $1
GROUP BY
    f.id
ORDER BY
    lower(f.name),
    f.id
`, userID)
	return friends, err
}

func (r *FriendRepository) AddFriend(userID string, name string) error {
	_, err := r.db.Exec(`INSERT INTO friend (user_id, name) VALUES ($1, $2)`, userID, name)

	if isPQError(err, uniqueViolation) {
		return ErrFriendNameTaken
	}

	return err
}

// RenameFriend renames the user's Friend, or returns sql.ErrNoRows when the
// user has no Friend with the ID.
func (r *FriendRepository) RenameFriend(id int, userID string, name string) error {
	result, err := r.db.Exec(`UPDATE friend SET name = $3 WHERE id = $1 AND user_id = $2`, id, userID, name)

	if isPQError(err, uniqueViolation) {
		return ErrFriendNameTaken
	}

	if err != nil {
		return err
	}

	return requireRow(result)
}

// AddWatchFriends lists Friends on the user's Watch: the user's Friends with
// the IDs, and with the names in any case. A name the user has no Friend for
// adds one. IDs of other users' Friends are skipped. It then suggests the
// Watch to the linked Friends on it, and takes it back from the others.
func AddWatchFriends(tx *sqlx.Tx, seenID string, userID string, ids []string, names []string) error {
	if len(names) > 0 {
		_, err := tx.Exec(`
INSERT INTO friend (user_id, name)
SELECT
    $1,
    UNNEST($2::text[])
ON CONFLICT (user_id, lower(name))
    DO NOTHING`, userID, pq.Array(names))

		if err != nil {
			return err
		}
	}

	if len(ids) == 0 && len(names) == 0 {
		return suggestWatch(tx, seenID)
	}

	_, err := tx.Exec(`
INSERT INTO seen_with (seen_id, friend_id)
SELECT
    $1,
    id
FROM
    friend
WHERE
    user_id = $2
    AND (id = ANY ($3::int[])
        OR lower(name) = ANY (
            SELECT
                lower(n)
            FROM
                UNNEST($4::text[]) AS n))
ON CONFLICT
    DO NOTHING`, seenID, userID, pq.Array(ids), pq.Array(names))

	if err != nil {
		return err
	}

	return suggestWatch(tx, seenID)
}

// DeleteFriend deletes the user's Friend, which takes them off the user's
// Watches and unlinks them on the other side, or returns sql.ErrNoRows when
// the user has no Friend with the ID.
func (r *FriendRepository) DeleteFriend(id int, userID string) error {
	tx, err := r.db.Beginx()

	if err != nil {
		return err
	}

	defer tx.Rollback()

	_, err = tx.Exec(`
UPDATE
    friend
SET
    link_username = NULL,
    asked_user_id = NULL,
    linked_user_id = NULL
WHERE
    user_id = (
        SELECT
            linked_user_id
        FROM
            friend
        WHERE
            id = $1
            AND user_id = $2)
    AND linked_user_id = $2`, id, userID)

	if err != nil {
		return err
	}

	result, err := tx.Exec(`DELETE FROM friend WHERE id = $1 AND user_id = $2`, id, userID)

	if err != nil {
		return err
	}

	if err := requireRow(result); err != nil {
		return err
	}

	return tx.Commit()
}

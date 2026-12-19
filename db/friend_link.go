package db

import (
	"believer/movies/types"
	"database/sql"
	"fmt"
)

// Linking a Friend to their account (see Linked friend in GLOSSARY.md). A
// Friend's link_username is the username asked, and asked_user_id is the
// account whose username matched it, ignoring case, when the request was
// made. Both stay once linked.
// linked_user_id is set once that account accepts.

// RequestLink asks the username's account to link with the user's Friend.
// The username needn't exist: then the request reaches no one, not even an
// account that takes the username later. It returns sql.ErrNoRows when the
// user has no unlinked Friend with the ID.
func (r *FriendRepository) RequestLink(id int, userID string, username string) error {
	result, err := r.db.Exec(`
UPDATE
    friend
SET
    link_username = $3,
    asked_user_id = (
        SELECT
            id
        FROM
            "user"
        WHERE
            lower(username) = lower($3))
WHERE
    id = $1
    AND user_id = $2
    AND linked_user_id IS NULL`, id, userID, username)

	if isPQError(err, uniqueViolation) {
		return ErrUsernameAsked
	}

	if err != nil {
		return err
	}

	return requireRow(result)
}

// Unlink takes back the user's request for their Friend, or unlinks the
// Friend on both sides. It returns sql.ErrNoRows when the user has no Friend
// with the ID.
func (r *FriendRepository) Unlink(id int, userID string) error {
	tx, err := r.db.Beginx()

	if err != nil {
		return err
	}

	defer tx.Rollback()

	var linkedUserID sql.NullInt64

	err = tx.Get(&linkedUserID, `
UPDATE
    friend f
SET
    link_username = NULL,
    asked_user_id = NULL,
    linked_user_id = NULL
FROM
    friend old
WHERE
    f.id = $1
    AND f.user_id = $2
    AND old.id = f.id
RETURNING
    old.linked_user_id`, id, userID)

	if err != nil {
		return err
	}

	if linkedUserID.Valid {
		_, err = tx.Exec(`
UPDATE
    friend
SET
    link_username = NULL,
    asked_user_id = NULL,
    linked_user_id = NULL
WHERE
    user_id = $1
    AND linked_user_id = $2`, linkedUserID.Int64, userID)

		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

// GetLinkRequests returns the requests to the user's account from other
// users, by the asking user's name.
func (r *FriendRepository) GetLinkRequests(userID string) ([]types.LinkRequest, error) {
	var requests []types.LinkRequest
	err := r.db.Select(&requests, `
SELECT
    f.id AS friend_id,
    u.name,
    u.username
FROM
    friend f
    INNER JOIN "user" u ON u.id = f.user_id
WHERE
    f.asked_user_id = $1
    AND f.linked_user_id IS NULL
    AND f.user_id != $1
ORDER BY
    u.name,
    f.id
`, userID)
	return requests, err
}

func (r *FriendRepository) CountLinkRequests(userID string) (int, error) {
	var count int
	err := r.db.Get(&count, `
SELECT
    COUNT(*)
FROM
    friend f
WHERE
    f.asked_user_id = $1
    AND f.linked_user_id IS NULL
    AND f.user_id != $1
`, userID)
	return count, err
}

// AcceptLink accepts the request of another user's Friend, and links a
// Friend of the user's to the asking user: the one that asked them already,
// else the one with their name, else a new one. It returns sql.ErrNoRows
// when no request to the user has the ID.
func (r *FriendRepository) AcceptLink(friendID int, userID string) error {
	tx, err := r.db.Beginx()

	if err != nil {
		return err
	}

	defer tx.Rollback()

	var asker struct {
		ID       int    `db:"id"`
		Name     string `db:"name"`
		Username string `db:"username"`
	}

	err = tx.Get(&asker, `
UPDATE
    friend f
SET
    linked_user_id = $2
FROM
    "user" u
WHERE
    f.id = $1
    AND f.asked_user_id = $2
    AND f.linked_user_id IS NULL
    AND f.user_id != $2
    AND u.id = f.user_id
RETURNING
    u.id,
    u.name,
    u.username`, friendID, userID)

	if err != nil {
		return err
	}

	// The Friend that asked the asking user's username already, even before
	// their account existed
	result, err := tx.Exec(`
UPDATE
    friend
SET
    asked_user_id = $3,
    linked_user_id = $3
WHERE
    user_id = $1
    AND lower(link_username) = lower($2)`, userID, asker.Username, asker.ID)

	if err != nil {
		return err
	}

	if n, err := result.RowsAffected(); err != nil || n > 0 {
		return commitIf(tx, err)
	}

	// The Friend with their name
	result, err = tx.Exec(`
UPDATE
    friend
SET
    link_username = $3,
    asked_user_id = $4,
    linked_user_id = $4
WHERE
    user_id = $1
    AND lower(name) = lower($2)
    AND link_username IS NULL`, userID, asker.Name, asker.Username, asker.ID)

	if err != nil {
		return err
	}

	if n, err := result.RowsAffected(); err != nil || n > 0 {
		return commitIf(tx, err)
	}

	// A new one, with the username after a name another Friend has
	_, err = tx.Exec(`
INSERT INTO friend (user_id, name, link_username, asked_user_id, linked_user_id)
SELECT
    $1,
    CASE WHEN EXISTS (
        SELECT
            1
        FROM
            friend
        WHERE
            user_id = $1
            AND lower(name) = lower($2)) THEN
        $5
    ELSE
        $2
    END,
    $3,
    $4,
    $4`, userID, asker.Name, asker.Username, asker.ID, fmt.Sprintf("%s (%s)", asker.Name, asker.Username))

	return commitIf(tx, err)
}

// DeclineLink forgets the request of another user's Friend. It returns
// sql.ErrNoRows when no request to the user has the ID.
func (r *FriendRepository) DeclineLink(friendID int, userID string) error {
	result, err := r.db.Exec(`
UPDATE
    friend
SET
    link_username = NULL,
    asked_user_id = NULL
WHERE
    id = $1
    AND asked_user_id = $2
    AND linked_user_id IS NULL
    AND user_id != $2`, friendID, userID)

	if err != nil {
		return err
	}

	return requireRow(result)
}

// commitIf commits the transaction unless err is set.
func commitIf(tx interface{ Commit() error }, err error) error {
	if err != nil {
		return err
	}

	return tx.Commit()
}

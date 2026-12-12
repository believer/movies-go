package db

import (
	"believer/movies/types"
	"errors"

	"github.com/jmoiron/sqlx"
)

// ErrFriendNameTaken is returned when another of the user's Friends has the
// name, in any case.
var ErrFriendNameTaken = errors.New("friend name taken")

type FriendQuerier interface {
	GetFriends(userID string) ([]types.Friend, error)
	AddFriend(userID string, name string) error
	RenameFriend(id int, userID string, name string) error
	DeleteFriend(id int, userID string) error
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
    COUNT(sw.seen_id) AS watches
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

// DeleteFriend deletes the user's Friend, which takes them off the user's
// Watches, or returns sql.ErrNoRows when the user has no Friend with the ID.
func (r *FriendRepository) DeleteFriend(id int, userID string) error {
	result, err := r.db.Exec(`DELETE FROM friend WHERE id = $1 AND user_id = $2`, id, userID)

	if err != nil {
		return err
	}

	return requireRow(result)
}

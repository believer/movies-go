package db

import (
	"believer/movies/types"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testFriends struct {
	testStats
	repo *FriendRepository
	// robin is user 1's Friend, on two of their Watches. sam is user 2's.
	robin, sam int
}

func setupFriends(t *testing.T) testFriends {
	t.Helper()

	ts := setupStats(t)
	robin := ts.friend(t, 1, "Robin")
	sam := ts.friend(t, 2, "Sam")

	heat := ts.movie(t, "Heat")

	for _, date := range []string{"2020-01-01", "2021-01-01"} {
		var seenID int
		require.NoError(t, ts.db.Get(&seenID, `INSERT INTO seen (user_id, movie_id, date) VALUES (1, $1, $2) RETURNING id`, heat, date))
		ts.exec(t, `INSERT INTO seen_with (seen_id, friend_id) VALUES ($1, $2)`, seenID, robin)
	}

	return testFriends{ts, NewFriendRepository(ts.db), robin, sam}
}

// friendsOf returns the user's Friends.
func (tf testFriends) friendsOf(t *testing.T, userID string) []types.Friend {
	t.Helper()

	friends, err := tf.repo.GetFriends(userID)
	require.NoError(t, err)

	return friends
}

func TestFriendRepositoryGetFriends(t *testing.T) {
	tf := setupFriends(t)
	// Added last, so ordering by ID puts it last
	alex := tf.friend(t, 1, "alex")

	assert.Equal(t, []types.Friend{
		{ID: alex, Name: "alex", Watches: 0},
		{ID: tf.robin, Name: "Robin", Watches: 2},
	}, tf.friendsOf(t, "1"))
}

func TestAddFriend(t *testing.T) {
	t.Run("adds a Friend", func(t *testing.T) {
		tf := setupFriends(t)

		require.NoError(t, tf.repo.AddFriend("1", "Alex"))

		friends := tf.friendsOf(t, "1")
		require.Len(t, friends, 2)
		assert.Equal(t, "Alex", friends[0].Name)
	})

	t.Run("a name another user's Friend has", func(t *testing.T) {
		tf := setupFriends(t)

		require.NoError(t, tf.repo.AddFriend("1", "Sam"))
	})

	t.Run("returns ErrFriendNameTaken for a name the user has in any case", func(t *testing.T) {
		tf := setupFriends(t)

		assert.ErrorIs(t, tf.repo.AddFriend("1", "robin"), ErrFriendNameTaken)
	})
}

func TestRenameFriend(t *testing.T) {
	t.Run("renames the user's Friend", func(t *testing.T) {
		tf := setupFriends(t)

		require.NoError(t, tf.repo.RenameFriend(tf.robin, "1", "Robyn"))

		assert.Equal(t, []types.Friend{{ID: tf.robin, Name: "Robyn", Watches: 2}}, tf.friendsOf(t, "1"))
	})

	t.Run("changes only the case", func(t *testing.T) {
		tf := setupFriends(t)

		require.NoError(t, tf.repo.RenameFriend(tf.robin, "1", "ROBIN"))

		assert.Equal(t, "ROBIN", tf.friendsOf(t, "1")[0].Name)
	})

	t.Run("returns ErrFriendNameTaken for another of the user's Friends", func(t *testing.T) {
		tf := setupFriends(t)
		tf.friend(t, 1, "Alex")

		assert.ErrorIs(t, tf.repo.RenameFriend(tf.robin, "1", "alex"), ErrFriendNameTaken)
	})

	t.Run("doesn't rename another user's Friend", func(t *testing.T) {
		tf := setupFriends(t)

		assert.ErrorIs(t, tf.repo.RenameFriend(tf.sam, "1", "Robyn"), sql.ErrNoRows)
		assert.Equal(t, "Sam", tf.friendsOf(t, "2")[0].Name)
	})
}

func TestDeleteFriend(t *testing.T) {
	t.Run("deletes the user's Friend and takes them off their Watches", func(t *testing.T) {
		tf := setupFriends(t)

		require.NoError(t, tf.repo.DeleteFriend(tf.robin, "1"))

		assert.Empty(t, tf.friendsOf(t, "1"))

		var watches, seenWith int
		require.NoError(t, tf.db.Get(&watches, `SELECT count(*) FROM seen WHERE user_id = 1`))
		require.NoError(t, tf.db.Get(&seenWith, `SELECT count(*) FROM seen_with`))
		assert.Equal(t, 2, watches)
		assert.Zero(t, seenWith)
	})

	t.Run("doesn't delete another user's Friend", func(t *testing.T) {
		tf := setupFriends(t)

		assert.ErrorIs(t, tf.repo.DeleteFriend(tf.sam, "1"), sql.ErrNoRows)
		assert.Len(t, tf.friendsOf(t, "2"), 1)
	})
}

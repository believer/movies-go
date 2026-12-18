package db

import (
	"believer/movies/types"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// friendNamed returns the user's Friend with the name.
func (tf testFriends) friendNamed(t *testing.T, userID string, name string) types.Friend {
	t.Helper()

	for _, f := range tf.friendsOf(t, userID) {
		if f.Name == name {
			return f
		}
	}

	t.Fatalf("user %s has no Friend %s", userID, name)

	return types.Friend{}
}

// accept has user2 accept the request of user 1's Robin.
func (tf testFriends) accept(t *testing.T) {
	t.Helper()

	require.NoError(t, tf.repo.RequestLink(tf.robin, "1", "user2"))
	require.NoError(t, tf.repo.AcceptLink(tf.robin, "2"))
}

func TestRequestLink(t *testing.T) {
	t.Run("asks a username, which needn't exist", func(t *testing.T) {
		tf := setupFriends(t)

		require.NoError(t, tf.repo.RequestLink(tf.robin, "1", "nobody"))

		robin := tf.friendNamed(t, "1", "Robin")
		assert.Equal(t, "nobody", robin.Username)
		assert.False(t, robin.Linked)
	})

	t.Run("returns ErrUsernameAsked when another of the user's Friends asked it", func(t *testing.T) {
		tf := setupFriends(t)
		alex := tf.friend(t, 1, "Alex")
		require.NoError(t, tf.repo.RequestLink(alex, "1", "user2"))

		assert.ErrorIs(t, tf.repo.RequestLink(tf.robin, "1", "user2"), ErrUsernameAsked)
	})

	t.Run("returns ErrUsernameAsked for the username in another case", func(t *testing.T) {
		tf := setupFriends(t)
		alex := tf.friend(t, 1, "Alex")
		require.NoError(t, tf.repo.RequestLink(alex, "1", "nobody"))

		assert.ErrorIs(t, tf.repo.RequestLink(tf.robin, "1", "NOBODY"), ErrUsernameAsked)
	})

	t.Run("doesn't ask for another user's Friend", func(t *testing.T) {
		tf := setupFriends(t)

		assert.ErrorIs(t, tf.repo.RequestLink(tf.sam, "1", "user1"), sql.ErrNoRows)
		assert.Empty(t, tf.friendNamed(t, "2", "Sam").Username)
	})
}

func TestGetLinkRequests(t *testing.T) {
	tf := setupFriends(t)
	tf.seedUser(t, 3)
	require.NoError(t, tf.repo.RequestLink(tf.robin, "1", "user2"))
	// Asking yourself is no request
	require.NoError(t, tf.repo.RequestLink(tf.sam, "2", "user2"))

	requests, err := tf.repo.GetLinkRequests("2")
	require.NoError(t, err)
	assert.Equal(t, []types.LinkRequest{{FriendID: tf.robin, Name: "user1", Username: "user1"}}, requests)

	count, err := tf.repo.CountLinkRequests("2")
	require.NoError(t, err)
	assert.Equal(t, 1, count)

	for _, userID := range []string{"1", "3"} {
		requests, err := tf.repo.GetLinkRequests(userID)
		require.NoError(t, err)
		assert.Empty(t, requests, userID)
	}

	t.Run("reaches the account in another case", func(t *testing.T) {
		tf := setupFriends(t)
		require.NoError(t, tf.repo.RequestLink(tf.robin, "1", "USER2"))

		requests, err := tf.repo.GetLinkRequests("2")
		require.NoError(t, err)
		assert.Equal(t, []types.LinkRequest{{FriendID: tf.robin, Name: "user1", Username: "user1"}}, requests)
	})

	t.Run("doesn't reach an account created after the request", func(t *testing.T) {
		tf := setupFriends(t)
		require.NoError(t, tf.repo.RequestLink(tf.robin, "1", "user3"))
		tf.seedUser(t, 3)

		requests, err := tf.repo.GetLinkRequests("3")
		require.NoError(t, err)
		assert.Empty(t, requests)

		count, err := tf.repo.CountLinkRequests("3")
		require.NoError(t, err)
		assert.Zero(t, count)
	})
}

func TestAcceptLink(t *testing.T) {
	t.Run("links both ways, adding a Friend for the requester", func(t *testing.T) {
		tf := setupFriends(t)

		tf.accept(t)

		robin := tf.friendNamed(t, "1", "Robin")
		assert.Equal(t, "user2", robin.Username)
		assert.True(t, robin.Linked)

		back := tf.friendNamed(t, "2", "user1")
		assert.Equal(t, "user1", back.Username)
		assert.True(t, back.Linked)

		requests, err := tf.repo.GetLinkRequests("2")
		require.NoError(t, err)
		assert.Empty(t, requests)
	})

	t.Run("links the Friend that asked the requester already", func(t *testing.T) {
		tf := setupFriends(t)
		require.NoError(t, tf.repo.RequestLink(tf.sam, "2", "user1"))

		tf.accept(t)

		assert.True(t, tf.friendNamed(t, "2", "Sam").Linked)
		assert.Len(t, tf.friendsOf(t, "2"), 1)
	})

	t.Run("links the Friend that asked the requester's username, in any case, before their account existed", func(t *testing.T) {
		tf := setupFriends(t)
		require.NoError(t, tf.repo.RequestLink(tf.sam, "2", "USER3"))
		tf.seedUser(t, 3)
		kim := tf.friend(t, 3, "Kim")
		require.NoError(t, tf.repo.RequestLink(kim, "3", "user2"))

		require.NoError(t, tf.repo.AcceptLink(kim, "2"))

		assert.True(t, tf.friendNamed(t, "2", "Sam").Linked)
		assert.Len(t, tf.friendsOf(t, "2"), 1)
	})

	t.Run("links the Friend with the requester's name", func(t *testing.T) {
		tf := setupFriends(t)
		tf.friend(t, 2, "USER1")

		tf.accept(t)

		assert.True(t, tf.friendNamed(t, "2", "USER1").Linked)
		assert.Len(t, tf.friendsOf(t, "2"), 2)
	})

	t.Run("adds the username to a name a Friend linked to someone else has", func(t *testing.T) {
		tf := setupFriends(t)
		tf.seedUser(t, 3)
		other := tf.friend(t, 2, "user1")
		tf.exec(t, `UPDATE friend SET link_username = 'user3', linked_user_id = 3 WHERE id = $1`, other)

		tf.accept(t)

		assert.True(t, tf.friendNamed(t, "2", "user1 (user1)").Linked)
	})

	t.Run("doesn't accept a request to another user", func(t *testing.T) {
		tf := setupFriends(t)
		tf.seedUser(t, 3)
		require.NoError(t, tf.repo.RequestLink(tf.robin, "1", "user2"))

		assert.ErrorIs(t, tf.repo.AcceptLink(tf.robin, "3"), sql.ErrNoRows)
		assert.False(t, tf.friendNamed(t, "1", "Robin").Linked)
	})

	t.Run("doesn't accept a request made before the account existed", func(t *testing.T) {
		tf := setupFriends(t)
		require.NoError(t, tf.repo.RequestLink(tf.robin, "1", "user3"))
		tf.seedUser(t, 3)

		assert.ErrorIs(t, tf.repo.AcceptLink(tf.robin, "3"), sql.ErrNoRows)
		assert.False(t, tf.friendNamed(t, "1", "Robin").Linked)
		assert.ErrorIs(t, tf.repo.DeclineLink(tf.robin, "3"), sql.ErrNoRows)
	})
}

func TestDeclineLink(t *testing.T) {
	t.Run("forgets the request", func(t *testing.T) {
		tf := setupFriends(t)
		require.NoError(t, tf.repo.RequestLink(tf.robin, "1", "user2"))

		require.NoError(t, tf.repo.DeclineLink(tf.robin, "2"))

		assert.Empty(t, tf.friendNamed(t, "1", "Robin").Username)
		assert.Len(t, tf.friendsOf(t, "2"), 1)
	})

	t.Run("doesn't decline a request to another user", func(t *testing.T) {
		tf := setupFriends(t)
		tf.seedUser(t, 3)
		require.NoError(t, tf.repo.RequestLink(tf.robin, "1", "user2"))

		assert.ErrorIs(t, tf.repo.DeclineLink(tf.robin, "3"), sql.ErrNoRows)
		assert.Equal(t, "user2", tf.friendNamed(t, "1", "Robin").Username)
	})
}

func TestUnlink(t *testing.T) {
	t.Run("unlinks both ways from either side", func(t *testing.T) {
		tf := setupFriends(t)
		tf.accept(t)

		back := tf.friendNamed(t, "2", "user1")
		require.NoError(t, tf.repo.Unlink(back.ID, "2"))

		for _, f := range []types.Friend{tf.friendNamed(t, "1", "Robin"), tf.friendNamed(t, "2", "user1")} {
			assert.Empty(t, f.Username, f.Name)
			assert.False(t, f.Linked, f.Name)
		}

		// The Friends keep their Watches
		assert.Equal(t, 2, tf.friendNamed(t, "1", "Robin").Watches)
	})

	t.Run("takes back a request", func(t *testing.T) {
		tf := setupFriends(t)
		require.NoError(t, tf.repo.RequestLink(tf.robin, "1", "user2"))

		require.NoError(t, tf.repo.Unlink(tf.robin, "1"))

		requests, err := tf.repo.GetLinkRequests("2")
		require.NoError(t, err)
		assert.Empty(t, requests)
	})

	t.Run("doesn't unlink another user's Friend", func(t *testing.T) {
		tf := setupFriends(t)
		tf.accept(t)

		assert.ErrorIs(t, tf.repo.Unlink(tf.robin, "2"), sql.ErrNoRows)
		assert.True(t, tf.friendNamed(t, "1", "Robin").Linked)
	})
}

func TestDeleteLinkedFriend(t *testing.T) {
	tf := setupFriends(t)
	tf.accept(t)

	require.NoError(t, tf.repo.DeleteFriend(tf.robin, "1"))

	back := tf.friendNamed(t, "2", "user1")
	assert.Empty(t, back.Username)
	assert.False(t, back.Linked)
}

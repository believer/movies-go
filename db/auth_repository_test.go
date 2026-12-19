package db

import (
	"believer/movies/db/dbtest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateUser(t *testing.T) {
	setup := func(t *testing.T) *AuthRepository {
		conn := dbtest.Open(t)
		dbtest.Truncate(t, conn, "user")

		return NewAuthRepository(conn)
	}

	t.Run("adds the user with their name, and returns their ID", func(t *testing.T) {
		repo := setup(t)

		id, err := repo.CreateUser("Ada Lovelace", "ada", "hash")
		require.NoError(t, err)

		user, err := repo.GetUserForLogin("ada")
		require.NoError(t, err)
		assert.Equal(t, id, user.ID)
		assert.Equal(t, "hash", user.PasswordHash)

		var name string
		require.NoError(t, repo.db.Get(&name, `SELECT name FROM "user" WHERE id = $1`, id))
		assert.Equal(t, "Ada Lovelace", name)
	})

	t.Run("a username that's taken", func(t *testing.T) {
		repo := setup(t)

		_, err := repo.CreateUser("Ada Lovelace", "ada", "hash")
		require.NoError(t, err)

		_, err = repo.CreateUser("Ada Byron", "ada", "other hash")
		assert.ErrorIs(t, err, ErrUsernameTaken)
	})

	t.Run("a username that's taken in another case", func(t *testing.T) {
		repo := setup(t)

		_, err := repo.CreateUser("Ada Lovelace", "ada", "hash")
		require.NoError(t, err)

		_, err = repo.CreateUser("Ada Byron", "ADA", "other hash")
		assert.ErrorIs(t, err, ErrUsernameTaken)
	})
}

func TestGetUserForLogin(t *testing.T) {
	conn := dbtest.Open(t)
	dbtest.Truncate(t, conn, "user")
	repo := NewAuthRepository(conn)

	id, err := repo.CreateUser("Ada Lovelace", "ada", "hash")
	require.NoError(t, err)

	user, err := repo.GetUserForLogin("Ada")
	require.NoError(t, err)
	assert.Equal(t, id, user.ID)
}

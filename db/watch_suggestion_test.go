package db

import (
	"believer/movies/types"
	"database/sql"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// suggestionDate is when user 1 watched Ronin with Robin, who is user 2
var suggestionDate = time.Date(2022, 6, 1, 20, 0, 0, 0, time.UTC)

type testSuggestion struct {
	testProfile
	friends *FriendRepository
	movies  *MovieRepository
	ronin   int
	// seenID is user 1's Watch of Ronin with Robin
	seenID string
}

// setupSuggestion has user 1 log a Watch of Ronin with Robin, linked to
// user 2.
func setupSuggestion(t *testing.T) testSuggestion {
	t.Helper()

	tp := setupProfile(t)
	ts := testSuggestion{
		testProfile: tp,
		friends:     NewFriendRepository(tp.db),
		movies:      NewMovieRepository(tp.db),
		ronin:       tp.movie(t, "Ronin"),
	}
	ts.seenID = ts.logWatch(t, "1", ts.ronin, suggestionDate, strconv.Itoa(tp.robin))

	return ts
}

// logWatch logs a Watch for the user with their Friends with the IDs, as
// Movie intake does, and returns its ID.
func (ts testSuggestion) logWatch(t *testing.T, userID string, movieID int, date time.Time, friendIDs ...string) string {
	t.Helper()

	tx, err := ts.db.Beginx()
	require.NoError(t, err)
	defer tx.Rollback()

	var seenID int
	require.NoError(t, tx.Get(&seenID, `INSERT INTO seen (user_id, movie_id, date) VALUES ($1, $2, $3) RETURNING id`, userID, movieID, date))
	require.NoError(t, AddWatchFriends(tx, strconv.Itoa(seenID), userID, friendIDs, nil))
	require.NoError(t, tx.Commit())

	return strconv.Itoa(seenID)
}

func (ts testSuggestion) suggestions(t *testing.T, userID string) []types.WatchSuggestion {
	t.Helper()

	suggestions, err := ts.friends.GetWatchSuggestions(userID)
	require.NoError(t, err)

	count, err := ts.friends.CountWatchSuggestions(userID)
	require.NoError(t, err)
	assert.Equal(t, len(suggestions), count, "count")

	return suggestions
}

func TestWatchSuggestions(t *testing.T) {
	t.Run("a Watch with a linked Friend is suggested to them", func(t *testing.T) {
		ts := setupSuggestion(t)

		suggestions := ts.suggestions(t, "2")
		require.Len(t, suggestions, 1)

		s := suggestions[0]
		assert.Equal(t, ts.ronin, s.MovieID)
		assert.Equal(t, "Ronin", s.Title)
		assert.True(t, suggestionDate.Equal(s.WatchedAt), s.WatchedAt)
		// User 2's Friend for user 1
		assert.Equal(t, ts.friendNamed(t, "2", "user1").ID, s.FriendID)
		assert.Equal(t, "user1", s.FriendName)
		assert.False(t, s.LoggedAt.Valid)

		assert.Empty(t, ts.suggestions(t, "1"))
	})

	t.Run("a Watch with a Friend who isn't linked suggests nothing", func(t *testing.T) {
		ts := setupSuggestion(t)
		alex := ts.friend(t, 1, "Alex")
		ts.logWatch(t, "1", ts.movie(t, "Alien"), suggestionDate, strconv.Itoa(alex))

		assert.Len(t, ts.suggestions(t, "2"), 1)
	})

	t.Run("taking the Friend off the Watch takes the suggestion back", func(t *testing.T) {
		ts := setupSuggestion(t)

		require.NoError(t, ts.movies.UpdateSeenMovie(ts.seenID, "1", suggestionDate, nil, nil, ""))

		assert.Empty(t, ts.suggestions(t, "2"))
	})

	t.Run("deleting the Watch takes the suggestion back", func(t *testing.T) {
		ts := setupSuggestion(t)

		tx, err := ts.movies.Begin()
		require.NoError(t, err)
		require.NoError(t, ts.movies.DeleteSeenMovie(tx, ts.seenID, "1"))
		require.NoError(t, tx.Commit())

		assert.Empty(t, ts.suggestions(t, "2"))
	})

	t.Run("unlinking hides the suggestion", func(t *testing.T) {
		ts := setupSuggestion(t)

		require.NoError(t, ts.friends.Unlink(ts.robin, "1"))

		assert.Empty(t, ts.suggestions(t, "2"))
	})
}

func TestWatchSuggestionsAlreadyLogged(t *testing.T) {
	for _, tc := range []struct {
		name   string
		offset time.Duration
		hidden bool
	}{
		{"hidden by the recipient's Watch just inside 24 hours after", 24*time.Hour - time.Minute, true},
		{"hidden by the recipient's Watch just inside 24 hours before", -24*time.Hour + time.Minute, true},
		{"shown with the recipient's Watch just outside 24 hours after", 24*time.Hour + time.Minute, false},
		{"shown with the recipient's Watch just outside 24 hours before", -24*time.Hour - time.Minute, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ts := setupSuggestion(t)
			loggedAt := suggestionDate.Add(tc.offset)
			ts.logWatch(t, "2", ts.ronin, loggedAt)

			suggestions := ts.suggestions(t, "2")

			if tc.hidden {
				assert.Empty(t, suggestions)
				return
			}

			require.Len(t, suggestions, 1)
			assert.True(t, suggestions[0].LoggedAt.Valid)
			assert.True(t, loggedAt.Equal(suggestions[0].LoggedAt.Time), suggestions[0].LoggedAt.Time)
		})
	}

	t.Run("comes back when the recipient deletes their Watch", func(t *testing.T) {
		ts := setupSuggestion(t)
		mine := ts.logWatch(t, "2", ts.ronin, suggestionDate.Add(time.Hour))
		require.Empty(t, ts.suggestions(t, "2"))

		tx, err := ts.movies.Begin()
		require.NoError(t, err)
		require.NoError(t, ts.movies.DeleteSeenMovie(tx, mine, "2"))
		require.NoError(t, tx.Commit())

		assert.Len(t, ts.suggestions(t, "2"), 1)
	})
}

func TestDismissWatchSuggestion(t *testing.T) {
	t.Run("answers it, so editing the Watch doesn't suggest it again", func(t *testing.T) {
		ts := setupSuggestion(t)
		id := ts.suggestions(t, "2")[0].ID

		require.NoError(t, ts.friends.DismissWatchSuggestion(id, "2"))
		assert.Empty(t, ts.suggestions(t, "2"))

		require.NoError(t, ts.movies.UpdateSeenMovie(ts.seenID, "1", suggestionDate, []string{strconv.Itoa(ts.robin)}, nil, ""))
		assert.Empty(t, ts.suggestions(t, "2"))
	})

	t.Run("doesn't dismiss another user's", func(t *testing.T) {
		ts := setupSuggestion(t)
		id := ts.suggestions(t, "2")[0].ID

		assert.ErrorIs(t, ts.friends.DismissWatchSuggestion(id, "1"), sql.ErrNoRows)
		assert.Len(t, ts.suggestions(t, "2"), 1)
	})
}

func TestGetWatchSuggestion(t *testing.T) {
	t.Run("the user's suggestion, for the Watch form", func(t *testing.T) {
		ts := setupSuggestion(t)
		id := ts.suggestions(t, "2")[0].ID

		s, err := ts.movies.GetWatchSuggestion(id, "2")

		require.NoError(t, err)
		assert.Equal(t, "Ronin", s.Title)
		assert.Equal(t, "user1", s.FriendName)
	})

	t.Run("none for another user", func(t *testing.T) {
		ts := setupSuggestion(t)
		id := ts.suggestions(t, "2")[0].ID

		_, err := ts.movies.GetWatchSuggestion(id, "1")
		assert.ErrorIs(t, err, sql.ErrNoRows)
	})
}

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

type testProfile struct {
	testFriends
	repo *ProfileRepository
}

// setupProfile links user 1's Robin with user 2, who has Watches and
// Ratings of their own. User 1 watched with Robin twice, the last time on
// 2021-01-01.
func setupProfile(t *testing.T) testProfile {
	t.Helper()

	tf := setupFriends(t)
	tf.accept(t)

	return testProfile{tf, NewProfileRepository(tf.db)}
}

func TestGetProfile(t *testing.T) {
	t.Run("a linked Friend's Profile", func(t *testing.T) {
		tp := setupProfile(t)

		// Rewatched, so counting Watches gives 3 movies, not 2. Rerated
		// lower, so the first Rating gives a higher average.
		rewatched := tp.movie(t, "Rewatched")
		tp.watch(t, 2, rewatched, "2020-01-01")
		tp.watch(t, 2, rewatched, "2020-02-01")
		tp.rate(t, 2, rewatched, 10, "2020-01-01")
		tp.rate(t, 2, rewatched, 6, "2020-02-01")

		thisYear := tp.movie(t, "This year")
		tp.exec(t, `INSERT INTO seen (user_id, movie_id, date) VALUES (2, $1, now())`, thisYear)
		tp.rate(t, 2, thisYear, 8, "2020-01-01")

		profile, err := tp.repo.GetProfile(tp.robin, "1")
		require.NoError(t, err)

		assert.Equal(t, tp.robin, profile.FriendID)
		assert.Equal(t, "Robin", profile.Name)
		assert.Equal(t, "user2", profile.Username)
		assert.Equal(t, 2, profile.WatchedTogether)
		assert.Equal(t, "2021-01-01", profile.LastTogether.Time.Format("2006-01-02"))
		assert.Equal(t, 2, profile.Movies)
		assert.Equal(t, 1, profile.MoviesThisYear)
		assert.InDelta(t, 7.0, profile.AverageRating, 0.001)
	})

	t.Run("a Friend never watched with or rated", func(t *testing.T) {
		tp := setupProfile(t)

		back := tp.friendNamed(t, "2", "user1")
		profile, err := tp.repo.GetProfile(back.ID, "2")
		require.NoError(t, err)

		assert.Zero(t, profile.WatchedTogether)
		assert.False(t, profile.LastTogether.Valid)
		assert.Zero(t, profile.AverageRating)
	})

	t.Run("none for another user's Friend", func(t *testing.T) {
		tp := setupProfile(t)

		_, err := tp.repo.GetProfile(tp.robin, "2")
		assert.ErrorIs(t, err, sql.ErrNoRows)
	})

	t.Run("none for a Friend linked on one side only", func(t *testing.T) {
		tf := setupFriends(t)
		tf.exec(t, `UPDATE friend SET link_username = 'user2', linked_user_id = 2 WHERE id = $1`, tf.robin)

		_, err := NewProfileRepository(tf.db).GetProfile(tf.robin, "1")
		assert.ErrorIs(t, err, sql.ErrNoRows)
	})

	t.Run("leaves approximate Watches out of movies this year", func(t *testing.T) {
		tp := setupProfile(t)

		exact := tp.movie(t, "Exact")
		approx := tp.movie(t, "Approximate")
		tp.exec(t, `INSERT INTO seen (user_id, movie_id, date) VALUES (2, $1, now())`, exact)
		tp.exec(t, `INSERT INTO seen (user_id, movie_id, date, approximate_date) VALUES (2, $1, now(), true)`, approx)

		profile, err := tp.repo.GetProfile(tp.robin, "1")
		require.NoError(t, err)

		assert.Equal(t, 2, profile.Movies)
		assert.Equal(t, 1, profile.MoviesThisYear)
	})
}

func TestGetProfileWatches(t *testing.T) {
	t.Run("a linked Friend's last 10 Watches, with their latest Ratings", func(t *testing.T) {
		tp := setupProfile(t)
		start := time.Date(2020, 1, 1, 20, 0, 0, 0, time.UTC)

		for i := range 11 {
			id := tp.movie(t, "Movie "+strconv.Itoa(i))
			tp.watch(t, 2, id, start.AddDate(0, 0, i).Format(time.DateTime))
		}

		latest := tp.movie(t, "Latest")
		tp.watch(t, 2, latest, "2021-01-01")
		tp.rate(t, 2, latest, 9, "2021-01-01")
		tp.rate(t, 2, latest, 4, "2021-01-02")

		watches, err := tp.repo.GetProfileWatches(tp.robin, "1")
		require.NoError(t, err)
		require.Len(t, watches, 10)

		assert.Equal(t, "Latest", watches[0].Title)
		assert.Equal(t, int64(4), watches[0].Rating.Int64)
		assert.Equal(t, "Movie 10", watches[1].Title)
		assert.Equal(t, "Movie 2", watches[9].Title)
	})

	t.Run("none for another user's Friend", func(t *testing.T) {
		tp := setupProfile(t)
		tp.watch(t, 2, tp.movie(t, "Theirs"), "2020-01-01")

		watches, err := tp.repo.GetProfileWatches(tp.robin, "2")
		require.NoError(t, err)
		assert.Empty(t, watches)
	})
}

func TestGetProfileGenres(t *testing.T) {
	tp := setupProfile(t)
	tp.exec(t, `TRUNCATE genre RESTART IDENTITY CASCADE`)
	tp.exec(t, `INSERT INTO genre (id, name) VALUES (1, 'Drama'), (2, 'Comedy'), (3, 'Action'), (4, 'Horror')`)

	// Comedy is watched most, but in one movie, so counting Watches puts it
	// first
	both := tp.movie(t, "Both")
	drama := tp.movie(t, "Drama")
	comedy := tp.movie(t, "Comedy")
	tp.exec(t, `INSERT INTO movie_genre (movie_id, genre_id) VALUES ($1, 1), ($1, 3), ($2, 1), ($3, 2)`, both, drama, comedy)
	tp.watch(t, 2, both, "2020-01-01")
	tp.watch(t, 2, drama, "2020-01-01")

	for _, date := range []string{"2020-01-01", "2020-02-01", "2020-03-01"} {
		tp.watch(t, 2, comedy, date)
	}

	// User 1's Watches don't count
	horror := tp.movie(t, "Horror")
	tp.exec(t, `INSERT INTO movie_genre (movie_id, genre_id) VALUES ($1, 4)`, horror)
	tp.watch(t, 1, horror, "2020-01-01")

	genres, err := tp.repo.GetProfileGenres(tp.robin, "1")
	require.NoError(t, err)

	assert.Equal(t, []types.ListItem{
		{Name: "Drama", ID: "1", Count: 2},
		{Name: "Action", ID: "3", Count: 1},
		{Name: "Comedy", ID: "2", Count: 1},
	}, genres)
}

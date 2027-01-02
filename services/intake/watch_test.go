package intake

import (
	"believer/movies/services/tmdb"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func seedUsers(t *testing.T, db *sqlx.DB) {
	t.Helper()

	_, err := db.Exec(`
INSERT INTO "user" (id, username, password_hash, name)
    VALUES (1, 'me', '', 'Me'), (2, 'other', '', 'Other');
INSERT INTO friend (id, user_id, name)
    VALUES (1, 1, 'Mine'), (2, 2, 'Theirs');
SELECT setval(pg_get_serial_sequence('friend', 'id'), 2)`)
	require.NoError(t, err)
}

func TestLogWatch(t *testing.T) {
	watchedAt := time.Date(2026, 10, 20, 19, 45, 0, 0, time.UTC)

	t.Run("adds the movie and records the watch", func(t *testing.T) {
		in, _, db := setup(t)
		seedUsers(t, db)

		id, err := in.LogWatch("1", ByExternalID("tt1375666"), MovieOptions{}, Watch{
			WatchedAt: watchedAt,
			Friends:   []string{"1"},
			Rating:    9,
			Review:    &Review{Content: "Dreams within dreams", Private: true},
		})
		require.NoError(t, err)

		var date time.Time
		require.NoError(t, db.Get(&date, `SELECT date FROM seen WHERE movie_id = $1 AND user_id = 1`, id))
		assert.True(t, watchedAt.Equal(date), "watched at %s, stored %s", watchedAt, date)

		assert.Equal(t, 1, count(t, db, `SELECT count(*) FROM seen_with sw INNER JOIN seen s ON s.id = sw.seen_id WHERE s.movie_id = $1 AND sw.friend_id = 1`, id))
		assert.Equal(t, 9, count(t, db, `SELECT rating FROM rating WHERE movie_id = $1 AND user_id = 1`, id))
		assert.Equal(t, 1, count(t, db, `SELECT count(*) FROM review WHERE movie_id = $1 AND user_id = 1 AND private`, id))
	})

	// seen.date holds UTC, and Postgres drops the offset of a time it casts
	// to a timestamp without time zone
	t.Run("stores a time in another time zone as UTC", func(t *testing.T) {
		in, _, db := setup(t)
		seedUsers(t, db)

		stockholm, err := time.LoadLocation("Europe/Stockholm")
		require.NoError(t, err)

		id, err := in.LogWatch("1", ByExternalID("tt1375666"), MovieOptions{}, Watch{WatchedAt: watchedAt.In(stockholm)})
		require.NoError(t, err)

		var date string
		require.NoError(t, db.Get(&date, `SELECT to_char(date, 'YYYY-MM-DD HH24:MI') FROM seen WHERE movie_id = $1 AND user_id = 1`, id))
		assert.Equal(t, "2026-10-20 19:45", date)
	})

	t.Run("logs an imported watch without refreshing an existing movie", func(t *testing.T) {
		in, fake, db := setup(t)
		seedUsers(t, db)

		var movieID int
		require.NoError(t, db.Get(&movieID, `INSERT INTO movie (title, imdb_id) VALUES ('Inception', 'tt1375666') RETURNING id`))

		id, err := in.LogImportedWatch("1", ByExternalID("tt1375666"), MovieOptions{}, Watch{WatchedAt: watchedAt, Rating: 8})
		require.NoError(t, err)
		assert.Equal(t, movieID, id)
		assert.Empty(t, fake.Calls())
		assert.Equal(t, 1, count(t, db, `SELECT count(*) FROM seen WHERE movie_id = $1 AND user_id = 1`, id))
		assert.Equal(t, 8, count(t, db, `SELECT rating FROM rating WHERE movie_id = $1 AND user_id = 1`, id))
	})

	t.Run("removes the movie from watchlist and now playing", func(t *testing.T) {
		in, _, db := setup(t)
		seedUsers(t, db)

		id, err := in.AddToWatchlist("1", ByExternalID("tt1375666"), MovieOptions{})
		require.NoError(t, err)

		_, err = db.Exec(`INSERT INTO now_playing (movie_id, position, user_id) VALUES ($1, 42, 1)`, id)
		require.NoError(t, err)

		_, err = in.LogWatch("1", ByID(id), MovieOptions{}, Watch{WatchedAt: watchedAt})
		require.NoError(t, err)

		assert.Equal(t, 0, count(t, db, `SELECT count(*) FROM watchlist WHERE movie_id = $1`, id))
		assert.Equal(t, 0, count(t, db, `SELECT count(*) FROM now_playing WHERE movie_id = $1`, id))
	})

	t.Run("rolls back the new movie when the watch fails", func(t *testing.T) {
		in, _, db := setup(t)
		seedUsers(t, db)

		// A Friend ID that isn't a number fails the insert
		_, err := in.LogWatch("1", ByExternalID("tt1375666"), MovieOptions{}, Watch{
			WatchedAt: watchedAt,
			Friends:   []string{"mine"},
		})
		assert.Error(t, err)

		assert.Equal(t, 0, count(t, db, `SELECT count(*) FROM movie`))
		assert.Equal(t, 0, count(t, db, `SELECT count(*) FROM seen`))
	})

	t.Run("adds Friends by name", func(t *testing.T) {
		in, _, db := setup(t)
		seedUsers(t, db)

		// Theirs is user 2's Friend, so user 1 gets their own
		id, err := in.LogWatch("1", ByExternalID("tt1375666"), MovieOptions{}, Watch{
			WatchedAt:  watchedAt,
			Friends:    []string{"1"},
			NewFriends: []string{"Alex", "Theirs"},
		})
		require.NoError(t, err)

		var friends []string
		require.NoError(t, db.Select(&friends, `SELECT f.name FROM seen_with sw INNER JOIN seen s ON s.id = sw.seen_id INNER JOIN friend f ON f.id = sw.friend_id AND f.user_id = 1 WHERE s.movie_id = $1 ORDER BY f.name`, id))
		assert.Equal(t, []string{"Alex", "Mine", "Theirs"}, friends)
	})

	t.Run("records a Location and reuses it case-insensitively", func(t *testing.T) {
		in, _, db := setup(t)
		seedUsers(t, db)

		id, err := in.LogWatch("1", ByExternalID("tt1375666"), MovieOptions{}, Watch{
			WatchedAt: watchedAt,
			Location:  "Filmstaden",
		})
		require.NoError(t, err)

		_, err = in.LogWatch("1", ByID(id), MovieOptions{}, Watch{
			WatchedAt: watchedAt.AddDate(1, 0, 0),
			Location:  " filmstaden ",
		})
		require.NoError(t, err)

		assert.Equal(t, 1, count(t, db, `SELECT count(*) FROM location WHERE user_id = 1`))
		assert.Equal(t, 2, count(t, db, `SELECT count(*) FROM seen s INNER JOIN location l ON l.id = s.location_id WHERE s.user_id = 1 AND l.name = 'Filmstaden'`))
	})

	t.Run("answers the suggestion it was logged from, if it's the user's", func(t *testing.T) {
		in, _, db := setup(t)
		seedUsers(t, db)

		// User 2's Watches of a movie, suggested to user 1 and to user 2
		var movieID, seenID, mine, theirs int
		require.NoError(t, db.Get(&movieID, `INSERT INTO movie (title, imdb_id) VALUES ('Heat', 'tt0113277') RETURNING id`))
		require.NoError(t, db.Get(&seenID, `INSERT INTO seen (user_id, movie_id, date) VALUES (2, $1, '2020-01-01') RETURNING id`, movieID))
		require.NoError(t, db.Get(&mine, `INSERT INTO watch_suggestion (seen_id, user_id) VALUES ($1, 1) RETURNING id`, seenID))
		require.NoError(t, db.Get(&theirs, `INSERT INTO watch_suggestion (seen_id, user_id) VALUES ($1, 2) RETURNING id`, seenID))

		for _, id := range []int{mine, theirs} {
			_, err := in.LogWatch("1", ByID(movieID), MovieOptions{}, Watch{WatchedAt: watchedAt, SuggestionID: id})
			require.NoError(t, err)
		}

		assert.Equal(t, 1, count(t, db, `SELECT count(*) FROM watch_suggestion WHERE id = $1 AND answered_at IS NOT NULL`, mine))
		assert.Equal(t, 1, count(t, db, `SELECT count(*) FROM watch_suggestion WHERE id = $1 AND answered_at IS NULL`, theirs))
	})

	t.Run("records only the user's own Friends", func(t *testing.T) {
		in, _, db := setup(t)
		seedUsers(t, db)

		// Friend 2 is user 2's
		id, err := in.LogWatch("1", ByExternalID("tt1375666"), MovieOptions{}, Watch{
			WatchedAt: watchedAt,
			Friends:   []string{"1", "2"},
		})
		require.NoError(t, err)

		var friends []int
		require.NoError(t, db.Select(&friends, `SELECT sw.friend_id FROM seen_with sw INNER JOIN seen s ON s.id = sw.seen_id WHERE s.movie_id = $1`, id))
		assert.Equal(t, []int{1}, friends)
	})

	t.Run("records each watch of the same movie", func(t *testing.T) {
		in, _, db := setup(t)
		seedUsers(t, db)

		id, err := in.LogWatch("1", ByExternalID("tt1375666"), MovieOptions{}, Watch{WatchedAt: watchedAt})
		require.NoError(t, err)

		_, err = in.LogWatch("1", ByID(id), MovieOptions{}, Watch{WatchedAt: watchedAt.AddDate(1, 0, 0)})
		require.NoError(t, err)

		assert.Equal(t, 2, count(t, db, `SELECT count(*) FROM seen WHERE movie_id = $1`, id))
	})

	// A Review is one per user and movie, and the Watch's is the newer
	// opinion
	t.Run("replaces the user's Review of the movie", func(t *testing.T) {
		in, _, db := setup(t)
		seedUsers(t, db)

		id, err := in.LogWatch("1", ByExternalID("tt1375666"), MovieOptions{}, Watch{
			WatchedAt: watchedAt,
			Review:    &Review{Content: "Confusing", Private: true},
		})
		require.NoError(t, err)

		_, err = db.Exec(`INSERT INTO review (content, private, user_id, movie_id) VALUES ('Theirs', true, 2, $1)`, id)
		require.NoError(t, err)

		_, err = in.LogWatch("1", ByID(id), MovieOptions{}, Watch{
			WatchedAt: watchedAt.AddDate(1, 0, 0),
			Review:    &Review{Content: "Dreams within dreams"},
		})
		require.NoError(t, err)

		var content []string
		require.NoError(t, db.Select(&content, `SELECT content FROM review WHERE movie_id = $1 AND user_id = 1 AND NOT private`, id))
		assert.Equal(t, []string{"Dreams within dreams"}, content)
		assert.Equal(t, 1, count(t, db, `SELECT count(*) FROM review WHERE movie_id = $1 AND user_id = 2 AND content = 'Theirs'`, id))
	})

	t.Run("refreshes a movie that's already in the database", func(t *testing.T) {
		in, fake, db := setup(t)
		seedUsers(t, db)

		id, err := in.AddToWatchlist("1", ByExternalID("tt1375666"), MovieOptions{})
		require.NoError(t, err)

		updated := inception
		updated.Title = "Inception (2010)"
		updated.Genres = append(updated.Genres, tmdb.Genre{Name: "Thriller"})
		fake.Add(updated, inceptionCredits, "tt1375666")

		_, err = in.LogWatch("1", ByExternalID("tt1375666"), MovieOptions{}, Watch{WatchedAt: watchedAt})
		require.NoError(t, err)

		var title string
		require.NoError(t, db.Get(&title, `SELECT title FROM movie WHERE id = $1`, id))
		assert.Equal(t, "Inception (2010)", title)
		assert.Equal(t, 3, count(t, db, `SELECT count(*) FROM movie_genre WHERE movie_id = $1`, id))
	})

	t.Run("records the watch when the refresh fails", func(t *testing.T) {
		in, _, db := setup(t)
		seedUsers(t, db)

		// TMDB doesn't know this IMDb ID, so the refresh fails
		var id int
		require.NoError(t, db.Get(&id, `INSERT INTO movie (title, imdb_id) VALUES ('Gone from TMDB', 'tt0000001') RETURNING id`))

		_, err := in.LogWatch("1", ByID(id), MovieOptions{}, Watch{WatchedAt: watchedAt})
		require.NoError(t, err)

		assert.Equal(t, 1, count(t, db, `SELECT count(*) FROM seen WHERE movie_id = $1 AND user_id = 1`, id))

		var title string
		require.NoError(t, db.Get(&title, `SELECT title FROM movie WHERE id = $1`, id))
		assert.Equal(t, "Gone from TMDB", title)
	})
}

func TestAddToWatchlist(t *testing.T) {
	t.Run("adds the movie without a watch", func(t *testing.T) {
		in, _, db := setup(t)
		seedUsers(t, db)

		id, err := in.AddToWatchlist("1", ByExternalID("tt1375666"), MovieOptions{})
		require.NoError(t, err)

		assert.Equal(t, 1, count(t, db, `SELECT count(*) FROM watchlist WHERE movie_id = $1 AND user_id = 1`, id))
		assert.Equal(t, 0, count(t, db, `SELECT count(*) FROM seen`))
	})

	t.Run("returns ErrAlreadyWatchlisted", func(t *testing.T) {
		in, _, db := setup(t)
		seedUsers(t, db)

		_, err := in.AddToWatchlist("1", ByExternalID("tt1375666"), MovieOptions{})
		require.NoError(t, err)

		_, err = in.AddToWatchlist("1", ByExternalID("tt1375666"), MovieOptions{})
		assert.ErrorIs(t, err, ErrAlreadyWatchlisted)
	})

	t.Run("rolls back the series when the movie is already on the watchlist", func(t *testing.T) {
		in, _, db := setup(t)
		seedUsers(t, db)

		_, err := in.AddToWatchlist("1", ByExternalID("tt1375666"), MovieOptions{})
		require.NoError(t, err)

		_, err = in.AddToWatchlist("1", ByExternalID("tt1375666"), MovieOptions{
			Series: &SeriesEntry{Name: "Dreams", Number: 1},
		})
		assert.ErrorIs(t, err, ErrAlreadyWatchlisted)

		assert.Equal(t, 0, count(t, db, `SELECT count(*) FROM series`))
		assert.Equal(t, 0, count(t, db, `SELECT count(*) FROM movie_series`))
	})
}

package db

import (
	"believer/movies/components/list"
	"believer/movies/types"
	"database/sql"
	"strconv"
	"testing"
	"time"

	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testWatch struct {
	testStats
	repo    *MovieRepository
	movieID string
	// user2Watch is user 2's Watch, seen with their Friend Alex
	user2Watch string
	// alex and sam are user 2's Friends, mine is user 1's
	alex, sam, mine string
}

// setupWatch gives user 2 a Watch of a movie, seen with their Friend Alex,
// for tests that act on it as user 1. User 1 has a Watch of the movie too,
// so a rule like "any Watch the user has" doesn't pass.
func setupWatch(t *testing.T) testWatch {
	t.Helper()

	ts := setupStats(t)
	movieID := ts.movie(t, "Heat")
	alex := ts.friend(t, 2, "Alex")
	sam := ts.friend(t, 2, "Sam")
	mine := ts.friend(t, 1, "Mine")

	var seenID int

	if err := ts.db.Get(&seenID, `INSERT INTO seen (user_id, movie_id, date) VALUES (2, $1, '2026-01-02 20:00') RETURNING id`, movieID); err != nil {
		t.Fatal(err)
	}

	ts.exec(t, `INSERT INTO seen_with (seen_id, friend_id) VALUES ($1, $2)`, seenID, alex)
	ts.watch(t, 1, movieID, "2026-01-03 20:00")

	return testWatch{
		testStats:  ts,
		repo:       NewMovieRepository(ts.db),
		movieID:    strconv.Itoa(movieID),
		user2Watch: strconv.Itoa(seenID),
		alex:       strconv.Itoa(alex),
		sam:        strconv.Itoa(sam),
		mine:       strconv.Itoa(mine),
	}
}

// assertUntouched checks that user 2's Watch keeps its date and seen-with.
func (tw testWatch) assertUntouched(t *testing.T) {
	t.Helper()

	watch, err := tw.repo.GetSeenMovie(tw.user2Watch, "2")
	require.NoError(t, err)
	assertUTC(t, "2026-01-02 20:00", watch.Date)
	assert.Equal(t, []string{tw.alex}, []string(watch.FriendIDs))
}

// assertUTC checks that got is the time want, in UTC. Pages show it in the
// viewer's time zone.
func assertUTC(t *testing.T, want string, got time.Time) {
	t.Helper()

	assert.Equal(t, want, got.UTC().Format("2006-01-02 15:04"))
}

func TestGetFriends(t *testing.T) {
	tw := setupWatch(t)
	tw.seedUser(t, 3)
	// Added last, so ordering by ID puts Ada last
	ada := strconv.Itoa(tw.friend(t, 2, "ada"))

	friends, err := tw.repo.GetFriends("2")

	require.NoError(t, err)
	assert.Equal(t, []list.DataListItem{
		{Label: "ada", Value: ada},
		{Label: "Alex", Value: tw.alex},
		{Label: "Sam", Value: tw.sam},
	}, friends)
}

func TestSeenByUser(t *testing.T) {
	t.Run("flags an approximate Watch", func(t *testing.T) {
		tw := setupWatch(t)
		movieID, err := strconv.Atoi(tw.movieID)
		require.NoError(t, err)
		tw.approximateWatch(t, 2, movieID, "2011-08-10 12:00")

		watches, err := tw.repo.SeenByUser(tw.movieID, "2")

		require.NoError(t, err)
		require.Len(t, watches, 2)
		assert.False(t, watches[0].ApproximateDate)
		assert.True(t, watches[1].ApproximateDate)
	})

	t.Run("lists the Watch's Friends", func(t *testing.T) {
		tw := setupWatch(t)

		watches, err := tw.repo.SeenByUser(tw.movieID, "2")

		require.NoError(t, err)
		require.Len(t, watches, 1)
		assert.Equal(t, types.WatchFriends{{Name: "Alex"}}, watches[0].Friends)
	})

	t.Run("returns the Watch's time in UTC", func(t *testing.T) {
		tw := setupWatch(t)

		watches, err := tw.repo.SeenByUser(tw.movieID, "2")

		require.NoError(t, err)
		require.Len(t, watches, 1)
		assertUTC(t, "2026-01-02 20:00", watches[0].Date)
	})

	t.Run("gives a Friend linked both ways their ID, for their Profile", func(t *testing.T) {
		tw := setupWatch(t)
		alex, _ := strconv.Atoi(tw.alex)
		tw.exec(t, `UPDATE friend SET link_username = 'user1', linked_user_id = 1 WHERE id = $1`, alex)
		tw.exec(t, `UPDATE friend SET link_username = 'user2', linked_user_id = 2 WHERE name = 'Mine'`)

		watches, err := tw.repo.SeenByUser(tw.movieID, "2")

		require.NoError(t, err)
		require.Len(t, watches, 1)
		assert.Equal(t, types.WatchFriends{{ID: alex, Name: "Alex"}}, watches[0].Friends)
	})

	t.Run("lists Watches on the same day latest logged first", func(t *testing.T) {
		tw := setupWatch(t)
		movieID, _ := strconv.Atoi(tw.movieID)

		// Logged in ID order, so the order of the rows doesn't pass for the
		// tiebreak
		watches := make([]int, 3)

		for i := range watches {
			require.NoError(t, tw.db.Get(&watches[i], `INSERT INTO seen (user_id, movie_id, date) VALUES (2, $1, '2026-02-01') RETURNING id`, movieID))
		}

		got, err := tw.repo.SeenByUser(tw.movieID, "2")

		require.NoError(t, err)

		ids := []int{}

		for _, w := range got {
			ids = append(ids, w.ID)
		}

		user2Watch, _ := strconv.Atoi(tw.user2Watch)
		assert.Equal(t, []int{watches[2], watches[1], watches[0], user2Watch}, ids)
	})
}

func TestGetByIDRatedAt(t *testing.T) {
	ts := setupStats(t)
	movieID := ts.movie(t, "Heat")
	ts.rate(t, 1, movieID, 8, "2026-01-02 23:30")

	movie, err := NewMovieRepository(ts.db).GetByID(strconv.Itoa(movieID), "1")

	require.NoError(t, err)
	assert.True(t, movie.RatedAt.Valid)
	assertUTC(t, "2026-01-02 23:30", movie.RatedAt.Time)
}

func TestGetMovieByImdbID(t *testing.T) {
	ts := setupStats(t)

	var id int
	require.NoError(t, ts.db.Get(&id, `INSERT INTO movie (title, imdb_id, tmdb_id) VALUES ('Heat', 'tt0113277', 949) RETURNING id`))
	repo := NewMovieRepository(ts.db)

	for _, externalID := range []string{"tt0113277", "949"} {
		t.Run("returns the movie by "+externalID, func(t *testing.T) {
			movie, err := repo.GetMovieByImdbID(externalID)

			require.NoError(t, err)
			assert.Equal(t, id, movie.ID)
			assert.Equal(t, "Heat", movie.Title)
		})
	}

	t.Run("does not match an empty IMDb ID", func(t *testing.T) {
		_, err := ts.db.Exec(`INSERT INTO movie (title, imdb_id) VALUES ('No IMDb', '')`)
		require.NoError(t, err)

		_, err = repo.GetMovieByImdbID("")
		assert.ErrorIs(t, err, sql.ErrNoRows)
	})
}

func TestGetMovieByIDSimple(t *testing.T) {
	ts := setupStats(t)
	repo := NewMovieRepository(ts.db)

	t.Run("returns IMDb ID and TMDB ID", func(t *testing.T) {
		var id int
		require.NoError(t, ts.db.Get(&id, `INSERT INTO movie (title, runtime, imdb_id, tmdb_id) VALUES ('Heat', 170, 'tt0113277', 949) RETURNING id`))

		movie, err := repo.GetMovieByIDSimple(id)

		require.NoError(t, err)
		assert.Equal(t, id, movie.ID)
		assert.Equal(t, "Heat", movie.Title)
		assert.Equal(t, 170, movie.Runtime)
		assert.Equal(t, "tt0113277", movie.ImdbID)
		assert.Equal(t, sql.NullInt64{Int64: 949, Valid: true}, movie.TmdbID)
	})

	t.Run("handles NULL TMDB ID", func(t *testing.T) {
		var id int
		require.NoError(t, ts.db.Get(&id, `INSERT INTO movie (title, runtime, imdb_id) VALUES ('Collateral', 120, 'tt0369339') RETURNING id`))

		movie, err := repo.GetMovieByIDSimple(id)

		require.NoError(t, err)
		assert.Equal(t, "tt0369339", movie.ImdbID)
		assert.False(t, movie.TmdbID.Valid)
	})
}

func TestGetSeenMovie(t *testing.T) {
	tw := setupWatch(t)

	t.Run("returns the user's Watch", func(t *testing.T) {
		watch, err := tw.repo.GetSeenMovie(tw.user2Watch, "2")

		require.NoError(t, err)
		assertUTC(t, "2026-01-02 20:00", watch.Date)
	})

	t.Run("doesn't return another user's Watch", func(t *testing.T) {
		_, err := tw.repo.GetSeenMovie(tw.user2Watch, "1")

		assert.ErrorIs(t, err, sql.ErrNoRows)
	})

	t.Run("flags an approximate Watch", func(t *testing.T) {
		watch, err := tw.repo.GetSeenMovie(tw.user2Watch, "2")
		require.NoError(t, err)
		assert.False(t, watch.ApproximateDate)

		tw.exec(t, `UPDATE seen SET approximate_date = true WHERE id = $1`, tw.user2Watch)

		watch, err = tw.repo.GetSeenMovie(tw.user2Watch, "2")
		require.NoError(t, err)
		assert.True(t, watch.ApproximateDate)
	})
}

func TestUpdateSeenMovie(t *testing.T) {
	// The Watch at 2026-01-02 20:00 UTC, flagged approximate
	approximate := func(t *testing.T) testWatch {
		tw := setupWatch(t)
		tw.exec(t, `UPDATE seen SET approximate_date = true WHERE id = $1`, tw.user2Watch)

		return tw
	}

	isApproximate := func(t *testing.T, tw testWatch) bool {
		watch, err := tw.repo.GetSeenMovie(tw.user2Watch, "2")
		require.NoError(t, err)

		return watch.ApproximateDate
	}

	t.Run("a new date makes an approximate Watch exact", func(t *testing.T) {
		tw := approximate(t)

		err := tw.repo.UpdateSeenMovie(tw.user2Watch, "2", time.Date(2009, 5, 6, 20, 0, 0, 0, time.UTC), []string{tw.alex}, nil, "")
		require.NoError(t, err)

		assert.False(t, isApproximate(t, tw))
	})

	t.Run("the same date keeps an approximate Watch approximate", func(t *testing.T) {
		tw := approximate(t)
		stockholm, err := time.LoadLocation("Europe/Stockholm")
		require.NoError(t, err)

		// Only the Friends change, with the date read back in another zone
		err = tw.repo.UpdateSeenMovie(tw.user2Watch, "2", time.Date(2026, 1, 2, 21, 0, 0, 0, stockholm), []string{tw.sam}, nil, "")
		require.NoError(t, err)

		assert.True(t, isApproximate(t, tw))
	})

	t.Run("doesn't update another user's Watch", func(t *testing.T) {
		tw := setupWatch(t)

		err := tw.repo.UpdateSeenMovie(tw.user2Watch, "1", time.Date(2026, 5, 6, 0, 0, 0, 0, time.UTC), []string{tw.mine}, []string{"Kim"}, "Cinema")

		assert.ErrorIs(t, err, sql.ErrNoRows)
		tw.assertUntouched(t)

		// Nor does it add the new Friend or Location
		var kims int
		require.NoError(t, tw.db.Get(&kims, `SELECT count(*) FROM friend WHERE name = 'Kim'`))
		assert.Zero(t, kims)

		var cinemas int
		require.NoError(t, tw.db.Get(&cinemas, `SELECT count(*) FROM location WHERE name = 'Cinema'`))
		assert.Zero(t, cinemas)
	})

	t.Run("updates the user's Watch", func(t *testing.T) {
		tw := setupWatch(t)

		err := tw.repo.UpdateSeenMovie(tw.user2Watch, "2", time.Date(2026, 5, 6, 18, 0, 0, 0, time.UTC), []string{tw.sam}, nil, "")
		require.NoError(t, err)

		watch, err := tw.repo.GetSeenMovie(tw.user2Watch, "2")
		require.NoError(t, err)
		assertUTC(t, "2026-05-06 18:00", watch.Date)
		assert.Equal(t, []string{tw.sam}, []string(watch.FriendIDs))
	})

	// Postgres drops the offset of a time it casts to a timestamp without
	// time zone
	t.Run("stores a time in another time zone as UTC", func(t *testing.T) {
		tw := setupWatch(t)
		stockholm, err := time.LoadLocation("Europe/Stockholm")
		require.NoError(t, err)

		err = tw.repo.UpdateSeenMovie(tw.user2Watch, "2", time.Date(2026, 5, 6, 20, 0, 0, 0, stockholm), []string{tw.alex}, nil, "")
		require.NoError(t, err)

		watch, err := tw.repo.GetSeenMovie(tw.user2Watch, "2")
		require.NoError(t, err)
		assertUTC(t, "2026-05-06 18:00", watch.Date)
	})

	t.Run("keeps only the user's own Friends", func(t *testing.T) {
		tw := setupWatch(t)

		err := tw.repo.UpdateSeenMovie(tw.user2Watch, "2", time.Date(2026, 5, 6, 18, 0, 0, 0, time.UTC), []string{tw.sam, tw.mine}, nil, "")
		require.NoError(t, err)

		watch, err := tw.repo.GetSeenMovie(tw.user2Watch, "2")
		require.NoError(t, err)
		assert.Equal(t, []string{tw.sam}, []string(watch.FriendIDs))
	})

	t.Run("adds new Friends by name", func(t *testing.T) {
		tw := setupWatch(t)

		err := tw.repo.UpdateSeenMovie(tw.user2Watch, "2", time.Date(2026, 5, 6, 18, 0, 0, 0, time.UTC), []string{tw.sam}, []string{"Kim"}, "")
		require.NoError(t, err)

		watches, err := tw.repo.SeenByUser(tw.movieID, "2")
		require.NoError(t, err)
		require.Len(t, watches, 1)
		assert.Equal(t, types.WatchFriends{{Name: "Kim"}, {Name: "Sam"}}, watches[0].Friends)
	})

	t.Run("sets, reuses case-insensitively, and clears Location", func(t *testing.T) {
		tw := setupWatch(t)

		err := tw.repo.UpdateSeenMovie(tw.user2Watch, "2", time.Date(2026, 5, 6, 18, 0, 0, 0, time.UTC), nil, nil, "Filmstaden")
		require.NoError(t, err)

		watch, err := tw.repo.GetSeenMovie(tw.user2Watch, "2")
		require.NoError(t, err)
		assert.Equal(t, "Filmstaden", watch.Location)

		watches, err := tw.repo.SeenByUser(tw.movieID, "2")
		require.NoError(t, err)
		require.Len(t, watches, 1)
		assert.Equal(t, "Filmstaden", watches[0].Location)
		assert.NotZero(t, watches[0].LocationID)
		firstID := watches[0].LocationID

		// Reusing in another case keeps the existing Location
		err = tw.repo.UpdateSeenMovie(tw.user2Watch, "2", time.Date(2026, 5, 6, 18, 0, 0, 0, time.UTC), nil, nil, " filmstaden ")
		require.NoError(t, err)

		watches, err = tw.repo.SeenByUser(tw.movieID, "2")
		require.NoError(t, err)
		assert.Equal(t, firstID, watches[0].LocationID)
		assert.Equal(t, "Filmstaden", watches[0].Location)

		// Clearing with an empty string unsets the Location
		err = tw.repo.UpdateSeenMovie(tw.user2Watch, "2", time.Date(2026, 5, 6, 18, 0, 0, 0, time.UTC), nil, nil, "")
		require.NoError(t, err)

		watch, err = tw.repo.GetSeenMovie(tw.user2Watch, "2")
		require.NoError(t, err)
		assert.Empty(t, watch.Location)
	})
}

func castNames(people []types.Credit) []string {
	names := make([]string, len(people))

	for i, p := range people {
		names[i] = p.Name
	}

	return names
}

func TestCast(t *testing.T) {
	t.Run("orders people by their movies in any job, then popularity", func(t *testing.T) {
		ts := setupStats(t)
		heat := ts.movie(t, "Heat")
		other := ts.movie(t, "Other")
		another := ts.movie(t, "Another")

		// Director credits count, so counting only cast credits would put
		// Cast twice first
		director := ts.person(t, "Directs too", 1)
		ts.credit(t, heat, director, "cast")
		ts.credit(t, other, director, "director")
		ts.credit(t, another, director, "director")

		twice := ts.person(t, "Cast twice", 5)
		ts.credit(t, heat, twice, "cast")
		ts.credit(t, other, twice, "cast")

		popular := ts.person(t, "Popular", 9)
		ts.credit(t, heat, popular, "cast")

		cast, _, err := NewMovieRepository(ts.db).Cast(strconv.Itoa(heat))

		require.NoError(t, err)
		require.Len(t, cast, 1)
		assert.Equal(t, "Cast", cast[0].Job)
		assert.Equal(t, []string{"Directs too", "Cast twice", "Popular"}, castNames(cast[0].People))
	})

	t.Run("breaks ties on movies, popularity and name by ID", func(t *testing.T) {
		ts := setupStats(t)
		heat := ts.movie(t, "Heat")
		first := ts.person(t, "Namesake", 1)
		second := ts.person(t, "Namesake", 1)

		// Credited in reverse ID order, so the order of the rows doesn't
		// pass for the tiebreak
		ts.credit(t, heat, second, "cast")
		ts.credit(t, heat, first, "cast")

		cast, _, err := NewMovieRepository(ts.db).Cast(strconv.Itoa(heat))

		require.NoError(t, err)
		require.Len(t, cast, 1)
		assert.Equal(t, []int{first, second}, []int{cast[0].People[0].ID, cast[0].People[1].ID})
	})
}

func TestDeleteSeenMovie(t *testing.T) {
	deleteAs := func(t *testing.T, tw testWatch, userID string) error {
		t.Helper()

		tx, err := tw.repo.Begin()
		require.NoError(t, err)
		defer tx.Rollback()

		if err := tw.repo.DeleteSeenMovie(tx, tw.user2Watch, userID); err != nil {
			return err
		}

		return tx.Commit()
	}

	t.Run("doesn't delete another user's Watch", func(t *testing.T) {
		tw := setupWatch(t)

		assert.ErrorIs(t, deleteAs(t, tw, "1"), sql.ErrNoRows)
		tw.assertUntouched(t)
	})

	t.Run("deletes the user's Watch", func(t *testing.T) {
		tw := setupWatch(t)

		require.NoError(t, deleteAs(t, tw, "2"))

		_, err := tw.repo.GetSeenMovie(tw.user2Watch, "2")
		assert.ErrorIs(t, err, sql.ErrNoRows)

		var seenWith int
		require.NoError(t, tw.db.Get(&seenWith, `SELECT COUNT(*) FROM seen_with WHERE seen_id = $1`, tw.user2Watch))
		assert.Zero(t, seenWith)
	})
}

func TestUpdateRating(t *testing.T) {
	ratings := func(t *testing.T, ts testStats, userID int, movieID int) []int {
		t.Helper()

		var rs []int
		require.NoError(t, ts.db.Select(&rs, `SELECT rating FROM rating WHERE user_id = $1 AND movie_id = $2 ORDER BY created_at`, userID, movieID))

		return rs
	}

	t.Run("changes only the latest Rating", func(t *testing.T) {
		ts := setupStats(t)
		movieID := ts.movie(t, "Heat")
		ts.rate(t, 1, movieID, 9, "2024-01-01")
		ts.rate(t, 1, movieID, 6, "2025-01-01")
		ts.rate(t, 2, movieID, 4, "2025-01-01")

		require.NoError(t, NewMovieRepository(ts.db).UpdateRating("1", movieID, 7))

		assert.Equal(t, []int{9, 7}, ratings(t, ts, 1, movieID))
		assert.Equal(t, []int{4}, ratings(t, ts, 2, movieID))
	})

	t.Run("answers no rows when the user hasn't rated the movie", func(t *testing.T) {
		ts := setupStats(t)
		movieID := ts.movie(t, "Heat")
		ts.rate(t, 2, movieID, 4, "2025-01-01")

		err := NewMovieRepository(ts.db).UpdateRating("1", movieID, 7)

		assert.ErrorIs(t, err, sql.ErrNoRows)
		assert.Equal(t, []int{4}, ratings(t, ts, 2, movieID))
	})
}

func TestRatingRange(t *testing.T) {
	ts := setupStats(t)
	movieID := ts.movie(t, "Heat")

	for _, rating := range []int{0, 11} {
		_, err := ts.db.Exec(`INSERT INTO rating (user_id, movie_id, rating) VALUES (1, $1, $2)`, movieID, rating)

		var pqErr *pq.Error
		require.ErrorAs(t, err, &pqErr, "rating %d", rating)
		assert.Equal(t, "rating_range", pqErr.Constraint, "rating %d", rating)
	}

	for _, rating := range []int{1, 10} {
		ts.rate(t, 1, movieID, rating, "2025-01-01")
	}
}

func TestGetMovieAwards(t *testing.T) {
	t.Run("returns the movie's awards of every ceremony, wins first", func(t *testing.T) {
		ts := setupStats(t)
		ts.movie(t, "Dune")
		ts.movie(t, "Heat")
		ts.exec(t, `
INSERT INTO award (imdb_id, name, year, winner, type) VALUES
    ('Dune', 'Best Picture', '2021', FALSE, 'academy-award'),
    ('Dune', 'Original Score', '2022', TRUE, 'bafta'),
    ('Dune', 'Cinematography', '2021', TRUE, 'academy-award'),
    ('Heat', 'Best Picture', '1996', TRUE, 'academy-award')`)

		awards, err := NewMovieRepository(ts.db).GetMovieAwards("Dune")

		require.NoError(t, err)
		require.Len(t, awards, 3)
		assert.Equal(t, []string{"Cinematography", "Original Score", "Best Picture"}, []string{awards[0].Category, awards[1].Category, awards[2].Category})
		assert.Equal(t, []string{"academy-award", "bafta", "academy-award"}, []string{awards[0].Type, awards[1].Type, awards[2].Type})
	})

	t.Run("orders a category's years, and its nominees by name", func(t *testing.T) {
		ts := setupStats(t)
		ts.movie(t, "Limelight")
		// The later year and the nominees in reverse name order first, so
		// the order of the rows doesn't pass for the sort
		ts.exec(t, `
INSERT INTO award (imdb_id, name, year, person, winner, type) VALUES
    ('Limelight', 'Original Score', '1973', 'Larry Russell', TRUE, 'academy-award'),
    ('Limelight', 'Original Score', '1973', 'Charles Chaplin', TRUE, 'academy-award'),
    ('Limelight', 'Original Score', '1973', 'Raymond Rasch', TRUE, 'academy-award'),
    ('Limelight', 'Original Score', '1952', 'Charles Chaplin', TRUE, 'academy-award')`)

		// With statistics the planner reads the rows in the table's order, as
		// its bitmap scan does on production data. Unanalyzed, it scans the
		// unique index, which holds a category's nominees in name order.
		ts.exec(t, `ANALYZE award`)

		awards, err := NewMovieRepository(ts.db).GetMovieAwards("Limelight")

		require.NoError(t, err)
		require.Len(t, awards, 2)
		assert.Equal(t, []string{"1952", "1973"}, []string{awards[0].Year, awards[1].Year})

		names := []string{}

		for _, n := range awards[1].Nominees {
			names = append(names, n.Name)
		}

		assert.Equal(t, []string{"Charles Chaplin", "Larry Russell", "Raymond Rasch"}, names)
	})
}

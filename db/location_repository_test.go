package db

import (
	"believer/movies/db/dbtest"
	"believer/movies/types"
	"database/sql"
	"fmt"
	"strconv"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testLocations struct {
	db   *sqlx.DB
	repo *LocationRepository
}

func setupLocations(t *testing.T) testLocations {
	t.Helper()

	conn := dbtest.Open(t)
	dbtest.Truncate(t, conn, "user", "movie")

	_, err := conn.Exec(`
INSERT INTO "user" (id, username, password_hash, name)
    VALUES (1, 'one', '', 'One'), (2, 'two', '', 'Two')`)
	require.NoError(t, err)

	return testLocations{db: conn, repo: NewLocationRepository(conn)}
}

func (tl testLocations) movie(t *testing.T, title, releaseDate string) int {
	t.Helper()

	var id int
	err := tl.db.Get(&id, `INSERT INTO movie (title, release_date, imdb_id) VALUES ($1, $2, '') RETURNING id`, title, releaseDate)
	require.NoError(t, err)

	return id
}

func (tl testLocations) location(t *testing.T, userID int, name string) int {
	t.Helper()

	var id int
	err := tl.db.Get(&id, `INSERT INTO location (user_id, name) VALUES ($1, $2) RETURNING id`, userID, name)
	require.NoError(t, err)

	return id
}

func (tl testLocations) watch(t *testing.T, userID, movieID int, date string, locationID *int, approximate bool) {
	t.Helper()

	_, err := tl.db.Exec(
		`INSERT INTO seen (user_id, movie_id, date, location_id, approximate_date) VALUES ($1, $2, $3, $4, $5)`,
		userID, movieID, date, locationID, approximate,
	)
	require.NoError(t, err)
}

func TestLocationRepositoryCRUD(t *testing.T) {
	t.Run("lists only the user's Locations in case-insensitive name order with Watch counts", func(t *testing.T) {
		tl := setupLocations(t)
		m1 := tl.movie(t, "Heat", "1995-12-15")
		m2 := tl.movie(t, "Alien", "1979-05-25")

		home := tl.location(t, 1, "Home")
		cinema := tl.location(t, 1, "bio Rio")
		flight := tl.location(t, 1, "Flight")
		other := tl.location(t, 2, "User Two Place")

		tl.watch(t, 1, m1, "2024-01-10 20:00", &home, false)
		tl.watch(t, 1, m1, "2024-02-10 20:00", &home, false)
		tl.watch(t, 1, m2, "2024-03-10 20:00", &cinema, false)
		tl.watch(t, 2, m1, "2024-01-10 20:00", &other, false)

		got, err := tl.repo.GetLocations("1")
		require.NoError(t, err)
		assert.Equal(t, []types.Location{
			{ID: cinema, Name: "bio Rio", Watches: 1},
			{ID: flight, Name: "Flight", Watches: 0},
			{ID: home, Name: "Home", Watches: 2},
		}, got)

		listed, err := tl.repo.ListLocations("1")
		require.NoError(t, err)
		assert.Equal(t, []LocationItem{
			{ID: cinema, Name: "bio Rio"},
			{ID: flight, Name: "Flight"},
			{ID: home, Name: "Home"},
		}, listed)
	})

	t.Run("rejects duplicate names per user regardless of case, allows same name for another user", func(t *testing.T) {
		tl := setupLocations(t)

		require.NoError(t, tl.repo.AddLocation("1", "Home"))
		assert.ErrorIs(t, tl.repo.AddLocation("1", "home"), ErrLocationNameTaken)
		require.NoError(t, tl.repo.AddLocation("2", "home"))
	})

	t.Run("renames own Location, rejects taken name, and ignores another user's", func(t *testing.T) {
		tl := setupLocations(t)
		home := tl.location(t, 1, "Home")
		cinema := tl.location(t, 1, "Cinema")
		theirs := tl.location(t, 2, "Theirs")

		require.NoError(t, tl.repo.RenameLocation(home, "1", "Living room"))
		assert.ErrorIs(t, tl.repo.RenameLocation(home, "1", "cinema"), ErrLocationNameTaken)
		assert.ErrorIs(t, tl.repo.RenameLocation(theirs, "1", "Stolen"), sql.ErrNoRows)

		name, err := tl.repo.GetLocationName(strconv.Itoa(home), "1")
		require.NoError(t, err)
		assert.Equal(t, "Living room", name)

		// Another user cannot read this Location's name
		_, err = tl.repo.GetLocationName(strconv.Itoa(cinema), "2")
		assert.ErrorIs(t, err, sql.ErrNoRows)
	})

	t.Run("deleting a Location clears seen.location_id without deleting Watches", func(t *testing.T) {
		tl := setupLocations(t)
		m := tl.movie(t, "Heat", "1995-12-15")
		home := tl.location(t, 1, "Home")
		theirs := tl.location(t, 2, "Theirs")
		tl.watch(t, 1, m, "2024-01-10 20:00", &home, false)

		// Cannot delete another user's Location
		assert.ErrorIs(t, tl.repo.DeleteLocation(theirs, "1"), sql.ErrNoRows)

		require.NoError(t, tl.repo.DeleteLocation(home, "1"))

		var watches int
		var withLoc int
		require.NoError(t, tl.db.Get(&watches, `SELECT count(*) FROM seen WHERE user_id = 1`))
		require.NoError(t, tl.db.Get(&withLoc, `SELECT count(*) FROM seen WHERE user_id = 1 AND location_id IS NOT NULL`))
		assert.Equal(t, 1, watches)
		assert.Equal(t, 0, withLoc)
	})
}

func TestGetLocationStats(t *testing.T) {
	t.Run("counts Watches including rewatches and filters by year excluding approximate Watches", func(t *testing.T) {
		tl := setupLocations(t)
		m1 := tl.movie(t, "Heat", "1995-12-15")
		m2 := tl.movie(t, "Alien", "1979-05-25")

		home := tl.location(t, 1, "Home")
		cinema := tl.location(t, 1, "Cinema")
		theirs := tl.location(t, 2, "Theirs")

		// User 1: 3 watches at Home (2 in 2024 including a rewatch, 1 approximate in 2024)
		tl.watch(t, 1, m1, "2024-01-10 20:00", &home, false)
		tl.watch(t, 1, m1, "2024-05-10 20:00", &home, false)
		tl.watch(t, 1, m2, "2024-06-10 20:00", &home, true)
		// 1 exact watch at Cinema in 2023
		tl.watch(t, 1, m2, "2023-08-10 20:00", &cinema, false)
		// User 2's watches must never leak into user 1's stats
		tl.watch(t, 2, m1, "2024-01-10 20:00", &theirs, false)

		all, err := tl.repo.GetLocationStats("1", "All")
		require.NoError(t, err)
		assert.Equal(t, []types.ListItem{
			{ID: strconv.Itoa(home), Name: "Home", Count: 3},
			{ID: strconv.Itoa(cinema), Name: "Cinema", Count: 1},
		}, all)

		y2024, err := tl.repo.GetLocationStats("1", "2024")
		require.NoError(t, err)
		assert.Equal(t, []types.ListItem{
			{ID: strconv.Itoa(home), Name: "Home", Count: 2},
		}, y2024)

		y2023, err := tl.repo.GetLocationStats("1", "2023")
		require.NoError(t, err)
		assert.Equal(t, []types.ListItem{
			{ID: strconv.Itoa(cinema), Name: "Cinema", Count: 1},
		}, y2023)
	})

	t.Run("breaks ties by location ID ascending across LIMIT 10", func(t *testing.T) {
		tl := setupLocations(t)
		m := tl.movie(t, "Heat", "1995-12-15")

		// Insert >20 tied Locations with explicit IDs in reverse order so
		// Postgres doesn't accidentally keep input order without ORDER BY l.id
		for id := 25; id >= 1; id-- {
			_, err := tl.db.Exec(`INSERT INTO location (id, user_id, name) VALUES ($1, 1, $2)`, id, fmt.Sprintf("Place %02d", id))
			require.NoError(t, err)
			locID := id
			tl.watch(t, 1, m, "2024-01-10 20:00", &locID, false)
		}

		got, err := tl.repo.GetLocationStats("1", "All")
		require.NoError(t, err)
		require.Len(t, got, 10)
		for i, item := range got {
			assert.Equal(t, strconv.Itoa(i+1), item.ID)
		}
	})
}

func TestGetLocationMovies(t *testing.T) {
	t.Run("returns each movie watched at the Location once, newest release first, scoped to user", func(t *testing.T) {
		tl := setupLocations(t)
		older := tl.movie(t, "Alien", "1979-05-25")
		newer := tl.movie(t, "Heat", "1995-12-15")
		otherMovie := tl.movie(t, "Dune", "2021-09-15")

		home := tl.location(t, 1, "Home")
		cinema := tl.location(t, 1, "Cinema")

		// Rewatched newer twice at Home
		tl.watch(t, 1, newer, "2024-01-10 20:00", &home, false)
		tl.watch(t, 1, newer, "2024-06-10 20:00", &home, false)
		tl.watch(t, 1, older, "2024-02-10 20:00", &home, false)
		tl.watch(t, 1, otherMovie, "2024-03-10 20:00", &cinema, false)

		movies, err := tl.repo.GetLocationMovies(strconv.Itoa(home), "1", 0)
		require.NoError(t, err)
		require.Len(t, movies, 2)
		assert.Equal(t, "Heat", movies[0].Title)
		assert.True(t, movies[0].Seen)
		assert.Equal(t, "Alien", movies[1].Title)

		// Another user gets nothing for user 1's Location
		otherUserMovies, err := tl.repo.GetLocationMovies(strconv.Itoa(home), "2", 0)
		require.NoError(t, err)
		assert.Empty(t, otherUserMovies)
	})
}

func TestResolveLocationID(t *testing.T) {
	tl := setupLocations(t)

	tx, err := tl.db.Beginx()
	require.NoError(t, err)
	defer tx.Rollback()

	// Blank returns NULL
	blank, err := ResolveLocationID(tx, "1", "   ")
	require.NoError(t, err)
	assert.False(t, blank.Valid)

	// New name inserts and returns ID
	first, err := ResolveLocationID(tx, "1", "  Filmstaden  ")
	require.NoError(t, err)
	require.True(t, first.Valid)

	// Case-insensitive match reuses existing ID and preserves casing
	again, err := ResolveLocationID(tx, "1", "filmstaden")
	require.NoError(t, err)
	assert.Equal(t, first, again)

	// Another user gets their own Location row
	other, err := ResolveLocationID(tx, "2", "Filmstaden")
	require.NoError(t, err)
	require.True(t, other.Valid)
	assert.NotEqual(t, first.Int64, other.Int64)
}

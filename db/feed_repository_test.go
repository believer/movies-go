package db

import (
	"believer/movies/db/dbtest"
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetFeedMovies(t *testing.T) {
	t.Run("returns the Watch's time in UTC", func(t *testing.T) {
		ts := setupStats(t)
		ts.watch(t, 1, ts.movie(t, "Heat"), "2026-01-02 23:30")

		movies, err := NewFeedRepository(ts.db).GetFeedMovies("1", 0)

		require.NoError(t, err)
		require.Len(t, movies, 1)
		assert.True(t, movies[0].WatchedAt.Valid)
		assertUTC(t, "2026-01-02 23:30", movies[0].WatchedAt.Time)
	})

	t.Run("flags an approximate Watch", func(t *testing.T) {
		ts := setupStats(t)
		ts.approximateWatch(t, 1, ts.movie(t, "Heat"), "2011-08-10 12:00")
		ts.watch(t, 1, ts.movie(t, "Ronin"), "2026-01-02 20:00")

		movies, err := NewFeedRepository(ts.db).GetFeedMovies("1", 0)

		require.NoError(t, err)
		require.Len(t, movies, 2)
		assert.False(t, movies[0].ApproximateDate)
		assert.True(t, movies[1].ApproximateDate)
	})

	t.Run("lists a Watch of a movie in two series once", func(t *testing.T) {
		ts := setupStats(t)
		homecoming := ts.movie(t, "Spider-Man: Homecoming")
		heat := ts.movie(t, "Heat")
		inTwoSeries(t, ts, homecoming)
		ts.watch(t, 1, heat, "2026-01-01 20:00")
		ts.watch(t, 1, homecoming, "2026-01-02 20:00")

		movies, err := NewFeedRepository(ts.db).GetFeedMovies("1", 0)

		require.NoError(t, err)
		assert.Equal(t, []int{homecoming, heat}, movieIDs(movies))
		assert.Len(t, movies[0].AllSeries, 2)
	})

	t.Run("lists Watches at the same time latest logged first", func(t *testing.T) {
		ts := setupStats(t)

		// More ties than twice the page of 20. Log the highest movie IDs
		// first so ordering by movie ID can't stand in for Watch ID.
		movies := ts.tiedMovies(t, "Tied", 41)
		slices.Reverse(movies)

		for _, id := range movies {
			ts.watch(t, 1, id, "2026-01-01")
		}

		ts.exec(t, `ANALYZE movie, seen`)

		page, err := NewFeedRepository(ts.db).GetFeedMovies("1", 0)

		require.NoError(t, err)

		want := []int{}

		for i := len(movies) - 1; i >= len(movies)-20; i-- {
			want = append(want, movies[i])
		}

		assert.Equal(t, want, movieIDs(page))
	})
}

// inTwoSeries puts the movie in two series, as the MCU's Spider-Man movies
// are in their phase and in Spider-Man: MCU Series
func inTwoSeries(t *testing.T, ts testStats, movieID int) {
	t.Helper()

	dbtest.Truncate(t, ts.db, "series")

	for _, name := range []string{"MCU: Phase Three", "Spider-Man: MCU Series"} {
		var id int
		require.NoError(t, ts.db.Get(&id, `INSERT INTO series (name) VALUES ($1) RETURNING id`, name))
		ts.exec(t, `INSERT INTO movie_series (series_id, movie_id, number_in_series) VALUES ($1, $2, 1)`, id, movieID)
	}
}

func TestSearchMovies(t *testing.T) {
	ts := setupStats(t)
	homecoming := ts.movie(t, "Spider-Man: Homecoming")
	ts.movie(t, "Heat")
	inTwoSeries(t, ts, homecoming)

	t.Run("lists a movie in two series once", func(t *testing.T) {
		movies, err := NewFeedRepository(ts.db).SearchMovies("homecoming")

		require.NoError(t, err)
		assert.Equal(t, []int{homecoming}, movieIDs(movies))
	})

	t.Run("finds a movie by its series' name", func(t *testing.T) {
		movies, err := NewFeedRepository(ts.db).SearchMovies("mcu")

		require.NoError(t, err)
		assert.Equal(t, []int{homecoming}, movieIDs(movies))
	})

	t.Run("ranks title matches exact, prefix, substring, then series", func(t *testing.T) {
		ts := setupStats(t)

		// Newer releases first, so release-date order would reverse this
		seriesMatch := ts.movie(t, "Cold")
		var seriesID int
		require.NoError(t, ts.db.Get(&seriesID, `INSERT INTO series (name) VALUES ('Heat') RETURNING id`))
		ts.exec(t, `INSERT INTO movie_series (series_id, movie_id, number_in_series) VALUES ($1, $2, 1)`, seriesID, seriesMatch)
		substring := ts.movie(t, "The Heat Is On")
		prefix := ts.movie(t, "Heatwave")
		exact := ts.movie(t, "Heat")

		// The series match is newest, then the substring, prefix and exact
		for i, id := range []int{exact, prefix, substring, seriesMatch} {
			ts.exec(t, `UPDATE movie SET release_date = $1 WHERE id = $2`, fmt.Sprintf("202%d-01-01", i), id)
		}

		ts.exec(t, `ANALYZE movie`)

		movies, err := NewFeedRepository(ts.db).SearchMovies("heat")

		require.NoError(t, err)
		assert.Equal(t, []int{exact, prefix, substring, seriesMatch}, movieIDs(movies))
	})

	t.Run("ranks an original title prefix above a title substring", func(t *testing.T) {
		ts := setupStats(t)

		substring := ts.movie(t, "The Heat Is On")
		originalPrefix := ts.movie(t, "Some Other Title")
		ts.exec(t, `UPDATE movie SET original_title = 'Heatwave', release_date = '2020-01-01' WHERE id = $1`, originalPrefix)
		ts.exec(t, `UPDATE movie SET release_date = '2021-01-01' WHERE id = $1`, substring)
		ts.exec(t, `ANALYZE movie`)

		movies, err := NewFeedRepository(ts.db).SearchMovies("heat")

		require.NoError(t, err)
		assert.Equal(t, []int{originalPrefix, substring}, movieIDs(movies))
	})
}

func TestSearchPersons(t *testing.T) {
	t.Run("breaks ties by ID", func(t *testing.T) {
		ts := setupStats(t)

		// More ties than twice the 100 results, all named alike
		tied := make([]int, 201)

		for i := range tied {
			tied[i] = ts.person(t, "Tied", 0)
		}

		movie := ts.movie(t, "Heat")

		// Credited in reverse ID order, so the order of the rows doesn't
		// pass for the tiebreak
		for i := len(tied) - 1; i >= 0; i-- {
			ts.cast(t, movie, tied[i])
		}

		ts.exec(t, `ANALYZE movie_person, person`)

		persons, err := NewFeedRepository(ts.db).SearchPersons("tied", "cast")

		require.NoError(t, err)

		ids := []int{}

		for _, p := range persons {
			ids = append(ids, p.ID)
		}

		assert.Equal(t, tied[:100], ids)
	})

	t.Run("searches every job when given none", func(t *testing.T) {
		ts := setupStats(t)
		director := ts.person(t, "Paul Director", 0)
		ts.credit(t, ts.movie(t, "Heat"), director, "director")

		repo := NewFeedRepository(ts.db)

		persons, err := repo.SearchPersons("paul", "")
		require.NoError(t, err)
		require.Len(t, persons, 1)
		assert.Equal(t, director, persons[0].ID)

		persons, err = repo.SearchPersons("paul", "cast")
		require.NoError(t, err)
		assert.Empty(t, persons)
	})

	t.Run("counts a movie once when the person held two jobs on it", func(t *testing.T) {
		ts := setupStats(t)
		person := ts.person(t, "Paul", 0)
		movie := ts.movie(t, "Heat")
		ts.credit(t, movie, person, "cast")
		ts.credit(t, movie, person, "director")

		persons, err := NewFeedRepository(ts.db).SearchPersons("paul", "")

		require.NoError(t, err)
		require.Len(t, persons, 1)
		assert.Equal(t, 1, persons[0].NumberOfMovies)
	})

	t.Run("ranks an exact name before a prefix, and both before a substring", func(t *testing.T) {
		ts := setupStats(t)
		repo := NewFeedRepository(ts.db)

		substring := ts.person(t, "Jean-Paul", 0)
		prefix := ts.person(t, "Pauline", 0)
		exact := ts.person(t, "Paul", 0)

		// More credits for the lower ranks, so credit count would reverse this
		addCredits := func(person int, movies int) {
			for i := 0; i < movies; i++ {
				ts.credit(t, ts.movie(t, fmt.Sprintf("Credit %d %d", person, i)), person, "cast")
			}
		}

		addCredits(substring, 3)
		addCredits(prefix, 2)
		addCredits(exact, 1)
		ts.exec(t, `ANALYZE movie_person, person`)

		persons, err := repo.SearchPersons("paul", "")

		require.NoError(t, err)
		ids := []int{}
		for _, p := range persons {
			ids = append(ids, p.ID)
		}
		assert.Equal(t, []int{exact, prefix, substring}, ids)
	})
}

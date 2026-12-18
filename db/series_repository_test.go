package db

import (
	"believer/movies/db/dbtest"
	"believer/movies/types"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testSeries struct {
	testStats
	repo *SeriesRepository
}

// setupSeries returns a series repository backed by an empty test database.
func setupSeries(t *testing.T) testSeries {
	t.Helper()

	db := dbtest.Open(t)
	dbtest.Truncate(t, db, "movie", "series")

	return testSeries{testStats{db}, NewSeriesRepository(db)}
}

func (ts testSeries) series(t *testing.T, name string) int {
	t.Helper()

	var id int
	require.NoError(t, ts.db.Get(&id, `INSERT INTO series (name) VALUES ($1) RETURNING id`, name))

	return id
}

func (ts testSeries) parent(t *testing.T, seriesID int, parentID int) {
	t.Helper()
	ts.exec(t, `INSERT INTO series_parents (series_id, parent_id) VALUES ($1, $2)`, seriesID, parentID)
}

func (ts testSeries) inSeries(t *testing.T, seriesID int, movieID int, number float64) {
	t.Helper()
	ts.exec(t, `INSERT INTO movie_series (series_id, movie_id, number_in_series) VALUES ($1, $2, $3)`, seriesID, movieID, number)
}

func (ts testSeries) parentIDs(t *testing.T, seriesID int) []int {
	t.Helper()

	ids := []int{}
	require.NoError(t, ts.db.Select(&ids, `SELECT parent_id FROM series_parents WHERE series_id = $1 ORDER BY parent_id`, seriesID))

	return ids
}

func (ts testSeries) seriesID(t *testing.T, name string) int {
	t.Helper()

	var id int
	require.NoError(t, ts.db.Get(&id, `SELECT id FROM series WHERE name = $1`, name))

	return id
}

func TestSearchSeries(t *testing.T) {
	ts := setupSeries(t)

	trilogy := ts.series(t, "The Dark Knight Trilogy")
	batman := ts.series(t, "Batman")
	ts.series(t, "Dune")

	series, err := ts.repo.SearchSeries("bat")
	require.NoError(t, err)
	require.Len(t, series, 1)
	assert.Equal(t, batman, series[0].ID)

	series, err = ts.repo.SearchSeries("T")
	require.NoError(t, err)

	var ids []int

	for _, s := range series {
		ids = append(ids, s.ID)
	}

	// By name, not by ID
	assert.Equal(t, []int{batman, trilogy}, ids)
}

func TestGetSeriesNames(t *testing.T) {
	ts := setupSeries(t)

	ts.series(t, "Dune")
	ts.series(t, "Batman")

	names, err := ts.repo.GetSeriesNames()
	require.NoError(t, err)
	assert.Equal(t, []string{"Batman", "Dune"}, names)
}

func TestGetAdminSeries(t *testing.T) {
	ts := setupSeries(t)

	dc := ts.series(t, "DC")
	batman := ts.series(t, "Batman")
	trilogy := ts.series(t, "The Dark Knight Trilogy")
	ts.parent(t, trilogy, batman)
	ts.parent(t, trilogy, dc)
	ts.parent(t, batman, dc)

	// Inserted out of order, and tied on number with a lower ID last
	darkKnight := ts.movie(t, "The Dark Knight")
	begins := ts.movie(t, "Batman Begins")
	rises := ts.movie(t, "The Dark Knight Rises")
	ts.inSeries(t, trilogy, darkKnight, 2)
	ts.inSeries(t, trilogy, rises, 2)
	ts.inSeries(t, trilogy, begins, 1)

	// A movie of a child series isn't the series' own
	ts.inSeries(t, batman, ts.movie(t, "Batman (1989)"), 1)

	series, err := ts.repo.GetAdminSeries(batman)
	require.NoError(t, err)
	assert.Equal(t, "Batman", series.Name)
	require.Len(t, series.Parents, 1)
	assert.Equal(t, dc, series.Parents[0].ID)
	require.Len(t, series.Children, 1)
	assert.Equal(t, "The Dark Knight Trilogy", series.Children[0].Name)
	require.Len(t, series.Movies, 1)
	assert.Equal(t, "Batman (1989)", series.Movies[0].Title)

	series, err = ts.repo.GetAdminSeries(trilogy)
	require.NoError(t, err)

	var parents []string

	for _, p := range series.Parents {
		parents = append(parents, p.Name)
	}

	assert.Equal(t, []string{"Batman", "DC"}, parents)
	assert.Empty(t, series.Children)

	var movies []int

	for _, m := range series.Movies {
		movies = append(movies, m.ID)
	}

	assert.Equal(t, []int{begins, darkKnight, rises}, movies)
	assert.Equal(t, 1.0, series.Movies[0].NumberInSeries)

	_, err = ts.repo.GetAdminSeries(999)
	assert.ErrorIs(t, err, sql.ErrNoRows)
}

func TestCreateSeries(t *testing.T) {
	t.Run("without a parent", func(t *testing.T) {
		ts := setupSeries(t)

		id, err := ts.repo.CreateSeries("Batman", "")
		require.NoError(t, err)
		assert.Equal(t, id, ts.seriesID(t, "Batman"))
		assert.Empty(t, ts.parentIDs(t, id))
	})

	t.Run("under an existing parent", func(t *testing.T) {
		ts := setupSeries(t)
		dc := ts.series(t, "DC")

		id, err := ts.repo.CreateSeries("Batman", "DC")
		require.NoError(t, err)
		assert.Equal(t, []int{dc}, ts.parentIDs(t, id))
	})

	t.Run("under a new parent", func(t *testing.T) {
		ts := setupSeries(t)

		id, err := ts.repo.CreateSeries("Batman", "DC")
		require.NoError(t, err)
		assert.Equal(t, []int{ts.seriesID(t, "DC")}, ts.parentIDs(t, id))
	})

	t.Run("rejects a taken name", func(t *testing.T) {
		ts := setupSeries(t)
		ts.series(t, "Batman")

		_, err := ts.repo.CreateSeries("Batman", "DC")
		assert.ErrorIs(t, err, ErrSeriesNameTaken)

		var count int
		require.NoError(t, ts.db.Get(&count, `SELECT count(*) FROM series`))
		assert.Equal(t, 1, count, "the parent isn't created either")
	})

	t.Run("rejects itself as its parent", func(t *testing.T) {
		ts := setupSeries(t)

		_, err := ts.repo.CreateSeries("Batman", "Batman")
		assert.ErrorIs(t, err, ErrSeriesLoop)
	})
}

func TestRenameSeries(t *testing.T) {
	ts := setupSeries(t)
	batman := ts.series(t, "Batman")
	ts.series(t, "DC")

	require.NoError(t, ts.repo.RenameSeries(batman, "The Batman"))
	assert.Equal(t, batman, ts.seriesID(t, "The Batman"))

	assert.ErrorIs(t, ts.repo.RenameSeries(batman, "DC"), ErrSeriesNameTaken)
	assert.NoError(t, ts.repo.RenameSeries(batman, "The Batman"), "keeping its own name")
	assert.ErrorIs(t, ts.repo.RenameSeries(999, "Superman"), sql.ErrNoRows)
}

func TestAddSeriesParent(t *testing.T) {
	t.Run("adds an existing series", func(t *testing.T) {
		ts := setupSeries(t)
		dc := ts.series(t, "DC")
		batman := ts.series(t, "Batman")

		require.NoError(t, ts.repo.AddSeriesParent(batman, "DC"))
		require.NoError(t, ts.repo.AddSeriesParent(batman, "DC"), "adding it again")
		assert.Equal(t, []int{dc}, ts.parentIDs(t, batman))
	})

	t.Run("creates a new series", func(t *testing.T) {
		ts := setupSeries(t)
		dc := ts.series(t, "DC")
		batman := ts.series(t, "Batman")
		ts.parent(t, batman, dc)

		require.NoError(t, ts.repo.AddSeriesParent(batman, "Warner Bros."))
		assert.Equal(t, []int{dc, ts.seriesID(t, "Warner Bros.")}, ts.parentIDs(t, batman))
	})

	t.Run("rejects a loop", func(t *testing.T) {
		ts := setupSeries(t)
		dc := ts.series(t, "DC")
		batman := ts.series(t, "Batman")
		trilogy := ts.series(t, "The Dark Knight Trilogy")
		ts.parent(t, batman, dc)
		ts.parent(t, trilogy, batman)

		assert.ErrorIs(t, ts.repo.AddSeriesParent(dc, "DC"), ErrSeriesLoop, "itself")
		assert.ErrorIs(t, ts.repo.AddSeriesParent(dc, "Batman"), ErrSeriesLoop, "its child")
		assert.ErrorIs(t, ts.repo.AddSeriesParent(dc, "The Dark Knight Trilogy"), ErrSeriesLoop, "its grandchild")
		assert.Empty(t, ts.parentIDs(t, dc))

		// A sibling branch isn't a loop
		require.NoError(t, ts.repo.AddSeriesParent(trilogy, "DC"))
	})

	t.Run("answers not found for a missing series", func(t *testing.T) {
		ts := setupSeries(t)
		ts.series(t, "DC")

		assert.ErrorIs(t, ts.repo.AddSeriesParent(999, "DC"), sql.ErrNoRows)
	})
}

func TestRemoveSeriesParent(t *testing.T) {
	ts := setupSeries(t)
	dc := ts.series(t, "DC")
	wb := ts.series(t, "Warner Bros.")
	batman := ts.series(t, "Batman")
	ts.parent(t, batman, dc)
	ts.parent(t, batman, wb)

	require.NoError(t, ts.repo.RemoveSeriesParent(batman, dc))
	assert.Equal(t, []int{wb}, ts.parentIDs(t, batman))
	assert.Equal(t, dc, ts.seriesID(t, "DC"), "the parent series stays")
}

func TestSeriesMovies(t *testing.T) {
	numbers := func(t *testing.T, ts testSeries, seriesID int) map[int]float64 {
		t.Helper()

		rows := []struct {
			MovieID int     `db:"movie_id"`
			Number  float64 `db:"number_in_series"`
		}{}
		require.NoError(t, ts.db.Select(&rows, `SELECT movie_id, number_in_series FROM movie_series WHERE series_id = $1`, seriesID))

		result := map[int]float64{}

		for _, r := range rows {
			result[r.MovieID] = r.Number
		}

		return result
	}

	t.Run("adds movies", func(t *testing.T) {
		ts := setupSeries(t)
		trilogy := ts.series(t, "The Dark Knight Trilogy")
		batman := ts.series(t, "Batman")
		begins := ts.movie(t, "Batman Begins")
		darkKnight := ts.movie(t, "The Dark Knight")
		rises := ts.movie(t, "The Dark Knight Rises")
		ts.inSeries(t, batman, begins, 5)

		require.NoError(t, ts.repo.AddMoviesToSeries(trilogy, []MovieNumber{{begins, 1.5}, {darkKnight, 2}}))
		assert.Equal(t, map[int]float64{begins: 1.5, darkKnight: 2}, numbers(t, ts, trilogy))

		// One already there, under another number, adds none of them
		assert.ErrorIs(t, ts.repo.AddMoviesToSeries(trilogy, []MovieNumber{{rises, 3}, {begins, 2}}), ErrAlreadyInSeries)
		assert.Equal(t, map[int]float64{begins: 1.5, darkKnight: 2}, numbers(t, ts, trilogy))

		assert.ErrorIs(t, ts.repo.AddMoviesToSeries(999, []MovieNumber{{rises, 1}}), sql.ErrNoRows)
		assert.ErrorIs(t, ts.repo.AddMoviesToSeries(trilogy, []MovieNumber{{rises, 3}, {999, 1}}), sql.ErrNoRows)
		assert.Equal(t, map[int]float64{begins: 1.5, darkKnight: 2}, numbers(t, ts, trilogy))
	})

	t.Run("finds movies to add, without the series' own", func(t *testing.T) {
		ts := setupSeries(t)
		resident := ts.series(t, "Resident Evil")
		other := ts.series(t, "Milla Jovovich")

		// More matches than a search returns, so the series' movies can't
		// be filtered out after the limit
		var ids []int

		for i := range 22 {
			id := ts.movie(t, fmt.Sprintf("Resident Evil %d", i))
			ts.exec(t, `UPDATE movie SET release_date = $2 WHERE id = $1`, id, fmt.Sprintf("%d-01-01", 2000+i))
			ids = append(ids, id)
		}

		// The two latest are in the series, one only in another series
		ts.inSeries(t, resident, ids[21], 1)
		ts.inSeries(t, resident, ids[20], 2)
		ts.inSeries(t, other, ids[19], 1)
		ts.movie(t, "Heat")

		movies, err := ts.repo.SearchMoviesToAdd(resident, "resident evil")
		require.NoError(t, err)

		var found []int

		for _, m := range movies {
			found = append(found, m.ID)
		}

		// Latest release first
		want := slices.Clone(ids[:20])
		slices.Reverse(want)
		assert.Equal(t, want, found)
	})

	t.Run("changes a movie's number", func(t *testing.T) {
		ts := setupSeries(t)
		trilogy := ts.series(t, "The Dark Knight Trilogy")
		batman := ts.series(t, "Batman")
		begins := ts.movie(t, "Batman Begins")
		ts.inSeries(t, trilogy, begins, 1)
		ts.inSeries(t, batman, begins, 5)

		require.NoError(t, ts.repo.SetMovieNumber(trilogy, begins, 0))
		assert.Equal(t, map[int]float64{begins: 0}, numbers(t, ts, trilogy))
		assert.Equal(t, map[int]float64{begins: 5}, numbers(t, ts, batman), "other series keep theirs")

		assert.ErrorIs(t, ts.repo.SetMovieNumber(trilogy, 999, 1), sql.ErrNoRows)
	})

	t.Run("removes a movie", func(t *testing.T) {
		ts := setupSeries(t)
		trilogy := ts.series(t, "The Dark Knight Trilogy")
		batman := ts.series(t, "Batman")
		begins := ts.movie(t, "Batman Begins")
		darkKnight := ts.movie(t, "The Dark Knight")
		ts.inSeries(t, trilogy, begins, 1)
		ts.inSeries(t, trilogy, darkKnight, 2)
		ts.inSeries(t, batman, begins, 5)

		require.NoError(t, ts.repo.RemoveMovieFromSeries(trilogy, begins))
		assert.Equal(t, map[int]float64{darkKnight: 2}, numbers(t, ts, trilogy))
		assert.Equal(t, map[int]float64{begins: 5}, numbers(t, ts, batman))
	})
}

// sectionNames returns the series page's section names, in order.
func sectionNames(sections []types.SeriesMovies) []string {
	names := []string{}

	for _, s := range sections {
		names = append(names, s.Name)
	}

	return names
}

func TestGetSeriesMoviesSections(t *testing.T) {
	t.Run("lists a series under two parents once", func(t *testing.T) {
		ts := setupSeries(t)
		dbtest.Truncate(t, ts.db, "user")
		ts.seedUser(t, 1)

		// Middle-earth holds both trilogies, and the films they share sit
		// under each of them
		middleEarth := ts.series(t, "Middle-earth")
		rings := ts.series(t, "The Lord of the Rings")
		hobbit := ts.series(t, "The Hobbit")
		shared := ts.series(t, "Peter Jackson's Middle-earth")
		ts.parent(t, rings, middleEarth)
		ts.parent(t, hobbit, middleEarth)
		ts.parent(t, shared, rings)
		ts.parent(t, shared, hobbit)
		fellowship := ts.movie(t, "The Fellowship of the Ring")
		ts.inSeries(t, shared, fellowship, 1)

		sections, err := ts.repo.GetSeriesMovies(strconv.Itoa(middleEarth), "1")
		require.NoError(t, err)

		// The page's series first, then each level by name
		assert.Equal(t, []string{"Middle-earth", "The Hobbit", "The Lord of the Rings", "Peter Jackson's Middle-earth"}, sectionNames(sections))
		assert.Equal(t, []int{fellowship}, movieIDs(sections[3].Movies))
	})

	t.Run("lists a series at its shallowest depth", func(t *testing.T) {
		ts := setupSeries(t)
		dbtest.Truncate(t, ts.db, "user")
		ts.seedUser(t, 1)

		// Directly under Middle-earth, and under The Lord of the Rings too
		middleEarth := ts.series(t, "Middle-earth")
		rings := ts.series(t, "The Lord of the Rings")
		shared := ts.series(t, "Peter Jackson's Middle-earth")
		ts.parent(t, rings, middleEarth)
		ts.parent(t, shared, middleEarth)
		ts.parent(t, shared, rings)

		sections, err := ts.repo.GetSeriesMovies(strconv.Itoa(middleEarth), "1")
		require.NoError(t, err)

		// At its deepest, it would come after The Lord of the Rings
		assert.Equal(t, []string{"Middle-earth", "Peter Jackson's Middle-earth", "The Lord of the Rings"}, sectionNames(sections))
	})
}

func TestDeleteSeries(t *testing.T) {
	ts := setupSeries(t)
	dc := ts.series(t, "DC")
	batman := ts.series(t, "Batman")
	trilogy := ts.series(t, "The Dark Knight Trilogy")
	withMovie := ts.series(t, "Nolan")
	empty := ts.series(t, "Empty")
	ts.parent(t, batman, dc)
	ts.inSeries(t, withMovie, ts.movie(t, "Batman Begins"), 1)

	assert.ErrorIs(t, ts.repo.DeleteSeries(dc), ErrSeriesNotEmpty, "with a child series")
	assert.ErrorIs(t, ts.repo.DeleteSeries(batman), ErrSeriesNotEmpty, "with a parent")
	assert.ErrorIs(t, ts.repo.DeleteSeries(withMovie), ErrSeriesNotEmpty, "with a movie")

	require.NoError(t, ts.repo.DeleteSeries(empty))
	require.NoError(t, ts.repo.DeleteSeries(trilogy))

	var names []string
	require.NoError(t, ts.db.Select(&names, `SELECT name FROM series ORDER BY name`))
	assert.Equal(t, []string{"Batman", "DC", "Nolan"}, names)

	assert.ErrorIs(t, ts.repo.DeleteSeries(empty), sql.ErrNoRows)
}

package db

import (
	"believer/movies/db/dbtest"
	"believer/movies/types"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupLists has a ranked list (1) and an unranked one (2), each with the
// same three movies. Ids, titles and release years each put the movies in a
// different order, and "Later" and "Middle" share a release date, so only a
// sort by year and then id gives Middle, Later, First on the unranked list.
func setupLists(t *testing.T) (*ListRepository, *sqlx.DB) {
	t.Helper()

	db := dbtest.Open(t)
	dbtest.Truncate(t, db, "movie", "official_list", "user")

	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.Exec(query, args...)
		require.NoError(t, err)
	}

	exec(`INSERT INTO official_list (id, slug, name, description, source) VALUES
        (1, 'ranked', 'Ranked', 'Top ranked films', 'test'),
        (2, 'unranked', 'Unranked', NULL, 'test')`)
	exec(`INSERT INTO movie (id, title, imdb_id, release_date) VALUES
        (3, 'Later', 'tt3', '2000-01-01'),
        (1, 'First', 'tt1', '2010-01-01'),
        (2, 'Middle', 'tt2', '2000-01-01')`)
	exec(`INSERT INTO official_list_movie (list_id, movie_id, rank) VALUES
        (1, 1, 2), (1, 2, 1), (1, 3, 2),
        (2, 3, NULL), (2, 1, NULL), (2, 2, NULL)`)

	return NewListRepository(db), db
}

type rankedTitle struct {
	Rank  int
	Title string
	Year  string
}

func TestGetList(t *testing.T) {
	t.Run("reads a NULL description as empty", func(t *testing.T) {
		repo, _ := setupLists(t)

		list, err := repo.GetList("2")
		require.NoError(t, err)

		assert.Equal(t, types.List{
			ID:          "2",
			Name:        "Unranked",
			Description: "",
			Slug:        "unranked",
			Source:      "test",
		}, list)
	})

	t.Run("returns a non-empty description", func(t *testing.T) {
		repo, _ := setupLists(t)

		list, err := repo.GetList("1")
		require.NoError(t, err)

		assert.Equal(t, types.List{
			ID:          "1",
			Name:        "Ranked",
			Description: "Top ranked films",
			Slug:        "ranked",
			Source:      "test",
		}, list)
	})
}

func TestGetListMovies(t *testing.T) {
	t.Run("orders a ranked list by rank, then year, then id", func(t *testing.T) {
		repo, _ := setupLists(t)

		movies, err := repo.GetListMovies("1", "1")
		require.NoError(t, err)

		var got []rankedTitle
		for _, m := range movies {
			got = append(got, rankedTitle{m.Rank, m.Title, m.ISOReleaseDate()})
		}

		assert.Equal(t, []rankedTitle{
			{1, "Middle", "2000-01-01"},
			{2, "Later", "2000-01-01"},
			{2, "First", "2010-01-01"},
		}, got)
	})

	t.Run("orders an unranked list by year, then id, with no ranks", func(t *testing.T) {
		repo, _ := setupLists(t)

		movies, err := repo.GetListMovies("2", "1")
		require.NoError(t, err)

		var got []rankedTitle
		for _, m := range movies {
			got = append(got, rankedTitle{m.Rank, m.Title, m.ISOReleaseDate()})
		}

		assert.Equal(t, []rankedTitle{
			{0, "Middle", "2000-01-01"},
			{0, "Later", "2000-01-01"},
			{0, "First", "2010-01-01"},
		}, got)
	})
}

func TestGetListsByMovieID(t *testing.T) {
	repo, _ := setupLists(t)

	lists, err := repo.GetListsByMovieID("1")
	require.NoError(t, err)

	var got []rankedTitle
	for _, l := range lists {
		got = append(got, rankedTitle{Rank: l.Rank, Title: l.Name})
	}

	assert.Equal(t, []rankedTitle{{Rank: 2, Title: "Ranked"}, {Rank: 0, Title: "Unranked"}}, got)
}

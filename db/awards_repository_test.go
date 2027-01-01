package db

import (
	"believer/movies/types"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetGroupedByCategory(t *testing.T) {
	t.Run("links each nominee to their person and movie", func(t *testing.T) {
		ts := setupStats(t)
		heat := ts.movie(t, "Heat")
		mann := ts.person(t, "Michael Mann", 0)
		ts.exec(t, `
INSERT INTO award (imdb_id, name, year, person, person_id, winner, type) VALUES
    ('Heat', 'Best Director', '1996', 'Michael Mann', $1, TRUE, 'academy-award'),
    ('Heat', 'Best Picture', '1996', NULL, NULL, FALSE, 'academy-award')`, mann)

		categories, err := NewAwardsRepository(ts.db).GetGroupedByCategory("1996", "academy-award")

		require.NoError(t, err)
		require.Len(t, categories, 2)

		director := categories[0]
		require.Equal(t, "Best Director", director.Category)
		require.Len(t, director.Nominees, 1)
		assert.Equal(t, fmt.Sprintf("/person/michael-mann-%d", mann), director.Nominees[0].LinkToPerson())
		assert.Equal(t, fmt.Sprintf("/movie/heat-%d", heat), director.Nominees[0].LinkToMovie())

		picture := categories[1]
		require.Equal(t, "Best Picture", picture.Category)
		require.Len(t, picture.Nominees, 1)
		assert.Equal(t, fmt.Sprintf("/movie/heat-%d", heat), picture.Nominees[0].LinkToMovie())
	})

	t.Run("marks movie-level winners and non-winners", func(t *testing.T) {
		ts := setupStats(t)
		ts.movie(t, "Braveheart")
		ts.movie(t, "Heat")
		ts.exec(t, `
INSERT INTO award (imdb_id, name, year, person, person_id, winner, type) VALUES
    ('Braveheart', 'Best Picture', '1996', NULL, NULL, TRUE, 'academy-award'),
    ('Heat', 'Best Picture', '1996', NULL, NULL, FALSE, 'academy-award')`)

		categories, err := NewAwardsRepository(ts.db).GetGroupedByCategory("1996", "academy-award")

		require.NoError(t, err)
		require.Len(t, categories, 1)
		require.Equal(t, "Best Picture", categories[0].Category)
		require.Len(t, categories[0].Nominees, 2)

		assert.Equal(t, "Braveheart", categories[0].Nominees[0].Title.String)
		assert.True(t, categories[0].Nominees[0].Winner)
		assert.Equal(t, "Heat", categories[0].Nominees[1].Title.String)
		assert.False(t, categories[0].Nominees[1].Winner)
	})
}

func TestGetByNominations(t *testing.T) {
	t.Run("counts as many nominations as the movie's page", func(t *testing.T) {
		ts := setupStats(t)
		gwtw := ts.movie(t, "Gone with the Wind")
		ts.exec(t, `
INSERT INTO award (imdb_id, name, year, person, detail, winner, type) VALUES
    -- Three producers share one nomination, in a category the hard-coded
    -- list doesn't hold
    ('Gone with the Wind', 'Best Picture', '1940', 'Producer A', NULL, TRUE, 'academy-award'),
    ('Gone with the Wind', 'Best Picture', '1940', 'Producer B', NULL, TRUE, 'academy-award'),
    ('Gone with the Wind', 'Best Picture', '1940', 'Producer C', NULL, TRUE, 'academy-award'),
    -- Two writers share one, in a category the list holds
    ('Gone with the Wind', 'Adapted Screenplay', '1940', 'Writer A', NULL, FALSE, 'academy-award'),
    ('Gone with the Wind', 'Adapted Screenplay', '1940', 'Writer B', NULL, FALSE, 'academy-award'),
    -- Two in one category, told apart by their detail, are two, which the
    -- list counts as one
    ('Gone with the Wind', 'Editing', '1940', 'Editor', 'Part One', FALSE, 'academy-award'),
    ('Gone with the Wind', 'Editing', '1940', 'Editor', 'Part Two', FALSE, 'academy-award'),
    -- A win and a loss in one category are two rows on the page
    ('Gone with the Wind', 'Supporting Actress', '1940', 'Hattie McDaniel', NULL, TRUE, 'academy-award'),
    ('Gone with the Wind', 'Supporting Actress', '1940', 'Olivia de Havilland', NULL, FALSE, 'academy-award'),
    ('Gone with the Wind', 'Best Picture', '1940', NULL, NULL, FALSE, 'bafta')`)

		awards, err := NewMovieRepository(ts.db).GetMovieAwards("Gone with the Wind")
		require.NoError(t, err)
		groups := types.GroupByCeremony(awards)
		require.NotEmpty(t, groups)
		require.Equal(t, "academy-award", groups[0].Ceremony.Type)
		require.Len(t, groups[0].Awards, 6)

		repo := NewAwardsRepository(ts.db)

		for count := 1; count <= 10; count++ {
			movies, err := repo.GetByNominations("1", count, "academy-award")
			require.NoError(t, err)

			if count == 6 {
				assert.Equal(t, []int{gwtw}, movieIDs(movies))
			} else {
				assert.Empty(t, movies, count)
			}
		}
	})
}

func TestGetGroupedByMovie(t *testing.T) {
	t.Run("orders movies by title, ties by ID", func(t *testing.T) {
		ts := setupStats(t)
		tied := ts.tiedMovies(t, "Heat", 3)
		alien := ts.movie(t, "Alien")

		// Nominated in reverse ID order, so the order of the rows doesn't
		// pass for the tiebreak
		for _, id := range []int{tied[2], tied[1], tied[0], alien} {
			ts.exec(t, `INSERT INTO award (imdb_id, name, year, type) SELECT imdb_id, 'Best Picture', '1996', 'academy-award' FROM movie WHERE id = $1`, id)
		}

		ts.exec(t, `ANALYZE award, movie`)

		movies, err := NewAwardsRepository(ts.db).GetGroupedByMovie("1996", "academy-award")

		require.NoError(t, err)

		ids := []int{}

		for _, m := range movies {
			ids = append(ids, m.MovieID)
		}

		assert.Equal(t, []int{alien, tied[0], tied[1], tied[2]}, ids)
	})
}

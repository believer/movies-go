package db

import (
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
}

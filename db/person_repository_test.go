package db

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetAwards(t *testing.T) {
	t.Run("returns the person's awards of every ceremony, latest first", func(t *testing.T) {
		ts := setupStats(t)
		dune := ts.movie(t, "Dune")
		ts.movie(t, "Interstellar")
		zimmer := ts.person(t, "Hans Zimmer", 0)
		other := ts.person(t, "Greig Fraser", 0)
		ts.exec(t, `
INSERT INTO award (imdb_id, name, year, person, person_id, winner, type) VALUES
    ('Interstellar', 'Music (Original Score)', '2014', 'Hans Zimmer', $1, FALSE, 'academy-award'),
    ('Dune', 'Original Score', '2022', 'Hans Zimmer', $1, TRUE, 'bafta'),
    ('Dune', 'Music (Original Score)', '2021', 'Hans Zimmer', $1, TRUE, 'academy-award'),
    ('Dune', 'Cinematography', '2021', 'Greig Fraser', $2, TRUE, 'academy-award')`, zimmer, other)

		awards, err := NewPersonRepository(ts.db).GetAwards(fmt.Sprint(zimmer))

		require.NoError(t, err)
		require.Len(t, awards, 3)
		assert.Equal(t, []string{"2022", "2021", "2014"}, []string{awards[0].Year, awards[1].Year, awards[2].Year})
		assert.Equal(t, []string{"bafta", "academy-award", "academy-award"}, []string{awards[0].Type, awards[1].Type, awards[2].Type})
		assert.Equal(t, int64(dune), awards[0].MovieID.Int64)
	})
}

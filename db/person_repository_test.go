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

func TestGetPersonByID(t *testing.T) {
	t.Run("includes each credit's IMDb ID and seen status", func(t *testing.T) {
		ts := setupStats(t)
		var heat int
		require.NoError(t, ts.db.Get(&heat, `INSERT INTO movie (title, imdb_id) VALUES ('Heat', 'tt0113277') RETURNING id`))
		mann := ts.person(t, "Michael Mann", 0)
		ts.credit(t, heat, mann, "director")
		ts.watch(t, 1, heat, "2024-01-01 20:00")

		person, err := NewPersonRepository(ts.db).GetPersonByID(fmt.Sprint(mann), "1")

		require.NoError(t, err)
		require.Len(t, person.Director, 1)
		assert.Equal(t, heat, person.Director[0].ID)
		assert.Equal(t, "Heat", person.Director[0].Title)
		assert.Equal(t, "tt0113277", person.Director[0].ImdbID)
		assert.True(t, person.Director[0].Seen)
	})
}

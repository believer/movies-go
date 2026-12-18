package awards

import (
	"believer/movies/db/dbtest"
	"database/sql"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	barbie        = "tt1517268"
	marriageStory = "tt7653254"
)

type award struct {
	Type   string `db:"type"`
	Year   string `db:"year"`
	Name   string `db:"name"`
	Winner bool   `db:"winner"`
	// Person is the nominee's name in the CSV, and Matched the name of the
	// person it was matched to by person_id
	Person  sql.NullString `db:"person"`
	Matched sql.NullString `db:"matched"`
	Detail  sql.NullString `db:"detail"`
}

func text(s string) sql.NullString {
	return sql.NullString{String: s, Valid: true}
}

// Barbie's awards, once added. America Ferrera, Noah Baumbach, the
// songwriters and the production designers aren't among Barbie's people, so
// awards naming them are left out. Best Picture names Margot Robbie, who is,
// but goes to the movie. Costume Design names Jacqueline Durran for the
// BAFTA, but not for the Academy Award.
var (
	barbieOscars = []award{
		{Type: "academy-award", Year: "2023", Name: "Actor in a Supporting Role", Person: text("Ryan Gosling"), Matched: text("Ryan Gosling")},
		{Type: "academy-award", Year: "2023", Name: "Art Direction"},
		{Type: "academy-award", Year: "2023", Name: "Best Picture"},
		{Type: "academy-award", Year: "2023", Name: "Costume Design"},
		{Type: "academy-award", Year: "2023", Name: "Music (Original Song)", Detail: text("I'm Just Ken")},
		{Type: "academy-award", Year: "2023", Name: "Music (Original Song)", Winner: true, Detail: text("What Was I Made For?")},
		{Type: "academy-award", Year: "2023", Name: "Writing (Adapted Screenplay)", Person: text("Greta Gerwig"), Matched: text("Greta Gerwig")},
	}
	barbieBaftas = []award{
		{Type: "bafta", Year: "2023", Name: "Costume Design", Person: text("Jacqueline Durran"), Matched: text("Jacqueline Durran")},
		{Type: "bafta", Year: "2023", Name: "Leading Actress", Person: text("Margot Robbie"), Matched: text("Margot Robbie")},
		{Type: "bafta", Year: "2023", Name: "Original Screenplay", Person: text("Greta Gerwig"), Matched: text("Greta Gerwig")},
		{Type: "bafta", Year: "2023", Name: "Supporting Actor", Person: text("Ryan Gosling"), Matched: text("Ryan Gosling")},
	}
)

// Stored awards the CSVs overwrite: the song won, Ryan Gosling didn't, and
// Margot Robbie's award gets her person ID
const (
	staleOscar  = `INSERT INTO award (name, imdb_id, winner, year, detail, type) VALUES ('Music (Original Song)', 'tt1517268', false, '2023', 'What Was I Made For?', 'academy-award')`
	staleBaftas = `
INSERT INTO award (name, imdb_id, winner, year, person, person_id, type)
    VALUES ('Supporting Actor', 'tt1517268', true, '2023', 'Ryan Gosling', 2, 'bafta'), ('Leading Actress', 'tt1517268', false, '2023', 'Margot Robbie', NULL, 'bafta')`
)

// setup puts Barbie in the database with some of its nominees among its
// people, and its co-writer Noah Baumbach in Marriage Story only.
func setup(t *testing.T) *sqlx.DB {
	t.Helper()

	db := dbtest.Open(t)
	dbtest.Truncate(t, db, "movie", "person", "award")

	exec(t, db, `
INSERT INTO movie (id, title, imdb_id, release_date)
    VALUES (1, 'Barbie', 'tt1517268', '2023-07-21'), (2, 'Marriage Story', 'tt7653254', '2019-11-06');

INSERT INTO person (id, name, original_id)
    VALUES (1, 'Margot Robbie', 1), (2, 'Ryan Gosling', 2), (3, 'Greta Gerwig', 3), (4, 'Jacqueline Durran', 4), (5, 'Noah Baumbach', 5);

-- Awards match the movie's people by name, whatever their job
INSERT INTO movie_person (movie_id, person_id, job)
    VALUES (1, 1, 'cast'), (1, 1, 'producer'), (1, 2, 'cast'), (1, 3, 'director'), (1, 4, 'producer'), (2, 5, 'director');
`)

	return db
}

func exec(t *testing.T, db *sqlx.DB, query string) {
	t.Helper()

	_, err := db.Exec(query)
	require.NoError(t, err)
}

func add(t *testing.T, db *sqlx.DB, addAwards func(*sqlx.Tx, string) error, id string) {
	t.Helper()

	tx, err := db.Beginx()
	require.NoError(t, err)
	defer tx.Rollback()

	require.NoError(t, addAwards(tx, id))
	require.NoError(t, tx.Commit())
}

func awardsOf(t *testing.T, db *sqlx.DB, imdbID string, awardType string) []award {
	t.Helper()

	var rows []award
	require.NoError(t, db.Select(&rows, `
SELECT
    a.type,
    a.year,
    a.name,
    a.winner,
    a.person,
    p.name AS matched,
    a.detail
FROM
    award a
    LEFT JOIN person p ON p.id = a.person_id
WHERE
    a.imdb_id = $1
    AND a.type = $2
ORDER BY
    a.name,
    a.person,
    a.detail`, imdbID, awardType))

	return rows
}

func count(t *testing.T, db *sqlx.DB, query string) int {
	t.Helper()

	var n int
	require.NoError(t, db.Get(&n, query))

	return n
}

func TestAddOscars(t *testing.T) {
	t.Run("adds a movie's Academy Awards, naming people in the acting, directing and crafts categories", func(t *testing.T) {
		db := setup(t)
		exec(t, db, staleOscar)

		add(t, db, AddOscars, barbie)

		assert.Equal(t, barbieOscars, awardsOf(t, db, barbie, "academy-award"))
		assert.Empty(t, awardsOf(t, db, marriageStory, "academy-award"), "only the movie's awards are added")
	})

	t.Run("adds the same awards again without duplicating them", func(t *testing.T) {
		db := setup(t)

		add(t, db, AddOscars, barbie)
		add(t, db, AddOscars, barbie)

		assert.Equal(t, barbieOscars, awardsOf(t, db, barbie, "academy-award"))
	})
}

func TestAddBaftas(t *testing.T) {
	t.Run("adds a movie's BAFTAs, naming people in every category", func(t *testing.T) {
		db := setup(t)
		exec(t, db, staleBaftas)

		add(t, db, AddBaftas, barbie)

		assert.Equal(t, barbieBaftas, awardsOf(t, db, barbie, "bafta"))
	})

	t.Run("adds the same awards again without duplicating them", func(t *testing.T) {
		db := setup(t)

		add(t, db, AddBaftas, barbie)
		add(t, db, AddBaftas, barbie)

		assert.Equal(t, barbieBaftas, awardsOf(t, db, barbie, "bafta"))
	})
}

func TestAddGuldbagge(t *testing.T) {
	// Triangle of Sadness with its director and one of its supporting
	// actors. Zlatko Burić isn't among its people, so his award is left out.
	// Best Film goes to the movie.
	const triangleOfSadness = "tt7322224"
	triangleOfSadnessGuldbagge := []award{
		{Type: "guldbagge", Year: "2023", Name: "Best Actress in a Supporting Role", Winner: true, Person: text("Dolly de Leon"), Matched: text("Dolly de Leon")},
		{Type: "guldbagge", Year: "2023", Name: "Best Director", Winner: true, Person: text("Ruben Östlund"), Matched: text("Ruben Östlund")},
		{Type: "guldbagge", Year: "2023", Name: "Best Film", Winner: true},
		{Type: "guldbagge", Year: "2023", Name: "Best Screenplay", Person: text("Ruben Östlund"), Matched: text("Ruben Östlund")},
	}

	setupTriangle := func(t *testing.T) *sqlx.DB {
		db := setup(t)
		exec(t, db, `
INSERT INTO movie (id, title, imdb_id, release_date) VALUES (3, 'Triangle of Sadness', 'tt7322224', '2022-09-28');
INSERT INTO person (id, name, original_id) VALUES (6, 'Ruben Östlund', 6), (7, 'Dolly de Leon', 7);
INSERT INTO movie_person (movie_id, person_id, job) VALUES (3, 6, 'director'), (3, 6, 'writer'), (3, 7, 'cast');
`)

		return db
	}

	t.Run("adds a movie's Guldbagge Awards, naming people in the acting, directing and crafts categories", func(t *testing.T) {
		db := setupTriangle(t)

		add(t, db, AddGuldbagge, triangleOfSadness)

		assert.Equal(t, triangleOfSadnessGuldbagge, awardsOf(t, db, triangleOfSadness, "guldbagge"))
	})

	t.Run("adds the same awards again without duplicating them", func(t *testing.T) {
		db := setupTriangle(t)

		add(t, db, AddGuldbagge, triangleOfSadness)
		add(t, db, AddGuldbagge, triangleOfSadness)

		assert.Equal(t, triangleOfSadnessGuldbagge, awardsOf(t, db, triangleOfSadness, "guldbagge"))
	})
}

func TestAddAwardsWithoutID(t *testing.T) {
	t.Run("adds nothing for a movie without an IMDb ID", func(t *testing.T) {
		db := setup(t)

		// The 1949 BAFTAs list Hungry Minds without an IMDb ID or
		// nominees. Without the empty ID check, its title and year match.
		exec(t, db, `
INSERT INTO movie (id, title, imdb_id, release_date) VALUES (3, 'Hungry Minds', 'tt0000003', '1948-09-30');
INSERT INTO movie_person (movie_id, person_id, job) VALUES (3, 5, 'cast');
`)

		add(t, db, AddOscars, "")
		add(t, db, AddBaftas, "")
		add(t, db, AddGuldbagge, "")

		assert.Equal(t, 0, count(t, db, `SELECT count(*) FROM award`))
	})
}

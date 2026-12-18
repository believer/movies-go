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

// add adds every ceremony's awards for the movie with the IMDb ID id, as
// movie intake does
func add(t *testing.T, db *sqlx.DB, id string) {
	t.Helper()

	tx, err := db.Beginx()
	require.NoError(t, err)
	defer tx.Rollback()

	require.NoError(t, Add(tx, id))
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

		add(t, db, barbie)

		assert.Equal(t, barbieOscars, awardsOf(t, db, barbie, "academy-award"))
		assert.Empty(t, awardsOf(t, db, marriageStory, "academy-award"), "only the movie's awards are added")
	})

	t.Run("adds the same awards again without duplicating them", func(t *testing.T) {
		db := setup(t)

		add(t, db, barbie)
		add(t, db, barbie)

		assert.Equal(t, barbieOscars, awardsOf(t, db, barbie, "academy-award"))
	})
}

func TestAddBaftas(t *testing.T) {
	t.Run("adds a movie's BAFTAs, naming people in every category", func(t *testing.T) {
		db := setup(t)
		exec(t, db, staleBaftas)

		add(t, db, barbie)

		assert.Equal(t, barbieBaftas, awardsOf(t, db, barbie, "bafta"))
	})

	t.Run("adds the same awards again without duplicating them", func(t *testing.T) {
		db := setup(t)

		add(t, db, barbie)
		add(t, db, barbie)

		assert.Equal(t, barbieBaftas, awardsOf(t, db, barbie, "bafta"))
	})
}

const triangleOfSadness = "tt7322224"

// setupTriangle adds Triangle of Sadness to setup, with its director and one
// of its supporting actors among its people.
func setupTriangle(t *testing.T) *sqlx.DB {
	t.Helper()

	db := setup(t)
	exec(t, db, `
INSERT INTO movie (id, title, imdb_id, release_date) VALUES (3, 'Triangle of Sadness', 'tt7322224', '2022-09-28');
INSERT INTO person (id, name, original_id) VALUES (6, 'Ruben Östlund', 6), (7, 'Dolly de Leon', 7);
INSERT INTO movie_person (movie_id, person_id, job) VALUES (3, 6, 'director'), (3, 6, 'writer'), (3, 7, 'cast');
`)

	return db
}

func TestAddGuldbagge(t *testing.T) {
	// Triangle of Sadness with its director and one of its supporting
	// actors. Zlatko Burić isn't among its people, so his award is left out.
	// Best Film goes to the movie.
	triangleOfSadnessGuldbagge := []award{
		{Type: "guldbagge", Year: "2023", Name: "Best Actress in a Supporting Role", Winner: true, Person: text("Dolly de Leon"), Matched: text("Dolly de Leon")},
		{Type: "guldbagge", Year: "2023", Name: "Best Director", Winner: true, Person: text("Ruben Östlund"), Matched: text("Ruben Östlund")},
		{Type: "guldbagge", Year: "2023", Name: "Best Film", Winner: true},
		{Type: "guldbagge", Year: "2023", Name: "Best Screenplay", Person: text("Ruben Östlund"), Matched: text("Ruben Östlund")},
	}

	t.Run("adds a movie's Guldbagge Awards, naming people in the acting, directing and crafts categories", func(t *testing.T) {
		db := setupTriangle(t)

		add(t, db, triangleOfSadness)

		assert.Equal(t, triangleOfSadnessGuldbagge, awardsOf(t, db, triangleOfSadness, "guldbagge"))
	})

	t.Run("adds the same awards again without duplicating them", func(t *testing.T) {
		db := setupTriangle(t)

		add(t, db, triangleOfSadness)
		add(t, db, triangleOfSadness)

		assert.Equal(t, triangleOfSadnessGuldbagge, awardsOf(t, db, triangleOfSadness, "guldbagge"))
	})
}

func TestAddCannes(t *testing.T) {
	// Decision to Leave competed in the same year without winning
	const decisionToLeave = "tt12477480"

	setupCannes := func(t *testing.T) *sqlx.DB {
		db := setupTriangle(t)
		exec(t, db, `
INSERT INTO movie (id, title, imdb_id, release_date) VALUES (4, 'Decision to Leave', 'tt12477480', '2022-06-29');
INSERT INTO movie_person (movie_id, person_id, job) VALUES (4, 6, 'cast');
`)

		return db
	}

	t.Run("adds the Palme d'Or to the movie, a win or a place in the competition", func(t *testing.T) {
		db := setupCannes(t)

		add(t, db, triangleOfSadness)
		add(t, db, decisionToLeave)

		// It names no one, though Ruben Östlund is among both movies' people
		assert.Equal(t, []award{{Type: "cannes", Year: "2022", Name: "Palme d'Or", Winner: true}}, awardsOf(t, db, triangleOfSadness, "cannes"))
		assert.Equal(t, []award{{Type: "cannes", Year: "2022", Name: "Palme d'Or"}}, awardsOf(t, db, decisionToLeave, "cannes"))
	})

	t.Run("names the top prize as it was called that year", func(t *testing.T) {
		db := setup(t)
		exec(t, db, `INSERT INTO movie (id, title, imdb_id, release_date) VALUES (3, 'M*A*S*H', 'tt0066026', '1970-01-25')`)

		add(t, db, "tt0066026")

		assert.Equal(t, []award{{Type: "cannes", Year: "1970", Name: "Grand Prix du Festival", Winner: true}}, awardsOf(t, db, "tt0066026", "cannes"))
	})
}

func TestAddFestivals(t *testing.T) {
	const (
		joker        = "tt7286456"
		spiritedAway = "tt0245429"
		bloodySunday = "tt0280491"
	)

	t.Run("adds the Golden Lion to the movie, a win or a place in the competition", func(t *testing.T) {
		db := setup(t)
		exec(t, db, `INSERT INTO movie (id, title, imdb_id, release_date) VALUES (3, 'Joker', 'tt7286456', '2019-10-02')`)

		add(t, db, joker)
		add(t, db, marriageStory)

		assert.Equal(t, []award{{Type: "venice", Year: "2019", Name: "Golden Lion", Winner: true}}, awardsOf(t, db, joker, "venice"))
		assert.Equal(t, []award{{Type: "venice", Year: "2019", Name: "Golden Lion"}}, awardsOf(t, db, marriageStory, "venice"))
	})

	t.Run("adds a shared Golden Bear to each of its winners", func(t *testing.T) {
		db := setup(t)
		exec(t, db, `INSERT INTO movie (id, title, imdb_id, release_date) VALUES (3, 'Spirited Away', 'tt0245429', '2001-07-20'), (4, 'Bloody Sunday', 'tt0280491', '2002-01-25')`)

		add(t, db, spiritedAway)
		add(t, db, bloodySunday)

		assert.Equal(t, []award{{Type: "berlin", Year: "2002", Name: "Golden Bear", Winner: true}}, awardsOf(t, db, spiritedAway, "berlin"))
		assert.Equal(t, []award{{Type: "berlin", Year: "2002", Name: "Golden Bear", Winner: true}}, awardsOf(t, db, bloodySunday, "berlin"))
	})
}

func TestAddGoldenGlobes(t *testing.T) {
	t.Run("adds acting, directing and writing to the people, and Best Picture and the songs to the movie", func(t *testing.T) {
		db := setup(t)

		add(t, db, barbie)

		assert.Equal(t, []award{
			{Type: "golden-globe", Year: "2024", Name: "Best Actress – Musical or Comedy", Person: text("Margot Robbie"), Matched: text("Margot Robbie")},
			{Type: "golden-globe", Year: "2024", Name: "Best Director", Person: text("Greta Gerwig"), Matched: text("Greta Gerwig")},
			{Type: "golden-globe", Year: "2024", Name: "Best Motion Picture – Musical or Comedy"},
			{Type: "golden-globe", Year: "2024", Name: "Best Original Song", Detail: text("Dance the Night")},
			{Type: "golden-globe", Year: "2024", Name: "Best Original Song", Detail: text("I'm Just Ken")},
			{Type: "golden-globe", Year: "2024", Name: "Best Original Song", Winner: true, Detail: text("What Was I Made For?")},
			{Type: "golden-globe", Year: "2024", Name: "Best Screenplay", Person: text("Greta Gerwig"), Matched: text("Greta Gerwig")},
			{Type: "golden-globe", Year: "2024", Name: "Best Supporting Actor", Person: text("Ryan Gosling"), Matched: text("Ryan Gosling")},
		}, awardsOf(t, db, barbie, "golden-globe"))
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

		add(t, db, "")

		assert.Equal(t, 0, count(t, db, `SELECT count(*) FROM award`))
	})
}

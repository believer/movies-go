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
		{Type: "bafta", Year: "2024", Name: "Costume Design", Person: text("Jacqueline Durran"), Matched: text("Jacqueline Durran")},
		{Type: "bafta", Year: "2024", Name: "Leading Actress", Person: text("Margot Robbie"), Matched: text("Margot Robbie")},
		{Type: "bafta", Year: "2024", Name: "Original Screenplay", Person: text("Greta Gerwig"), Matched: text("Greta Gerwig")},
		{Type: "bafta", Year: "2024", Name: "Supporting Actor", Person: text("Ryan Gosling"), Matched: text("Ryan Gosling")},
	}
)

// Stored awards the CSVs overwrite: the song won, Ryan Gosling didn't, and
// Margot Robbie's award gets her person ID
const (
	staleOscar  = `INSERT INTO award (name, imdb_id, winner, year, detail, type) VALUES ('Music (Original Song)', 'tt1517268', false, '2023', 'What Was I Made For?', 'academy-award')`
	staleBaftas = `
INSERT INTO award (name, imdb_id, winner, year, person, person_id, type)
    VALUES ('Supporting Actor', 'tt1517268', true, '2024', 'Ryan Gosling', 2, 'bafta'), ('Leading Actress', 'tt1517268', false, '2024', 'Margot Robbie', NULL, 'bafta')`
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

	t.Run("matches a row without an IMDb ID by title and release year", func(t *testing.T) {
		db := setup(t)

		// A movie without an IMDb ID must not shadow the title match when
		// FilmId is empty. Rock Paper Scissors (2025 BAFTA) and Daybreak In
		// Udi (two 1950 BAFTA rows) have no FilmId in baftas.csv.
		exec(t, db, `
INSERT INTO movie (id, title, imdb_id, release_date)
    VALUES (3, 'The Kingdom', '', NULL),
        (4, 'rock paper scissors', 'tt0000004', '2024-03-01'),
        (5, 'DAYBREAK IN UDI', 'tt0000005', '1949-01-01');
INSERT INTO person (id, name, original_id) VALUES (6, 'Rosie Holsworth', 6);
INSERT INTO movie_person (movie_id, person_id, job) VALUES (4, 6, 'producer');
`)

		add(t, db, "tt0000004")
		add(t, db, "tt0000005")

		assert.Equal(t, []award{
			{Type: "bafta", Year: "2025", Name: "British Short Film", Winner: true, Person: text("Rosie Holsworth"), Matched: text("Rosie Holsworth")},
		}, awardsOf(t, db, "tt0000004", "bafta"))
		assert.Equal(t, []award{
			{Type: "bafta", Year: "1950", Name: "Documentary", Winner: true},
			{Type: "bafta", Year: "1950", Name: "United Nations Award - for the best Film embodying one or more of the principles of the United Nations Charter"},
		}, awardsOf(t, db, "tt0000005", "bafta"))
	})

	t.Run("does not match a row without an IMDb ID when the release year is wrong", func(t *testing.T) {
		db := setup(t)

		// Hungry Minds is a 1949 BAFTA (expects a 1948 release)
		exec(t, db, `
INSERT INTO movie (id, title, imdb_id, release_date)
    VALUES (3, 'Hungry Minds', 'tt0000003', '1949-09-30');
`)

		add(t, db, "tt0000003")

		assert.Empty(t, awardsOf(t, db, "tt0000003", "bafta"))
	})

	t.Run("does not add awards to another movie sharing the title during single-movie intake", func(t *testing.T) {
		db := setup(t)

		exec(t, db, `
INSERT INTO movie (id, title, imdb_id, release_date)
    VALUES (3, 'Hungry Minds', 'tt0000003', '1948-09-30'),
        (4, 'Hungry Minds', 'tt0000004', '2020-01-01');
`)

		add(t, db, "tt0000004")

		assert.Empty(t, awardsOf(t, db, "tt0000004", "bafta"))
		assert.Empty(t, awardsOf(t, db, "tt0000003", "bafta"))
	})

	t.Run("does not match rows without an IMDb ID for ceremonies without title matching", func(t *testing.T) {
		db := setup(t)

		// Dangerous Curves (1956 Golden Globe) and Che (2008 Cannes) have no FilmId
		exec(t, db, `
INSERT INTO movie (id, title, imdb_id, release_date)
    VALUES (3, 'Dangerous Curves', 'tt0000003', '1955-01-01'),
        (4, 'Che', 'tt0000004', '2007-01-01');
`)

		add(t, db, "tt0000003")
		add(t, db, "tt0000004")

		assert.Empty(t, awardsOf(t, db, "tt0000003", "golden-globe"))
		assert.Empty(t, awardsOf(t, db, "tt0000004", "cannes"))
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

func TestAddNominees(t *testing.T) {
	const (
		fallenIdol      = "tt0040338"
		captainPhillips = "tt1535109"
		sandPebbles     = "tt0060934"
	)

	t.Run("gives a row without nominees to the movie, with no person", func(t *testing.T) {
		db := setup(t)

		// The Fallen Idol's 1949 BAFTAs name no one, though every BAFTA
		// names people. Its Academy Awards name Carol Reed.
		exec(t, db, `
INSERT INTO movie (id, title, imdb_id, release_date) VALUES (3, 'The Fallen Idol', 'tt0040338', '1948-09-30');
INSERT INTO person (id, name, original_id) VALUES (6, 'Ralph Richardson', 6), (7, 'Carol Reed', 7);
INSERT INTO movie_person (movie_id, person_id, job) VALUES (3, 6, 'cast'), (3, 7, 'director');
`)

		add(t, db, fallenIdol)

		assert.Equal(t, []award{
			{Type: "bafta", Year: "1949", Name: "British Film", Winner: true},
			{Type: "bafta", Year: "1949", Name: "Film From Any Source"},
		}, awardsOf(t, db, fallenIdol, "bafta"))
		assert.Equal(t, []award{
			{Type: "academy-award", Year: "1949", Name: "Directing", Person: text("Carol Reed"), Matched: text("Carol Reed")},
		}, awardsOf(t, db, fallenIdol, "academy-award"))
	})

	t.Run("adds no award for a named nominee who isn't among the movie's people", func(t *testing.T) {
		db := setup(t)
		exec(t, db, `DELETE FROM movie_person WHERE movie_id = 1`)

		add(t, db, barbie)

		assert.Empty(t, awardsOf(t, db, barbie, "bafta"))
	})

	t.Run("names the person whose name is the nominee's over one whose name contains it", func(t *testing.T) {
		db := setup(t)

		// Barkhad Abdirahman, also in Captain Phillips, has the lower ID
		exec(t, db, `
INSERT INTO movie (id, title, imdb_id, release_date) VALUES (3, 'Captain Phillips', 'tt1535109', '2013-10-11');
INSERT INTO person (id, name, original_id) VALUES (7, 'barkhad abdi', 7), (6, 'Barkhad Abdirahman', 6);
INSERT INTO movie_person (movie_id, person_id, job) VALUES (3, 6, 'cast'), (3, 7, 'cast');
`)

		add(t, db, captainPhillips)

		assert.Equal(t, []award{
			{Type: "academy-award", Year: "2013", Name: "Actor in a Supporting Role", Person: text("Barkhad Abdi"), Matched: text("barkhad abdi")},
			{Type: "academy-award", Year: "2013", Name: "Best Picture"},
			{Type: "academy-award", Year: "2013", Name: "Sound Editing"},
			{Type: "academy-award", Year: "2013", Name: "Sound Mixing"},
		}, awardsOf(t, db, captainPhillips, "academy-award"))
	})

	t.Run("names the same person on every run when several contain the nominee", func(t *testing.T) {
		db := setup(t)

		// Inserted in reverse ID order, so the table's own order differs
		exec(t, db, `
INSERT INTO movie (id, title, imdb_id, release_date) VALUES (3, 'The Sand Pebbles', 'tt0060934', '1966-12-20');
INSERT INTO person (id, name, original_id) VALUES (8, 'Makoto Iwamatsu', 8), (7, 'Mako Iwamatsu', 7), (6, 'Mako Hattori', 6);
INSERT INTO movie_person (movie_id, person_id, job) VALUES (3, 8, 'cast'), (3, 7, 'cast'), (3, 6, 'cast');
`)

		add(t, db, sandPebbles)
		add(t, db, sandPebbles)

		assert.Equal(t, []award{
			{Type: "academy-award", Year: "1966", Name: "Actor in a Supporting Role", Person: text("Mako"), Matched: text("Mako Hattori")},
			{Type: "academy-award", Year: "1966", Name: "Art Direction (Color)"},
			{Type: "academy-award", Year: "1966", Name: "Best Picture"},
			{Type: "academy-award", Year: "1966", Name: "Cinematography (Color)"},
			{Type: "academy-award", Year: "1966", Name: "Sound Mixing"},
		}, awardsOf(t, db, sandPebbles, "academy-award"))
		// The Golden Globes give his full name, which only one of them has
		assert.Equal(t, []award{
			{Type: "golden-globe", Year: "1967", Name: "Best Motion Picture – Drama"},
			{Type: "golden-globe", Year: "1967", Name: "Best Supporting Actor", Person: text("Mako Iwamatsu"), Matched: text("Mako Iwamatsu")},
		}, awardsOf(t, db, sandPebbles, "golden-globe"))
	})
}

func TestFindPerson(t *testing.T) {
	t.Run("matches a nominee's % and _ as themselves", func(t *testing.T) {
		db := setup(t)
		exec(t, db, `
INSERT INTO person (id, name, original_id) VALUES (6, '50% Greta', 6), (7, 'Greta_Gerwig', 7), (8, 'Back\slash', 8);
INSERT INTO movie_person (movie_id, person_id, job) VALUES (1, 6, 'cast'), (1, 7, 'cast'), (1, 8, 'cast');
`)

		tx, err := db.Beginx()
		require.NoError(t, err)
		defer tx.Rollback()

		for nominee, want := range map[string]int{"%": 6, "Greta%Gerwig": 0, "_": 7, "Greta_": 7, "Greta Gerwi_": 0, `\s`: 8, `\`: 8} {
			id, err := findPerson(tx, barbie, nominee)
			require.NoError(t, err)
			assert.Equal(t, want, id, nominee)
		}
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

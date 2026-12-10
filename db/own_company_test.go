package db

import (
	"believer/movies/types"
	"fmt"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupOwnCompany is setupStats with no production companies or Own
// companies.
func setupOwnCompany(t *testing.T) testStats {
	t.Helper()

	ts := setupStats(t)
	ts.exec(t, `TRUNCATE production_company, own_company RESTART IDENTITY CASCADE`)

	return ts
}

// company adds a production company and returns its ID. TMDB IDs start at
// 1001, so a query joining on the ID instead finds nothing.
func (ts testStats) company(t *testing.T, name string) int {
	t.Helper()

	var id int

	if err := ts.db.Get(&id, `INSERT INTO production_company (tmdb_id, name) SELECT COALESCE(MAX(tmdb_id), 1000) + 1, $1 FROM production_company RETURNING id`, name); err != nil {
		t.Fatal(err)
	}

	return id
}

// produce makes a company one of a movie's production companies.
func (ts testStats) produce(t *testing.T, movieID int, companyIDs ...int) {
	t.Helper()

	for _, companyID := range companyIDs {
		ts.exec(t, `INSERT INTO movie_company (movie_id, company_id) VALUES ($1, $2)`, movieID, companyID)
	}
}

// own makes a person the founder, owner or both of a company, by their TMDB
// IDs as the sync stores them.
func (ts testStats) own(t *testing.T, personID, companyID int, founded, owned bool) {
	t.Helper()
	ts.exec(t, `
INSERT INTO own_company (person_tmdb_id, company_tmdb_id, founded, owned)
SELECT p.original_id, c.tmdb_id, $3, $4 FROM person p, production_company c WHERE p.id = $1 AND c.id = $2`, personID, companyID, founded, owned)
}

func TestGetOwnCompanies(t *testing.T) {
	t.Run("lists a person's companies by name, with the user's watched count", func(t *testing.T) {
		ts := setupOwnCompany(t)
		sandler := ts.person(t, "Adam Sandler", 0)
		other := ts.person(t, "Other", 0)
		madison := ts.company(t, "Happy Madison")
		bigs := ts.company(t, "Bigs")
		notMine := ts.company(t, "Not mine")

		seen := ts.movie(t, "Seen")
		unseen := ts.movie(t, "Unseen")
		theirs := ts.movie(t, "Theirs")
		ts.watch(t, 1, seen, "2024-01-01")
		// A rewatch counts once
		ts.watch(t, 1, seen, "2024-02-01")
		ts.watch(t, 2, theirs, "2024-01-01")
		ts.produce(t, seen, madison, notMine)
		ts.produce(t, unseen, madison)
		ts.produce(t, theirs, madison)

		// Added out of name order
		ts.own(t, sandler, madison, true, true)
		ts.own(t, sandler, bigs, false, true)
		ts.own(t, other, notMine, true, false)

		companies, err := NewPersonRepository(ts.db).GetOwnCompanies(strconv.Itoa(sandler), "1")

		require.NoError(t, err)
		assert.Equal(t, []types.OwnCompany{
			{ID: bigs, Name: "Bigs", Owned: true},
			{ID: madison, Name: "Happy Madison", Founded: true, Owned: true, Movies: 3, Seen: 1},
		}, companies)
	})
}

func TestGetCompanyOwners(t *testing.T) {
	t.Run("lists a company's founders and owners by name", func(t *testing.T) {
		ts := setupOwnCompany(t)
		madison := ts.company(t, "Happy Madison")
		other := ts.company(t, "Other")
		sandler := ts.person(t, "Adam Sandler", 0)
		giarraputo := ts.person(t, "Jack Giarraputo", 0)
		stranger := ts.person(t, "Stranger", 0)

		ts.own(t, sandler, madison, true, true)
		ts.own(t, giarraputo, madison, true, false)
		ts.own(t, stranger, other, true, false)

		owners, err := NewProductionCompanyRepository(ts.db).GetCompanyOwners(strconv.Itoa(madison))

		require.NoError(t, err)
		assert.Equal(t, []types.CompanyOwner{
			{ID: sandler, Name: "Adam Sandler", Founded: true, Owned: true},
			{ID: giarraputo, Name: "Jack Giarraputo", Founded: true},
		}, owners)
	})
}

func TestCastOwnCompanies(t *testing.T) {
	t.Run("names the cast members' own companies that produced the movie", func(t *testing.T) {
		ts := setupOwnCompany(t)
		movie := ts.movie(t, "Grown Ups")
		madison := ts.company(t, "Happy Madison")
		bigs := ts.company(t, "Bigs")
		notThisOne := ts.company(t, "Not this one")
		ts.produce(t, movie, madison, bigs)

		sandler := ts.person(t, "Adam Sandler", 2)
		rock := ts.person(t, "Chris Rock", 1)
		// Owns a company that produced the movie, but directed it
		director := ts.person(t, "Director", 0)
		ts.cast(t, movie, sandler, rock)
		ts.credit(t, movie, director, "director")

		ts.own(t, sandler, madison, true, true)
		ts.own(t, sandler, bigs, true, false)
		ts.own(t, rock, notThisOne, true, false)
		ts.own(t, director, madison, true, false)

		cast, _, err := NewMovieRepository(ts.db).Cast(strconv.Itoa(movie))

		require.NoError(t, err)

		owned := map[string][]string{}

		for _, job := range cast {
			for _, p := range job.People {
				owned[fmt.Sprintf("%s %s", job.Job, p.Name)] = p.OwnCompanies
			}
		}

		assert.Equal(t, map[string][]string{
			"Cast Adam Sandler": {"Bigs", "Happy Madison"},
			"Cast Chris Rock":   nil,
			"Director Director": nil,
		}, owned)
	})
}

func TestGetOwnProductions(t *testing.T) {
	t.Run("ranks actors by watched movies their own companies produced", func(t *testing.T) {
		ts := setupOwnCompany(t)
		madison := ts.company(t, "Happy Madison")
		bigs := ts.company(t, "Bigs")
		sandler := ts.person(t, "Adam Sandler", 0)
		ts.own(t, sandler, madison, true, true)
		ts.own(t, sandler, bigs, true, false)

		// Both his companies produced one, which counts once
		both := ts.movie(t, "Both")
		other := ts.movie(t, "Other")
		ts.produce(t, both, madison, bigs)
		ts.produce(t, other, madison)
		ts.cast(t, both, sandler)
		ts.cast(t, other, sandler)
		ts.watch(t, 1, both, "2024-01-01")
		ts.watch(t, 1, both, "2024-02-01")
		ts.watch(t, 1, other, "2024-01-01")

		// Produced by his company, but he only directed it
		directed := ts.movie(t, "Directed")
		ts.produce(t, directed, madison)
		ts.credit(t, directed, sandler, "director")
		ts.watch(t, 1, directed, "2024-01-01")

		// Acted in, but not his company's
		elsewhere := ts.movie(t, "Elsewhere")
		ts.cast(t, elsewhere, sandler)
		ts.watch(t, 1, elsewhere, "2024-01-01")

		// Only user 2 watched it
		theirs := ts.movie(t, "Theirs")
		ts.produce(t, theirs, madison)
		ts.cast(t, theirs, sandler)
		ts.watch(t, 2, theirs, "2024-01-01")

		items, err := NewStatsRepository(ts.db).GetOwnProductions("1")

		require.NoError(t, err)
		assert.Equal(t, []types.ListItem{{ID: strconv.Itoa(sandler), Name: "Adam Sandler", Count: 2}}, items)
	})
}

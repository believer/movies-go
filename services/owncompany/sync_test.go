package owncompany

import (
	"believer/movies/db/dbtest"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const stored = `SELECT person_tmdb_id, company_tmdb_id, founded, owned FROM own_company ORDER BY person_tmdb_id, company_tmdb_id`

type row struct {
	Person  int  `db:"person_tmdb_id"`
	Company int  `db:"company_tmdb_id"`
	Founded bool `db:"founded"`
	Owned   bool `db:"owned"`
}

func setupSync(t *testing.T) *sqlx.DB {
	t.Helper()

	db := dbtest.Open(t)
	dbtest.Truncate(t, db, "own_company")

	return db
}

func rows(t *testing.T, db *sqlx.DB) []row {
	t.Helper()

	var got []row
	require.NoError(t, db.Select(&got, stored))

	return got
}

func TestSync(t *testing.T) {
	t.Run("adds, updates and removes pairs to match", func(t *testing.T) {
		db := setupSync(t)
		_, err := db.Exec(`INSERT INTO own_company VALUES (488, 56, true, false), (489, 56, true, false), (1, 1, true, false)`)
		require.NoError(t, err)

		// Kennedy's pair keeps founded and gains owned, so an upsert that
		// keeps the stored row fails
		report, err := Sync(db, []OwnCompany{spielbergAmblin, kennedyAmblin, spielbergDW})

		require.NoError(t, err)
		assert.Equal(t, 3, report.Checked)
		assert.Equal(t, []Change{
			{Kind: Added, Person: "person 488", Company: "company 7", Now: "owned"},
			{Kind: Updated, Person: "person 489", Company: "company 56", Was: "founded", Now: "founded,owned"},
			{Kind: Removed, Person: "person 1", Company: "company 1", Was: "founded"},
		}, report.Changes)
		assert.Equal(t, 1, report.Added)
		assert.Equal(t, 1, report.Updated)
		assert.Equal(t, 1, report.Removed)
		assert.Equal(t, []row{
			{488, 7, false, true},
			{488, 56, true, false},
			{489, 56, true, true},
		}, rows(t, db))
	})

	t.Run("changes nothing when run again", func(t *testing.T) {
		db := setupSync(t)
		pairs := []OwnCompany{spielbergAmblin, kennedyAmblin}

		_, err := Sync(db, pairs)
		require.NoError(t, err)

		report, err := Sync(db, pairs)

		require.NoError(t, err)
		assert.Equal(t, Report{Checked: 2}, report)
		assert.False(t, report.Changed())
	})
}

func TestPlan(t *testing.T) {
	t.Run("reports what Sync would change, and writes nothing", func(t *testing.T) {
		db := setupSync(t)
		_, err := db.Exec(`INSERT INTO own_company VALUES (1, 1, true, false)`)
		require.NoError(t, err)

		report, err := Plan(db, []OwnCompany{spielbergAmblin})

		require.NoError(t, err)
		assert.Equal(t, 1, report.Added)
		assert.Equal(t, 1, report.Removed)
		assert.Equal(t, []row{{1, 1, true, false}}, rows(t, db))
	})
}

func TestChangeNames(t *testing.T) {
	db := setupSync(t)
	dbtest.Truncate(t, db, "person", "production_company")
	_, err := db.Exec(`
INSERT INTO person (id, name, original_id) VALUES (1, 'Steven Spielberg', 488);
INSERT INTO production_company (id, tmdb_id, name) VALUES (1, 56, 'Amblin Entertainment')`)
	require.NoError(t, err)

	report, err := Plan(db, []OwnCompany{spielbergAmblin, spielbergDW})

	require.NoError(t, err)
	assert.Equal(t, []Change{
		{Kind: Added, Person: "Steven Spielberg", Company: "Amblin Entertainment", Now: "founded"},
		{Kind: Added, Person: "Steven Spielberg", Company: "company 7", Now: "owned"},
	}, report.Changes)
}

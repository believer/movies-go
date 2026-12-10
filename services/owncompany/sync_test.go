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
		assert.Equal(t, Report{Checked: 3, Added: 1, Updated: 1, Removed: 1}, report)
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
		assert.Equal(t, Report{Checked: 1, Added: 1, Removed: 1}, report)
		assert.Equal(t, []row{{1, 1, true, false}}, rows(t, db))
	})
}

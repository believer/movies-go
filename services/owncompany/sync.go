package owncompany

import (
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// Report is what a sync changed, or what a plan would change.
type Report struct {
	// Checked counts the pairs synced
	Checked int
	Added   int
	// Updated counts the pairs whose founded or owned changed
	Updated int
	Removed int
}

// Changed reports whether the sync changed anything in the database.
func (r Report) Changed() bool {
	return r.Added > 0 || r.Updated > 0 || r.Removed > 0
}

// Plan reports what Sync would change, and writes nothing.
func Plan(db *sqlx.DB, all []OwnCompany) (Report, error) {
	return run(db, all, false)
}

// Sync makes own_company hold exactly the pairs, in one transaction,
// touching only the rows that change.
func Sync(db *sqlx.DB, all []OwnCompany) (Report, error) {
	return run(db, all, true)
}

func run(db *sqlx.DB, all []OwnCompany, commit bool) (Report, error) {
	report := Report{Checked: len(all)}
	tx, err := db.Beginx()

	if err != nil {
		return report, err
	}

	defer tx.Rollback()

	var rows []struct {
		Person  int  `db:"person_tmdb_id"`
		Company int  `db:"company_tmdb_id"`
		Founded bool `db:"founded"`
		Owned   bool `db:"owned"`
	}

	if err := tx.Select(&rows, `SELECT person_tmdb_id, company_tmdb_id, founded, owned FROM own_company`); err != nil {
		return report, err
	}

	existing := map[pair]OwnCompany{}

	for _, r := range rows {
		existing[pair{r.Person, r.Company}] = OwnCompany{PersonID: r.Person, CompanyID: r.Company, Founded: r.Founded, Owned: r.Owned}
	}

	// Each change goes in one statement, so the first sync's inserts take
	// one round trip rather than one per pair
	var upsert, remove []OwnCompany

	for _, o := range all {
		key := pair{o.PersonID, o.CompanyID}
		old, ok := existing[key]
		delete(existing, key)

		switch {
		case !ok:
			report.Added++
			upsert = append(upsert, o)
		case old.Founded != o.Founded || old.Owned != o.Owned:
			report.Updated++
			upsert = append(upsert, o)
		}
	}

	for _, o := range existing {
		report.Removed++
		remove = append(remove, o)
	}

	if !commit {
		return report, nil
	}

	if len(upsert) > 0 {
		persons, companies, founded, owned := columns(upsert)

		if _, err := tx.Exec(`
INSERT INTO own_company (person_tmdb_id, company_tmdb_id, founded, owned)
SELECT
    *
FROM
    unnest($1::int[], $2::int[], $3::bool[], $4::bool[])
ON CONFLICT (person_tmdb_id, company_tmdb_id)
    DO UPDATE SET
        founded = excluded.founded,
        owned = excluded.owned`, persons, companies, founded, owned); err != nil {
			return report, err
		}
	}

	if len(remove) > 0 {
		persons, companies, _, _ := columns(remove)

		if _, err := tx.Exec(`
DELETE FROM own_company AS o USING unnest($1::int[], $2::int[]) AS r (person_tmdb_id, company_tmdb_id)
WHERE o.person_tmdb_id = r.person_tmdb_id
    AND o.company_tmdb_id = r.company_tmdb_id`, persons, companies); err != nil {
			return report, err
		}
	}

	return report, tx.Commit()
}

func columns(all []OwnCompany) (persons, companies pq.Int64Array, founded, owned pq.BoolArray) {
	for _, o := range all {
		persons = append(persons, int64(o.PersonID))
		companies = append(companies, int64(o.CompanyID))
		founded = append(founded, o.Founded)
		owned = append(owned, o.Owned)
	}

	return persons, companies, founded, owned
}

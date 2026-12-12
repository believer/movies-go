package owncompany

import (
	"fmt"
	"slices"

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
	// Changes lists each pair added, updated or removed, in that order
	Changes []Change
}

// Kind is how a sync changes a pair.
type Kind string

const (
	Added   Kind = "added"
	Updated Kind = "updated"
	Removed Kind = "removed"
)

// Change is a pair a sync adds, updates or removes. Was and Now are its
// relation before and after: founded, owned or founded,owned, and empty
// where the pair isn't stored, or won't be.
type Change struct {
	Kind Kind
	// Person and Company are names from the database, or the TMDB ID where
	// it doesn't have them
	Person, Company string
	Was, Now        string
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

	var added, updated, removed []OwnCompany
	was := map[pair]OwnCompany{}

	for _, o := range all {
		key := pair{o.PersonID, o.CompanyID}
		old, ok := existing[key]
		delete(existing, key)

		switch {
		case !ok:
			report.Added++
			added = append(added, o)
		case old.Founded != o.Founded || old.Owned != o.Owned:
			report.Updated++
			updated = append(updated, o)
			was[key] = old
		}
	}

	for _, o := range existing {
		report.Removed++
		removed = append(removed, o)
	}

	sortPairs(removed)
	upsert = slices.Concat(added, updated)
	remove = removed

	if report.Changed() {
		names, err := lookupNames(tx, slices.Concat(upsert, remove))

		if err != nil {
			return report, err
		}

		for _, o := range added {
			report.Changes = append(report.Changes, names.change(Added, o, OwnCompany{}, o))
		}

		for _, o := range updated {
			report.Changes = append(report.Changes, names.change(Updated, o, was[pair{o.PersonID, o.CompanyID}], o))
		}

		for _, o := range removed {
			report.Changes = append(report.Changes, names.change(Removed, o, o, OwnCompany{}))
		}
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

// nameLookup holds the names of the people and companies in the database
type nameLookup struct {
	people, companies map[int]string
}

func lookupNames(tx *sqlx.Tx, pairs []OwnCompany) (nameLookup, error) {
	var people, companies pq.Int64Array

	for _, o := range pairs {
		people = append(people, int64(o.PersonID))
		companies = append(companies, int64(o.CompanyID))
	}

	n := nameLookup{people: map[int]string{}, companies: map[int]string{}}

	for _, q := range []struct {
		query string
		ids   pq.Int64Array
		names map[int]string
	}{
		{`SELECT original_id, name FROM person WHERE original_id = ANY ($1)`, people, n.people},
		{`SELECT tmdb_id, name FROM production_company WHERE tmdb_id = ANY ($1)`, companies, n.companies},
	} {
		var rows []struct {
			ID   int    `db:"id"`
			Name string `db:"name"`
		}

		if err := tx.Select(&rows, `SELECT id, name FROM (`+q.query+`) AS t (id, name)`, q.ids); err != nil {
			return n, err
		}

		for _, r := range rows {
			q.names[r.ID] = r.Name
		}
	}

	return n, nil
}

func (n nameLookup) change(kind Kind, o, was, now OwnCompany) Change {
	c := Change{Kind: kind, Person: n.people[o.PersonID], Company: n.companies[o.CompanyID]}

	if c.Person == "" {
		c.Person = fmt.Sprintf("person %d", o.PersonID)
	}

	if c.Company == "" {
		c.Company = fmt.Sprintf("company %d", o.CompanyID)
	}

	if was.Founded || was.Owned {
		c.Was = was.relation()
	}

	if now.Founded || now.Owned {
		c.Now = now.relation()
	}

	return c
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

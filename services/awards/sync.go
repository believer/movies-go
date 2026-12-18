package awards

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jmoiron/sqlx"
)

// Report is what a sync changed for a ceremony, or what a plan would change.
type Report struct {
	Ceremony string
	// Skipped is true for a ceremony that wasn't selected, which has nothing
	// else in its report
	Skipped bool
	// Checked counts the rows in the ceremony's CSV whose movie is in the
	// database
	Checked int
	Added   int
	// Updated counts the awards whose winner or person changed
	Updated int
	// Changes lists each award added or updated, in the order of the CSV
	Changes []Change
}

// Change is an award a sync adds or updates.
type Change struct {
	// Added is false for an award that was stored and changed
	Added bool
	Movie string
	// Award is the year and category, with the person or song it names
	Award string
	// Winner is whether the award is a win
	Winner bool
	// Updates say how an updated award was stored differently
	Updates []string
}

// Changed reports whether the sync changed anything in the database.
func (r Report) Changed() bool {
	return r.Added > 0 || r.Updated > 0
}

// Progress is called with a ceremony's report so far before its first row
// and after each row, along with how many of its rows have their movie in
// the database.
type Progress func(r Report, total int)

// Plan reports what Sync would change. It adds the awards in a transaction
// it rolls back, so it writes nothing. progress may be nil.
func Plan(db *sqlx.DB, progress Progress, only ...string) ([]Report, error) {
	return run(db, progress, false, only)
}

// Sync adds the awards in the ceremonies' CSVs to every movie in the
// database, in one transaction, touching only the awards that change.
// progress may be nil. only names the ceremonies to sync, by Keys; none
// syncs them all, and the others are reported as skipped.
func Sync(db *sqlx.DB, progress Progress, only ...string) ([]Report, error) {
	return run(db, progress, true, only)
}

// ceremonies are in the order movie intake adds them
var ceremonies = []ceremony{oscars, goldenGlobes, baftas, guldbagge, cannes, venice, berlin}

// Keys are the names of the ceremonies to pick from, such as "oscars"
func Keys() []string {
	keys := make([]string, len(ceremonies))

	for i, c := range ceremonies {
		keys[i] = c.key
	}

	return keys
}

func run(db *sqlx.DB, progress Progress, commit bool, only []string) ([]Report, error) {
	selected := make(map[string]bool, len(only))

	for _, key := range only {
		if !slices.Contains(Keys(), key) {
			return nil, fmt.Errorf("unknown ceremony %q, expected one of %s", key, strings.Join(Keys(), ", "))
		}

		selected[key] = true
	}

	tx, err := db.Beginx()

	if err != nil {
		return nil, err
	}

	defer tx.Rollback()

	// The movies are read once, rather than looked up for each row of the
	// CSVs. A movie without an IMDb ID would match the rows without one.
	var movies []struct {
		ImdbID string `db:"imdb_id"`
		Title  string `db:"title"`
	}

	if err := tx.Select(&movies, `SELECT imdb_id, title FROM movie WHERE imdb_id <> ''`); err != nil {
		return nil, err
	}

	inDatabase := make(map[string]string, len(movies))

	for _, m := range movies {
		inDatabase[m.ImdbID] = m.Title
	}

	var reports []Report

	for _, c := range ceremonies {
		if len(selected) > 0 && !selected[c.key] {
			reports = append(reports, Report{Ceremony: c.name, Skipped: true})
			continue
		}

		report, err := c.add(tx, inDatabase, progress)

		if err != nil {
			return nil, fmt.Errorf("add %s: %w", c.name, err)
		}

		reports = append(reports, report)
	}

	if !commit {
		return reports, nil
	}

	return reports, tx.Commit()
}

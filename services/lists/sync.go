package lists

import (
	"believer/movies/services/intake"
	"believer/movies/services/tmdb"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// Syncer makes the official lists in the database match their files.
type Syncer struct {
	db     *sqlx.DB
	intake *intake.Intake
	// source checks, without writing, that TMDB knows a missing movie
	source intake.MovieSource
	// Progress, when set, is called before each movie missing from the
	// database is added, or checked on TMDB by Plan: the nth of total
	Progress func(id string, n, total int)
}

func New(db *sqlx.DB, in *intake.Intake, source intake.MovieSource) *Syncer {
	return &Syncer{db: db, intake: in, source: source}
}

// Report is what a sync of one list changed, or what a plan would change.
type Report struct {
	Slug string
	// Checked counts the list's IDs
	Checked int
	// Created is set when no list had the slug
	Created bool
	// Updated is set when the list's name, description or source changed
	Updated bool
	// NewMovies are the IDs of movies added to the database
	NewMovies []string
	// Added, Removed and Reranked count the list's movies
	Added    int
	Removed  int
	Reranked int
	// Edits describe how the list's name, description or source changed
	Edits []string
	// AddedMovies, RemovedMovies and RerankedMovies name the movies behind
	// the counts
	AddedMovies, RemovedMovies, RerankedMovies []Placed
	// Unresolved are the IDs TMDB doesn't know. They're left out of the list.
	Unresolved []string
}

// Placed is a movie at a rank on a list, where 0 is unranked. Name is its
// title, or its ID for a movie not yet in the database. Was is the rank it
// had, and Now the rank it gets.
type Placed struct {
	Name     string
	Was, Now int
}

// Changed reports whether the sync changed anything in the database.
func (r Report) Changed() bool {
	return r.Created || r.Updated || len(r.NewMovies) > 0 || r.Added > 0 || r.Removed > 0 || r.Reranked > 0
}

// Plan reports what Sync would change, and writes nothing. Movies missing
// from the database are checked on TMDB.
func (s *Syncer) Plan(l List) (Report, error) {
	return s.run(l, false)
}

// Sync adds the list's missing movies with movie intake, then creates or
// updates the list and its movies in one transaction. The list keeps its ID,
// and movies that keep their place aren't touched, so syncing an unchanged
// list changes nothing.
func (s *Syncer) Sync(l List) (Report, error) {
	return s.run(l, true)
}

// name fills the report's lists of movies, ordered by rank, with the titles
// of those in the database.
func (s *Syncer) name(report *Report, placed map[int]Placed, added, removed, reranked []int64) error {
	ids := slices.Concat(added, removed, reranked)

	var rows []struct {
		ID    int    `db:"id"`
		Title string `db:"title"`
	}

	if err := s.db.Select(&rows, `SELECT id, title FROM movie WHERE id = ANY ($1)`, pq.Array(ids)); err != nil {
		return err
	}

	titles := map[int]string{}

	for _, r := range rows {
		titles[r.ID] = r.Title
	}

	collect := func(ids []int64, dst *[]Placed, by func(Placed) int) {
		for _, id := range ids {
			p := placed[int(id)]
			p.Name = titles[int(id)]
			*dst = append(*dst, p)
		}

		slices.SortStableFunc(*dst, func(a, b Placed) int {
			if by(a) != by(b) {
				return by(a) - by(b)
			}

			return strings.Compare(a.Name, b.Name)
		})
	}

	now := func(p Placed) int { return p.Now }
	collect(added, &report.AddedMovies, now)
	collect(removed, &report.RemovedMovies, func(p Placed) int { return p.Was })
	collect(reranked, &report.RerankedMovies, now)

	// The planned new movies were added to the report first
	slices.SortStableFunc(report.AddedMovies, func(a, b Placed) int {
		if a.Now != b.Now {
			return a.Now - b.Now
		}

		return strings.Compare(a.Name, b.Name)
	})

	return nil
}

type stored struct {
	ID          int    `db:"id"`
	Name        string `db:"name"`
	Description string `db:"description"`
	Source      string `db:"source"`
}

func (s *Syncer) run(l List, apply bool) (Report, error) {
	report := Report{Slug: l.Slug, Checked: len(l.IDs)}

	refs := make([]intake.MovieRef, len(l.IDs))

	for i, external := range l.IDs {
		refs[i] = intake.ByExternalID(external)
	}

	// movieIDs holds the database ID of each of the list's movies, 0 for
	// one missing from the database
	movieIDs, err := s.intake.LookupAll(refs)

	if err != nil {
		return report, fmt.Errorf("%s: %w", l.Slug, err)
	}

	var missing []int

	for i, id := range movieIDs {
		if id == 0 {
			missing = append(missing, i)
		}
	}

	// Sync gives each missing movie its new ID and Plan leaves it at 0. A
	// movie TMDB doesn't know gets -1.
	for n, i := range missing {
		external := l.IDs[i]
		var err error

		if s.Progress != nil {
			s.Progress(external, n+1, len(missing))
		}

		if apply {
			movieIDs[i], err = s.intake.EnsureMovie(intake.ByExternalID(external), intake.MovieOptions{})
		} else {
			_, _, err = s.source.Fetch(external)
		}

		if errors.Is(err, intake.ErrMovieNotFound) || errors.Is(err, tmdb.ErrNotFound) {
			report.Unresolved = append(report.Unresolved, external)
			movieIDs[i] = -1
			continue
		}

		if err != nil {
			return report, fmt.Errorf("%s: %s: %w", l.Slug, external, err)
		}

		report.NewMovies = append(report.NewMovies, external)
	}

	// want maps the ID of each movie in the database to its rank
	want := map[int]int{}
	idFor := map[int]string{}

	for i, id := range movieIDs {
		external := l.IDs[i]

		switch id {
		case -1:
			continue
		case 0:
			// A planned new movie can't be on the list yet
			report.Added++
			report.AddedMovies = append(report.AddedMovies, Placed{Name: external, Now: l.Rank(i)})
			continue
		}

		if other, ok := idFor[id]; ok {
			return report, fmt.Errorf("%s: %s and %s are the same movie", l.Slug, other, external)
		}

		idFor[id] = external
		want[id] = l.Rank(i)
	}

	var current stored
	err = s.db.Get(&current, `SELECT id, name, COALESCE(description, '') AS description, source FROM official_list WHERE slug = $1`, l.Slug)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		report.Created = true
	case err != nil:
		return report, err
	default:
		if current.Name != l.Name {
			report.Edits = append(report.Edits, fmt.Sprintf("name: %s → %s", current.Name, l.Name))
		}

		if current.Description != l.Description {
			report.Edits = append(report.Edits, "description changed")
		}

		if current.Source != l.Source {
			report.Edits = append(report.Edits, fmt.Sprintf("source: %s → %s", current.Source, l.Source))
		}

		report.Updated = len(report.Edits) > 0
	}

	// have maps the ID of each movie on the stored list to its rank
	have := map[int]int{}

	if !report.Created {
		var rows []struct {
			MovieID int `db:"movie_id"`
			Rank    int `db:"rank"`
		}

		if err := s.db.Select(&rows, `SELECT movie_id, COALESCE(rank, 0) AS rank FROM official_list_movie WHERE list_id = $1`, current.ID); err != nil {
			return report, err
		}

		for _, row := range rows {
			have[row.MovieID] = row.Rank
		}
	}

	var added, addedRanks, removed, reranked, newRanks []int64
	placed := map[int]Placed{}

	for id, rank := range want {
		old, ok := have[id]

		switch {
		case !ok:
			added = append(added, int64(id))
			addedRanks = append(addedRanks, int64(rank))
			placed[id] = Placed{Now: rank}
		case old != rank:
			reranked = append(reranked, int64(id))
			newRanks = append(newRanks, int64(rank))
			placed[id] = Placed{Was: old, Now: rank}
		}
	}

	for id := range have {
		if _, ok := want[id]; !ok {
			removed = append(removed, int64(id))
			placed[id] = Placed{Was: have[id]}
		}
	}

	if err := s.name(&report, placed, added, removed, reranked); err != nil {
		return report, err
	}

	report.Added += len(added)
	report.Removed = len(removed)
	report.Reranked = len(reranked)

	if !apply || !report.Changed() {
		return report, nil
	}

	tx, err := s.db.Beginx()

	if err != nil {
		return report, err
	}

	defer tx.Rollback()

	listID := current.ID

	if report.Created {
		err = tx.Get(&listID, `INSERT INTO official_list (slug, name, description, source) VALUES ($1, $2, NULLIF ($3, ''), $4) RETURNING id`, l.Slug, l.Name, l.Description, l.Source)
	} else {
		_, err = tx.Exec(`UPDATE official_list SET name = $2, description = NULLIF ($3, ''), source = $4, updated_at = now() WHERE id = $1`, listID, l.Name, l.Description, l.Source)
	}

	if err != nil {
		return report, fmt.Errorf("%s: write list: %w", l.Slug, err)
	}

	if _, err := tx.Exec(`DELETE FROM official_list_movie WHERE list_id = $1 AND movie_id = ANY ($2)`, listID, pq.Array(removed)); err != nil {
		return report, fmt.Errorf("%s: remove movies: %w", l.Slug, err)
	}

	_, err = tx.Exec(`
UPDATE
    official_list_movie l
SET
    rank = NULLIF (v.rank, 0)
FROM
    unnest($2::int[], $3::int[]) AS v (movie_id, rank)
WHERE
    l.list_id = $1
    AND l.movie_id = v.movie_id`, listID, pq.Array(reranked), pq.Array(newRanks))

	if err != nil {
		return report, fmt.Errorf("%s: rerank movies: %w", l.Slug, err)
	}

	_, err = tx.Exec(`
INSERT INTO official_list_movie (list_id, movie_id, rank)
SELECT
    $1,
    v.movie_id,
    NULLIF (v.rank, 0)
FROM
    unnest($2::int[], $3::int[]) AS v (movie_id, rank)`, listID, pq.Array(added), pq.Array(addedRanks))

	if err != nil {
		return report, fmt.Errorf("%s: add movies: %w", l.Slug, err)
	}

	return report, tx.Commit()
}

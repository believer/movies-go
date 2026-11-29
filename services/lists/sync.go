package lists

import (
	"believer/movies/services/intake"
	"believer/movies/services/tmdb"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// Syncer makes the official lists in the database match their files.
type Syncer struct {
	db     *sqlx.DB
	intake *intake.Intake
	// source checks, without writing, that TMDB knows a missing movie
	source intake.MovieSource
}

func New(db *sqlx.DB, in *intake.Intake, source intake.MovieSource) *Syncer {
	return &Syncer{db, in, source}
}

// Report is what a sync of one list changed, or what a plan would change.
type Report struct {
	Slug string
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
	// Unresolved are the IDs TMDB doesn't know. They're left out of the list.
	Unresolved []string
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

type stored struct {
	ID          int    `db:"id"`
	Name        string `db:"name"`
	Description string `db:"description"`
	Source      string `db:"source"`
}

func (s *Syncer) run(l List, apply bool) (Report, error) {
	report := Report{Slug: l.Slug}

	// want maps the ID of each movie in the database to its rank
	want := map[int]int{}
	idFor := map[int]string{}

	for i, external := range l.IDs {
		ref := intake.ByExternalID(external)
		id, err := s.intake.Lookup(ref)

		if err != nil {
			return report, fmt.Errorf("%s: %s: %w", l.Slug, external, err)
		}

		if id == 0 {
			if apply {
				id, err = s.intake.EnsureMovie(ref, intake.MovieOptions{})
			} else {
				_, _, err = s.source.Fetch(external)
			}

			if errors.Is(err, intake.ErrMovieNotFound) || errors.Is(err, tmdb.ErrNotFound) {
				report.Unresolved = append(report.Unresolved, external)
				continue
			}

			if err != nil {
				return report, fmt.Errorf("%s: %s: %w", l.Slug, external, err)
			}

			report.NewMovies = append(report.NewMovies, external)

			// A plan has no ID for a new movie, and it can't be on the list yet
			if id == 0 {
				report.Added++
				continue
			}
		}

		if other, ok := idFor[id]; ok {
			return report, fmt.Errorf("%s: %s and %s are the same movie", l.Slug, other, external)
		}

		idFor[id] = external
		want[id] = i + 1
	}

	var current stored
	err := s.db.Get(&current, `SELECT id, name, COALESCE(description, '') AS description, source FROM official_list WHERE slug = $1`, l.Slug)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		report.Created = true
	case err != nil:
		return report, err
	default:
		report.Updated = current.Name != l.Name || current.Description != l.Description || current.Source != l.Source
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

	for id, rank := range want {
		old, ok := have[id]

		switch {
		case !ok:
			added = append(added, int64(id))
			addedRanks = append(addedRanks, int64(rank))
		case old != rank:
			reranked = append(reranked, int64(id))
			newRanks = append(newRanks, int64(rank))
		}
	}

	for id := range have {
		if _, ok := want[id]; !ok {
			removed = append(removed, int64(id))
		}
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
    rank = v.rank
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
    v.rank
FROM
    unnest($2::int[], $3::int[]) AS v (movie_id, rank)`, listID, pq.Array(added), pq.Array(addedRanks))

	if err != nil {
		return report, fmt.Errorf("%s: add movies: %w", l.Slug, err)
	}

	return report, tx.Commit()
}

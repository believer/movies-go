// Package intake brings movies into the diary from TMDB and keeps them up to
// date. See Movie intake in GLOSSARY.md.
package intake

import (
	"believer/movies/services/awards"
	"believer/movies/services/tmdb"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

var (
	// ErrMovieNotFound is returned when a movie is neither in the database
	// nor on TMDB.
	ErrMovieNotFound = errors.New("movie not found")

	// ErrAlreadyInSeries is returned when the movie already has the given
	// number in the series.
	ErrAlreadyInSeries = errors.New("movie already in series")
)

// MovieSource fetches a movie's details and credits by IMDb or TMDB ID, and
// returns tmdb.ErrNotFound for unknown movies. tmdb.Client is the production
// source, tmdbtest.Fake the one used in tests.
type MovieSource interface {
	Fetch(id string) (tmdb.MovieDetailsResponse, tmdb.MovieCreditsResponse, error)
}

type Intake struct {
	db     *sqlx.DB
	source MovieSource
}

func New(db *sqlx.DB, source MovieSource) *Intake {
	return &Intake{db, source}
}

// MovieRef identifies a movie, either by its ID in the database or by an
// IMDb or TMDB ID.
type MovieRef struct {
	id       int
	external string
}

// ByID refers to a movie already in the database.
func ByID(id int) MovieRef {
	return MovieRef{id: id}
}

// ByExternalID refers to a movie by IMDb ID (tt…) or TMDB ID (digits).
func ByExternalID(id string) MovieRef {
	return MovieRef{external: id}
}

// SeriesEntry places a movie in a series. ID refers to an existing series;
// when it's zero, the series named Name is used, and created if missing.
type SeriesEntry struct {
	ID     int
	Name   string
	Number float64
}

type MovieOptions struct {
	// WilhelmScream is only recorded when the movie is first added.
	WilhelmScream bool
	Series        *SeriesEntry
}

// EnsureMovie makes sure the movie is in the database and returns its ID. A
// movie that is missing is fetched from TMDB and added with its cast, crew,
// genres, languages, countries, production companies and awards. A movie
// that already exists is not refreshed; use RefreshMovie for that.
func (i *Intake) EnsureMovie(ref MovieRef, opts MovieOptions) (int, error) {
	p, err := i.resolve(ref)

	if err != nil {
		return 0, err
	}

	tx, err := i.db.Beginx()

	if err != nil {
		return 0, err
	}

	defer tx.Rollback()

	id, err := i.write(tx, p, opts)

	if err != nil {
		return 0, err
	}

	return id, tx.Commit()
}

// RefreshMovie fetches the movie from TMDB again and overwrites its details,
// cast, crew, genres, languages, countries, production companies and awards.
func (i *Intake) RefreshMovie(movieID int) error {
	details, credits, err := i.fetchStored(movieID)

	if err != nil {
		return err
	}

	tx, err := i.db.Beginx()

	if err != nil {
		return err
	}

	defer tx.Rollback()

	if err := updateMovie(tx, movieID, details, credits); err != nil {
		return err
	}

	return tx.Commit()
}

// fetchStored fetches a movie in the database from TMDB by its IMDb ID,
// falling back to its TMDB ID when it has no IMDb ID.
func (i *Intake) fetchStored(movieID int) (tmdb.MovieDetailsResponse, tmdb.MovieCreditsResponse, error) {
	var stored struct {
		ImdbID string        `db:"imdb_id"`
		TmdbID sql.NullInt64 `db:"tmdb_id"`
	}

	err := i.db.Get(&stored, `SELECT imdb_id, tmdb_id FROM movie WHERE id = $1`, movieID)

	if errors.Is(err, sql.ErrNoRows) {
		return tmdb.MovieDetailsResponse{}, tmdb.MovieCreditsResponse{}, ErrMovieNotFound
	}

	if err != nil {
		return tmdb.MovieDetailsResponse{}, tmdb.MovieCreditsResponse{}, err
	}

	switch {
	case stored.ImdbID != "":
		return i.fetch(stored.ImdbID)
	case stored.TmdbID.Valid && stored.TmdbID.Int64 != 0:
		return i.fetch(strconv.FormatInt(stored.TmdbID.Int64, 10))
	default:
		return tmdb.MovieDetailsResponse{}, tmdb.MovieCreditsResponse{}, ErrMovieNotFound
	}
}

func updateMovie(tx *sqlx.Tx, movieID int, details tmdb.MovieDetailsResponse, credits tmdb.MovieCreditsResponse) error {
	_, err := tx.Exec(`
UPDATE
    movie
SET
    title = $2,
    runtime = $3,
    release_date = NULLIF ($4, '')::date,
    imdb_id = $5,
    overview = $6,
    poster = $7,
    tagline = $8,
    updated_at = NOW(),
    tmdb_id = $9
WHERE
    id = $1`,
		movieID,
		details.Title,
		details.Runtime,
		details.ReleaseDate,
		details.ImdbId,
		details.Overview,
		details.Poster,
		details.Tagline,
		details.TmdbId,
	)

	if err != nil {
		return err
	}

	if err := writeMetadata(tx, movieID, details, credits); err != nil {
		return err
	}

	slog.Info("Movie refreshed", "id", movieID, "title", details.Title)

	return nil
}

// pending is a movie resolved ahead of a write: either one already in the
// database, or one fetched from TMDB and not yet inserted. Fetching happens
// before the transaction opens, so no HTTP call holds a transaction.
type pending struct {
	id      int
	details tmdb.MovieDetailsResponse
	credits tmdb.MovieCreditsResponse
	// refresh marks a movie in the database whose details were fetched
	// again, to be overwritten by the write.
	refresh bool
}

// refetch fetches a movie already in the database from TMDB again, so the
// write refreshes it. A failed fetch is logged and leaves the movie as it is.
func (i *Intake) refetch(p pending) pending {
	if p.id == 0 {
		return p
	}

	details, credits, err := i.fetchStored(p.id)

	if err != nil {
		slog.Warn("Refresh skipped", "id", p.id, "error", err)
		return p
	}

	return pending{id: p.id, details: details, credits: credits, refresh: true}
}

// Lookup returns the ID of the movie in the database, or 0 when it isn't
// there. It never fetches from TMDB.
func (i *Intake) Lookup(ref MovieRef) (int, error) {
	var query string
	var arg any

	switch {
	case ref.id != 0:
		query, arg = `SELECT id FROM movie WHERE id = $1`, ref.id
	case strings.HasPrefix(ref.external, "tt"):
		query, arg = `SELECT id FROM movie WHERE imdb_id = $1`, ref.external
	case ref.external != "":
		query, arg = `SELECT id FROM movie WHERE tmdb_id = $1::int`, ref.external
	default:
		return 0, nil
	}

	var id int
	err := i.db.Get(&id, query, arg)

	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}

	return id, err
}

// LookupAll is Lookup for many movies in one query, so a long list costs one
// round trip to the database rather than one per movie. It returns their IDs
// in the order of refs, 0 for each one that isn't there.
func (i *Intake) LookupAll(refs []MovieRef) ([]int, error) {
	var ids, tmdbIDs []int64
	var imdbIDs []string
	// tmdbRefs holds the TMDB ID of each ref that has one, as a number,
	// since 007 and 7 are the same movie
	tmdbRefs := map[int]int64{}

	for n, ref := range refs {
		switch {
		case ref.id != 0:
			ids = append(ids, int64(ref.id))
		case strings.HasPrefix(ref.external, "tt"):
			imdbIDs = append(imdbIDs, ref.external)
		case ref.external != "":
			tmdbID, err := strconv.ParseInt(ref.external, 10, 32)

			if err != nil {
				return nil, fmt.Errorf("%q is neither an IMDb nor a TMDB ID", ref.external)
			}

			tmdbRefs[n] = tmdbID
			tmdbIDs = append(tmdbIDs, tmdbID)
		}
	}

	var rows []struct {
		ID     int            `db:"id"`
		ImdbID sql.NullString `db:"imdb_id"`
		TmdbID sql.NullInt64  `db:"tmdb_id"`
	}

	err := i.db.Select(&rows, `
SELECT
    id,
    imdb_id,
    tmdb_id
FROM
    movie
WHERE
    id = ANY ($1)
    OR imdb_id = ANY ($2)
    OR tmdb_id = ANY ($3)`, pq.Array(ids), pq.Array(imdbIDs), pq.Array(tmdbIDs))

	if err != nil {
		return nil, err
	}

	byID := map[int]bool{}
	byImdb := map[string]int{}
	byTmdb := map[int64]int{}

	for _, r := range rows {
		byID[r.ID] = true

		if r.ImdbID.Valid {
			byImdb[r.ImdbID.String] = r.ID
		}

		if r.TmdbID.Valid {
			byTmdb[r.TmdbID.Int64] = r.ID
		}
	}

	found := make([]int, len(refs))

	for n, ref := range refs {
		switch {
		case ref.id != 0:
			if byID[ref.id] {
				found[n] = ref.id
			}
		case strings.HasPrefix(ref.external, "tt"):
			found[n] = byImdb[ref.external]
		case ref.external != "":
			found[n] = byTmdb[tmdbRefs[n]]
		}
	}

	return found, nil
}

func (i *Intake) resolve(ref MovieRef) (pending, error) {
	id, err := i.Lookup(ref)

	if err != nil {
		return pending{}, err
	}

	if id != 0 {
		return pending{id: id}, nil
	}

	if ref.id != 0 || ref.external == "" {
		return pending{}, ErrMovieNotFound
	}

	details, credits, err := i.fetch(ref.external)

	if err != nil {
		return pending{}, err
	}

	return pending{details: details, credits: credits}, nil
}

func (i *Intake) fetch(id string) (tmdb.MovieDetailsResponse, tmdb.MovieCreditsResponse, error) {
	details, credits, err := i.source.Fetch(id)

	if errors.Is(err, tmdb.ErrNotFound) {
		return details, credits, ErrMovieNotFound
	}

	return details, credits, err
}

// write inserts a fetched movie, refreshes or keeps an existing one, and
// applies the options. It returns the movie's ID.
func (i *Intake) write(tx *sqlx.Tx, p pending, opts MovieOptions) (int, error) {
	id := p.id

	if p.refresh {
		if err := updateMovie(tx, id, p.details, p.credits); err != nil {
			return 0, err
		}
	}

	if id == 0 {
		var err error
		id, err = insertMovie(tx, p.details, p.credits, opts.WilhelmScream)

		if err != nil {
			return 0, err
		}
	}

	if opts.Series != nil {
		if err := addToSeries(tx, id, *opts.Series); err != nil {
			return 0, err
		}
	}

	return id, nil
}

func insertMovie(tx *sqlx.Tx, details tmdb.MovieDetailsResponse, credits tmdb.MovieCreditsResponse, wilhelm bool) (int, error) {
	var id int

	if details.ImdbId != "" {
		// A movie looked up by TMDB ID can already exist under its IMDb ID
		err := tx.Get(
			&id,
			`
INSERT INTO movie (title, runtime, release_date, imdb_id, overview, poster, tagline, tmdb_id, wilhelm)
    VALUES ($1, $2, NULLIF ($3, '')::date, $4, $5, $6, $7, $8, $9)
ON CONFLICT (imdb_id)
WHERE
    imdb_id <> ''
    DO UPDATE SET
        title = excluded.title,
        runtime = excluded.runtime,
        release_date = excluded.release_date,
        imdb_id = excluded.imdb_id,
        overview = excluded.overview,
        poster = excluded.poster,
        tagline = excluded.tagline,
        tmdb_id = excluded.tmdb_id
    RETURNING
        id
			`,
			details.Title,
			details.Runtime,
			details.ReleaseDate,
			details.ImdbId,
			details.Overview,
			details.Poster,
			details.Tagline,
			details.TmdbId,
			wilhelm,
		)

		if err != nil {
			return 0, fmt.Errorf("insert movie: %w", err)
		}
	} else {
		if details.TmdbId != 0 {
			err := tx.Get(&id, `SELECT id FROM movie WHERE tmdb_id = $1 ORDER BY id LIMIT 1`, details.TmdbId)

			if err == nil {
				if err := updateMovie(tx, id, details, credits); err != nil {
					return 0, err
				}

				return id, nil
			}

			if !errors.Is(err, sql.ErrNoRows) {
				return 0, fmt.Errorf("lookup movie by tmdb id: %w", err)
			}
		}

		err := tx.Get(
			&id,
			`
INSERT INTO movie (title, runtime, release_date, imdb_id, overview, poster, tagline, tmdb_id, wilhelm)
    VALUES ($1, $2, NULLIF ($3, '')::date, $4, $5, $6, $7, $8, $9)
RETURNING
    id
			`,
			details.Title,
			details.Runtime,
			details.ReleaseDate,
			details.ImdbId,
			details.Overview,
			details.Poster,
			details.Tagline,
			details.TmdbId,
			wilhelm,
		)

		if err != nil {
			return 0, fmt.Errorf("insert movie: %w", err)
		}
	}

	if err := writeMetadata(tx, id, details, credits); err != nil {
		return 0, err
	}

	slog.Info("Movie added", "id", id, "title", details.Title)

	return id, nil
}

// writeMetadata writes everything that comes with a movie from TMDB. Awards
// go last since they are matched against the movie's people.
func writeMetadata(tx *sqlx.Tx, id int, details tmdb.MovieDetailsResponse, credits tmdb.MovieCreditsResponse) error {
	if err := addLanguages(tx, id, details); err != nil {
		return err
	}

	if err := addGenres(tx, id, details); err != nil {
		return err
	}

	// Countries go before companies so a company from one of the movie's
	// countries gets its country on the first intake
	if err := addCountries(tx, id, details); err != nil {
		return err
	}

	if err := addProductionCompanies(tx, id, details); err != nil {
		return err
	}

	if err := addCast(tx, credits, id); err != nil {
		return err
	}

	return awards.Add(tx, details.ImdbId)
}

func addToSeries(tx *sqlx.Tx, movieID int, entry SeriesEntry) error {
	seriesID := entry.ID

	if seriesID == 0 {
		err := tx.Get(&seriesID, `
INSERT INTO series (name)
    VALUES ($1)
ON CONFLICT (name)
    DO UPDATE SET
        name = EXCLUDED.name
    RETURNING
        id`, entry.Name)

		if err != nil {
			return fmt.Errorf("insert series: %w", err)
		}
	}

	_, err := tx.Exec(`
INSERT INTO movie_series (movie_id, series_id, number_in_series)
    VALUES ($1, $2, $3)`, movieID, seriesID, entry.Number)

	if isUniqueViolation(err) {
		return ErrAlreadyInSeries
	}

	return err
}

func isUniqueViolation(err error) bool {
	var pqErr *pq.Error

	return errors.As(err, &pqErr) && pqErr.Code == "23505"
}

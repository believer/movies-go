package importer

import (
	"believer/movies/services/intake"
	"believer/movies/services/tmdb"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"
)

var (
	ErrImportRunning = errors.New("an import is already running")
	ErrNoWatches     = errors.New("no movies found in the file")
)

// Searcher finds a movie on TMDB by title, released in year unless it is
// zero. tmdb.Tmdb implements it.
type Searcher interface {
	SearchYear(query string, year int) (tmdb.SearchMovieResponse, error)
}

// Outcome is what importing an item did.
type Outcome string

const (
	OutcomeImported Outcome = "imported"
	// OutcomeExisting is an item the diary already has a Watch for
	OutcomeExisting Outcome = "existing"
	OutcomeNotFound Outcome = "not_found"
	OutcomeFailed   Outcome = "failed"
)

// Job is how far an import has come and what it has done.
type Job struct {
	ID        int
	Source    Source
	Total     int
	Processed int
	Imported  int
	Existing  int
	NotFound  int
	Failed    int
	Skipped   int
	Finished  bool
}

// Summary describes a finished Job in a sentence.
func (j Job) Summary() string {
	parts := []string{
		fmt.Sprintf("%s imported", watches(j.Imported)),
		fmt.Sprintf("%d already existed", j.Existing),
		fmt.Sprintf("%d not found", j.NotFound),
	}

	if j.Failed > 0 {
		parts = append(parts, fmt.Sprintf("%d failed (import the file again to retry them)", j.Failed))
	}

	if j.Skipped > 0 {
		parts = append(parts, fmt.Sprintf("%d skipped", j.Skipped))
	}

	return strings.Join(parts, ", ") + "."
}

func watches(n int) string {
	if n == 1 {
		return "1 watch"
	}

	return fmt.Sprintf("%d watches", n)
}

// Service imports diaries from export files, one Watch at a time so a large
// import doesn't hold up a request or a transaction.
type Service struct {
	db       *sqlx.DB
	intake   *intake.Intake
	searcher Searcher
	mu       sync.Mutex
}

func New(db *sqlx.DB, in *intake.Intake, searcher Searcher) *Service {
	return &Service{db: db, intake: in, searcher: searcher}
}

// Start parses an export and queues its Watches as a new Job. It refuses a
// second Job while the user has one unfinished.
func (s *Service) Start(userID string, source Source, data []byte) (Job, error) {
	parsed, err := Parse(source, data)

	if err != nil {
		return Job{}, err
	}

	if len(parsed.Items) == 0 {
		return Job{}, ErrNoWatches
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Beginx()

	if err != nil {
		return Job{}, err
	}

	defer tx.Rollback()

	var activeID int
	err = tx.Get(&activeID, `
SELECT j.id
FROM import_job j
WHERE j.user_id = $1
    AND EXISTS (
        SELECT 1
        FROM import_item i
        WHERE i.job_id = j.id
            AND i.outcome IS NULL)
ORDER BY j.id DESC
LIMIT 1`, userID)

	if err == nil {
		return Job{}, ErrImportRunning
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return Job{}, err
	}

	var jobID int
	err = tx.Get(&jobID, `
INSERT INTO import_job (user_id, source, skipped)
VALUES ($1, $2, $3)
RETURNING id`, userID, string(source), parsed.Skipped)

	if err != nil {
		return Job{}, err
	}

	stmt, err := tx.Preparex(`
INSERT INTO import_item (job_id, position, title, year, imdb_id, watched_on, approximate_date, rating, review)
VALUES ($1, $2, $3, $4, $5, $6::date, $7, $8, $9)`)

	if err != nil {
		return Job{}, err
	}

	defer stmt.Close()

	for position, item := range parsed.Items {
		_, err = stmt.Exec(
			jobID,
			position,
			item.Title,
			nullableInt(item.Year),
			nullableString(item.ImdbID),
			item.WatchedOn.Format("2006-01-02"),
			item.ApproximateDate,
			nullableInt(item.Rating),
			nullableString(item.Review),
		)

		if err != nil {
			return Job{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return Job{}, err
	}

	return s.job(userID, jobID)
}

// storedItem is an Item as Start queued it.
type storedItem struct {
	ID              int            `db:"id"`
	Title           string         `db:"title"`
	Year            sql.NullInt64  `db:"year"`
	ImdbID          sql.NullString `db:"imdb_id"`
	WatchedOn       time.Time      `db:"watched_on"`
	ApproximateDate bool           `db:"approximate_date"`
	Rating          sql.NullInt64  `db:"rating"`
	Review          sql.NullString `db:"review"`
}

// Step logs the next Watch of a Job and returns the Job's progress. It does
// nothing to a finished Job. loc is the user's time zone, which the Watch's
// date is in.
func (s *Service) Step(userID string, jobID int, loc *time.Location) (Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	job, err := s.job(userID, jobID)

	if err != nil {
		return Job{}, err
	}

	if job.Finished {
		return job, nil
	}

	var item storedItem

	err = s.db.Get(&item, `
SELECT id, title, year, imdb_id, watched_on, approximate_date, rating, review
FROM import_item
WHERE job_id = $1
    AND outcome IS NULL
ORDER BY position, id
LIMIT 1`, jobID)

	if errors.Is(err, sql.ErrNoRows) {
		return job, nil
	}

	if err != nil {
		return Job{}, err
	}

	outcome := s.importItem(userID, item, loc)

	if _, err := s.db.Exec(`UPDATE import_item SET outcome = $1 WHERE id = $2`, string(outcome), item.ID); err != nil {
		return Job{}, err
	}

	return s.job(userID, jobID)
}

func (s *Service) importItem(userID string, item storedItem, loc *time.Location) Outcome {
	ref, outcome := s.movieRef(item)

	if outcome != "" {
		return outcome
	}

	// A movie already in the database can have this Watch from an earlier
	// import, or one logged by hand, which re-importing skips
	movieID, err := s.intake.Lookup(ref)

	if err != nil {
		slog.Error("Import lookup failed", "item", item.ID, "error", err)
		return OutcomeFailed
	}

	watch := intake.Watch{WatchedAt: watchTime(item.WatchedOn, loc), ApproximateDate: item.ApproximateDate}

	if item.Rating.Valid {
		watch.Rating = int(item.Rating.Int64)
	}

	if movieID != 0 {
		exists, err := s.watched(userID, movieID, item, loc)

		if err != nil {
			slog.Error("Import watch check failed", "item", item.ID, "error", err)
			return OutcomeFailed
		}

		if exists {
			return OutcomeExisting
		}

		// A rewatch with the Rating the user already gave the movie isn't a
		// new Rating
		var latest int
		err = s.db.Get(&latest, `
SELECT coalesce((
    SELECT rating
    FROM latest_rating
    WHERE user_id = $1
        AND movie_id = $2), 0)`, userID, movieID)

		if err != nil {
			slog.Error("Import rating check failed", "item", item.ID, "error", err)
			return OutcomeFailed
		}

		if latest == watch.Rating {
			watch.Rating = 0
		}
	}

	if item.Review.Valid && strings.TrimSpace(item.Review.String) != "" {
		watch.Review = &intake.Review{Content: item.Review.String, Private: true}
	}

	_, err = s.intake.LogImportedWatch(userID, ref, intake.MovieOptions{}, watch)

	switch {
	case errors.Is(err, intake.ErrMovieNotFound):
		return OutcomeNotFound
	case err != nil:
		slog.Error("Import watch failed", "item", item.ID, "error", err)
		return OutcomeFailed
	}

	return OutcomeImported
}

// watched reports whether the user's diary has the item's Watch: one on the
// same day in loc, or any Watch of the movie when the item's date is
// approximate.
func (s *Service) watched(userID string, movieID int, item storedItem, loc *time.Location) (bool, error) {
	var exists bool

	if item.ApproximateDate {
		err := s.db.Get(&exists, `
SELECT EXISTS (
    SELECT 1
    FROM watched_movie
    WHERE user_id = $1
        AND movie_id = $2)`, userID, movieID)

		return exists, err
	}

	// seen.date holds UTC
	err := s.db.Get(&exists, `
SELECT EXISTS (
    SELECT 1
    FROM seen
    WHERE user_id = $1
        AND movie_id = $2
        AND (date AT TIME ZONE 'UTC' AT TIME ZONE $4)::date = $3::date)`,
		userID, movieID, item.WatchedOn.Format("2006-01-02"), loc.String())

	return exists, err
}

// movieRef finds the movie an item names: its IMDb ID when the export has
// one, otherwise the TMDB search result for its title and year.
func (s *Service) movieRef(item storedItem) (intake.MovieRef, Outcome) {
	if imdbID := strings.TrimSpace(item.ImdbID.String); imdbID != "" {
		return intake.ByExternalID(imdbID), ""
	}

	year := int(item.Year.Int64)
	result, err := s.searcher.SearchYear(strings.TrimSpace(item.Title), year)

	if err != nil {
		slog.Error("Import search failed", "item", item.ID, "title", item.Title, "error", err)
		return intake.MovieRef{}, OutcomeFailed
	}

	match, ok := pickSearchResult(result.Results, item.Title, year)

	if !ok {
		return intake.MovieRef{}, OutcomeNotFound
	}

	return intake.ByExternalID(strconv.Itoa(match.Id)), ""
}

// pickSearchResult picks the search result that is the movie with this
// title and year. Without a year only the title can match. Release years
// one apart still match, as a film's year can differ between sites.
func pickSearchResult(results []tmdb.SearchResult, title string, year int) (tmdb.SearchResult, bool) {
	wantedTitle := strings.ToLower(strings.TrimSpace(title))

	var (
		exact, sameTitle, nearYear          tmdb.SearchResult
		hasExact, hasSameTitle, hasNearYear bool
	)

	for _, result := range results {
		released := releaseYear(result.ReleaseDate)

		if result.Id == 0 || (year != 0 && abs(released-year) > 1) {
			continue
		}

		titled := strings.ToLower(strings.TrimSpace(result.Title)) == wantedTitle

		switch {
		case titled && released == year && !hasExact:
			exact, hasExact = result, true
		case titled && !hasSameTitle:
			sameTitle, hasSameTitle = result, true
		case !titled && year != 0 && !hasNearYear:
			nearYear, hasNearYear = result, true
		}
	}

	switch {
	case hasExact:
		return exact, true
	case hasSameTitle:
		return sameTitle, true
	case hasNearYear:
		return nearYear, true
	default:
		return tmdb.SearchResult{}, false
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}

	return n
}

func releaseYear(date string) int {
	if len(date) < 4 {
		return 0
	}

	year, err := strconv.Atoi(date[:4])

	if err != nil {
		return 0
	}

	return year
}

// watchTime puts an imported date at noon in the user's time zone, so the
// Watch shows on the date the export named.
func watchTime(date time.Time, loc *time.Location) time.Time {
	y, m, d := date.Date()

	return time.Date(y, m, d, 12, 0, 0, 0, loc)
}

// Latest returns the user's newest import job, or nil when they have none.
func (s *Service) Latest(userID string) (*Job, error) {
	var jobID int

	err := s.db.Get(&jobID, `
SELECT id
FROM import_job
WHERE user_id = $1
ORDER BY id DESC
LIMIT 1`, userID)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	job, err := s.job(userID, jobID)

	if err != nil {
		return nil, err
	}

	return &job, nil
}

func (s *Service) job(userID string, jobID int) (Job, error) {
	var row struct {
		ID        int    `db:"id"`
		Source    string `db:"source"`
		Skipped   int    `db:"skipped"`
		Total     int    `db:"total"`
		Processed int    `db:"processed"`
		Imported  int    `db:"imported"`
		Existing  int    `db:"existing"`
		NotFound  int    `db:"not_found"`
		Failed    int    `db:"failed"`
	}

	err := s.db.Get(&row, `
SELECT
    j.id,
    j.source,
    j.skipped,
    count(i.id) AS total,
    count(i.outcome) AS processed,
    count(*) FILTER (WHERE i.outcome = 'imported') AS imported,
    count(*) FILTER (WHERE i.outcome = 'existing') AS existing,
    count(*) FILTER (WHERE i.outcome = 'not_found') AS not_found,
    count(*) FILTER (WHERE i.outcome = 'failed') AS failed
FROM import_job j
    LEFT JOIN import_item i ON i.job_id = j.id
WHERE j.id = $1
    AND j.user_id = $2
GROUP BY j.id`, jobID, userID)

	if err != nil {
		return Job{}, err
	}

	return Job{
		ID:        row.ID,
		Source:    Source(row.Source),
		Total:     row.Total,
		Processed: row.Processed,
		Imported:  row.Imported,
		Existing:  row.Existing,
		NotFound:  row.NotFound,
		Failed:    row.Failed,
		Skipped:   row.Skipped,
		Finished:  row.Processed >= row.Total,
	}, nil
}

func nullableInt(value int) any {
	if value == 0 {
		return nil
	}

	return value
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}

	return value
}

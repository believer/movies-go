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

// Searcher finds a movie on TMDB by title and year. tmdb.Tmdb implements it.
type Searcher interface {
	Search(query string) (tmdb.SearchMovieResponse, error)
}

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
		parts = append(parts, fmt.Sprintf("%d failed", j.Failed))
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
INSERT INTO import_item (job_id, position, title, year, imdb_id, watched_on, rating, review)
VALUES ($1, $2, $3, $4, $5, $6::date, $7, $8)`)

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

// Step logs the next Watch of a Job and returns the Job's progress. It does
// nothing to a finished Job.
func (s *Service) Step(userID string, jobID int) (Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	job, err := s.job(userID, jobID)

	if err != nil {
		return Job{}, err
	}

	if job.Finished {
		return job, nil
	}

	var item struct {
		ID        int            `db:"id"`
		Title     string         `db:"title"`
		Year      sql.NullInt64  `db:"year"`
		ImdbID    sql.NullString `db:"imdb_id"`
		WatchedOn time.Time      `db:"watched_on"`
		Rating    sql.NullInt64  `db:"rating"`
		Review    sql.NullString `db:"review"`
	}

	err = s.db.Get(&item, `
SELECT id, title, year, imdb_id, watched_on, rating, review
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

	outcome := s.importItem(userID, item.ID, item.Title, item.Year, item.ImdbID, item.WatchedOn, item.Rating, item.Review)

	if _, err := s.db.Exec(`UPDATE import_item SET outcome = $1 WHERE id = $2`, outcome, item.ID); err != nil {
		return Job{}, err
	}

	return s.job(userID, jobID)
}

func (s *Service) importItem(userID string, itemID int, title string, year sql.NullInt64, imdbID sql.NullString, watchedOn time.Time, rating sql.NullInt64, review sql.NullString) string {
	ref, outcome := s.movieRef(itemID, title, year, imdbID)

	if outcome != "" {
		return outcome
	}

	// A movie already in the database can have a Watch on this day from an
	// earlier import, or one logged by hand, which re-importing skips
	movieID, err := s.intake.Lookup(ref)

	if err != nil {
		slog.Error("Import lookup failed", "item", itemID, "error", err)
		return "failed"
	}

	if movieID != 0 {
		var exists bool
		err := s.db.Get(&exists, `
SELECT EXISTS (
    SELECT 1
    FROM seen
    WHERE user_id = $1
        AND movie_id = $2
        AND date::date = $3::date)`, userID, movieID, watchedOn.Format("2006-01-02"))

		if err != nil {
			slog.Error("Import watch check failed", "item", itemID, "error", err)
			return "failed"
		}

		if exists {
			return "existing"
		}
	}

	watch := intake.Watch{WatchedAt: watchTime(watchedOn)}

	if rating.Valid {
		watch.Rating = int(rating.Int64)
	}

	if review.Valid && strings.TrimSpace(review.String) != "" {
		watch.Review = &intake.Review{Content: review.String}
	}

	_, err = s.intake.LogImportedWatch(userID, ref, intake.MovieOptions{}, watch)

	switch {
	case errors.Is(err, intake.ErrMovieNotFound):
		return "not_found"
	case err != nil:
		slog.Error("Import watch failed", "item", itemID, "error", err)
		return "failed"
	}

	return "imported"
}

// movieRef finds the movie an item names: its IMDb ID when the export has
// one, otherwise the best TMDB search result for its title and year.
func (s *Service) movieRef(itemID int, title string, year sql.NullInt64, imdbID sql.NullString) (intake.MovieRef, string) {
	if imdbID.Valid && strings.TrimSpace(imdbID.String) != "" {
		return intake.ByExternalID(strings.TrimSpace(imdbID.String)), ""
	}

	if s.searcher == nil {
		return intake.MovieRef{}, "failed"
	}

	result, err := s.searcher.Search(strings.TrimSpace(title))

	if err != nil {
		slog.Error("Import search failed", "item", itemID, "title", title, "error", err)
		return intake.MovieRef{}, "failed"
	}

	wantedYear := 0
	if year.Valid {
		wantedYear = int(year.Int64)
	}

	match, ok := pickSearchResult(result.Results, title, wantedYear)

	if !ok {
		return intake.MovieRef{}, "not_found"
	}

	return intake.ByExternalID(strconv.Itoa(match.Id)), ""
}

func pickSearchResult(results []tmdb.SearchResult, title string, year int) (tmdb.SearchResult, bool) {
	wantedTitle := strings.ToLower(strings.TrimSpace(title))

	var (
		first, exact, sameYear tmdb.SearchResult
		hasFirst, hasExact     bool
		hasYear                bool
	)

	for _, result := range results {
		if result.Id == 0 {
			continue
		}

		if !hasFirst {
			first, hasFirst = result, true
		}

		if strings.ToLower(strings.TrimSpace(result.Title)) == wantedTitle {
			if !hasExact {
				exact, hasExact = result, true
			}

			if year != 0 && releaseYear(result.ReleaseDate) == year {
				return result, true
			}
		}

		if year != 0 && releaseYear(result.ReleaseDate) == year && !hasYear {
			sameYear, hasYear = result, true
		}
	}

	switch {
	case hasExact:
		return exact, true
	case hasYear:
		return sameYear, true
	case hasFirst:
		return first, true
	default:
		return tmdb.SearchResult{}, false
	}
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

// watchTime puts an imported date at noon UTC, so viewers in any time zone
// mostly see the date the export named.
func watchTime(date time.Time) time.Time {
	y, m, d := date.Date()

	return time.Date(y, m, d, 12, 0, 0, 0, time.UTC)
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

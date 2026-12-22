package intake

import (
	"believer/movies/db"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/jmoiron/sqlx"
)

// ErrAlreadyWatchlisted is returned when the movie is already on the user's
// watchlist.
var ErrAlreadyWatchlisted = errors.New("movie already on watchlist")

// Watch is one viewing of a movie. See Watch in GLOSSARY.md.
type Watch struct {
	WatchedAt time.Time
	// ApproximateDate is set when WatchedAt is a stand-in, such as the day
	// the movie was rated.
	ApproximateDate bool
	// Friends are the IDs of the user's Friends the movie was watched with.
	// Other users' Friends are skipped.
	Friends []string
	// NewFriends are the names of more Friends it was watched with. A name
	// the user has no Friend for adds one.
	NewFriends []string
	// Rating is skipped when zero.
	Rating int
	// Review is skipped when nil. It replaces the user's Review of the
	// movie, as the newer opinion.
	Review *Review
	// SuggestionID is the Suggested Watch the user logs this from, which
	// it answers. Zero, or another user's, answers none.
	SuggestionID int
}

type Review struct {
	Content string
	Private bool
}

// LogWatch records that the user watched the movie, adding the movie first
// or refreshing it from TMDB, and returns the movie's ID. A failed refresh
// doesn't stop the watch. The movie leaves the user's watchlist and now
// playing. Everything is written in one transaction.
func (i *Intake) LogWatch(userID string, ref MovieRef, opts MovieOptions, w Watch) (int, error) {
	return i.logWatch(userID, ref, opts, w, true)
}

// LogImportedWatch is LogWatch for a Watch brought in from another diary.
// It doesn't refresh a movie already in the database from TMDB, so a large
// import doesn't fetch every existing movie again.
func (i *Intake) LogImportedWatch(userID string, ref MovieRef, opts MovieOptions, w Watch) (int, error) {
	return i.logWatch(userID, ref, opts, w, false)
}

func (i *Intake) logWatch(userID string, ref MovieRef, opts MovieOptions, w Watch, refresh bool) (int, error) {
	p, err := i.resolve(ref)

	if err != nil {
		return 0, err
	}

	if refresh {
		p = i.refetch(p)
	}

	tx, err := i.db.Beginx()

	if err != nil {
		return 0, err
	}

	defer tx.Rollback()

	movieID, err := i.write(tx, p, opts)

	if err != nil {
		return 0, err
	}

	if err := insertWatch(tx, userID, movieID, w); err != nil {
		return 0, err
	}

	_, err = tx.Exec(`DELETE FROM watchlist WHERE user_id = $1 AND movie_id = $2`, userID, movieID)

	if err != nil {
		return 0, fmt.Errorf("delete watchlist: %w", err)
	}

	_, err = tx.Exec(`DELETE FROM now_playing WHERE user_id = $1 AND movie_id = $2`, userID, movieID)

	if err != nil {
		return 0, fmt.Errorf("delete now playing: %w", err)
	}

	if w.Rating != 0 {
		_, err = tx.Exec(`INSERT INTO rating (user_id, movie_id, rating)
    VALUES ($1, $2, $3)`, userID, movieID, w.Rating)

		if err != nil {
			return 0, fmt.Errorf("insert rating: %w", err)
		}
	}

	if w.SuggestionID != 0 {
		_, err = tx.Exec(`
UPDATE
    watch_suggestion
SET
    answered_at = now()
WHERE
    id = $1
    AND user_id = $2`, w.SuggestionID, userID)

		if err != nil {
			return 0, fmt.Errorf("answer suggestion: %w", err)
		}
	}

	if w.Review != nil && w.Review.Content != "" {
		_, err = tx.Exec(`
INSERT INTO review (content, private, user_id, movie_id)
    VALUES ($1, $2, $3, $4)
ON CONFLICT (movie_id, user_id)
    DO UPDATE SET
        content = EXCLUDED.content,
        private = EXCLUDED.private`, w.Review.Content, w.Review.Private, userID, movieID)

		if err != nil {
			return 0, fmt.Errorf("insert review: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}

	slog.Info("Watch logged", "movie", movieID, "user", userID)

	return movieID, nil
}

// AddToWatchlist puts the movie on the user's watchlist, adding the movie
// first if needed, and returns the movie's ID.
func (i *Intake) AddToWatchlist(userID string, ref MovieRef, opts MovieOptions) (int, error) {
	p, err := i.resolve(ref)

	if err != nil {
		return 0, err
	}

	tx, err := i.db.Beginx()

	if err != nil {
		return 0, err
	}

	defer tx.Rollback()

	movieID, err := i.write(tx, p, opts)

	if err != nil {
		return 0, err
	}

	_, err = tx.Exec(`INSERT INTO watchlist (user_id, movie_id)
    VALUES ($1, $2)`, userID, movieID)

	if isUniqueViolation(err) {
		return 0, ErrAlreadyWatchlisted
	}

	if err != nil {
		return 0, fmt.Errorf("insert watchlist: %w", err)
	}

	return movieID, tx.Commit()
}

func insertWatch(tx *sqlx.Tx, userID string, movieID int, w Watch) error {
	var seenID int

	// seen.date holds UTC. Postgres would drop another zone's offset.
	err := tx.Get(&seenID, `
INSERT INTO seen (user_id, movie_id, date, approximate_date)
    VALUES ($1, $2, $3, $4)
RETURNING
    id`, userID, movieID, w.WatchedAt.UTC(), w.ApproximateDate)

	if err != nil {
		return fmt.Errorf("insert watch: %w", err)
	}

	return db.AddWatchFriends(tx, strconv.Itoa(seenID), userID, w.Friends, w.NewFriends)
}

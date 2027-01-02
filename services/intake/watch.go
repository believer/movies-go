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
	// Location is the name of where the Watch happened. A name the user has
	// no Location for adds one. Empty leaves it unset.
	Location string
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
	movieID, err := i.withMovie(ref, opts, refresh, func(tx *sqlx.Tx, movieID int) error {
		if err := insertWatch(tx, userID, movieID, w); err != nil {
			return err
		}

		if _, err := tx.Exec(`DELETE FROM watchlist WHERE user_id = $1 AND movie_id = $2`, userID, movieID); err != nil {
			return fmt.Errorf("delete watchlist: %w", err)
		}

		if _, err := tx.Exec(`DELETE FROM now_playing WHERE user_id = $1 AND movie_id = $2`, userID, movieID); err != nil {
			return fmt.Errorf("delete now playing: %w", err)
		}

		if w.Rating != 0 {
			if _, err := tx.Exec(`INSERT INTO rating (user_id, movie_id, rating)
    VALUES ($1, $2, $3)`, userID, movieID, w.Rating); err != nil {
				return fmt.Errorf("insert rating: %w", err)
			}
		}

		if w.SuggestionID != 0 {
			if _, err := tx.Exec(`
UPDATE
    watch_suggestion
SET
    answered_at = now()
WHERE
    id = $1
    AND user_id = $2`, w.SuggestionID, userID); err != nil {
				return fmt.Errorf("answer suggestion: %w", err)
			}
		}

		if w.Review != nil && w.Review.Content != "" {
			if _, err := tx.Exec(`
INSERT INTO review (content, private, user_id, movie_id)
    VALUES ($1, $2, $3, $4)
ON CONFLICT (movie_id, user_id)
    DO UPDATE SET
        content = EXCLUDED.content,
        private = EXCLUDED.private`, w.Review.Content, w.Review.Private, userID, movieID); err != nil {
				return fmt.Errorf("insert review: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return 0, err
	}

	slog.Info("Watch logged", "movie", movieID, "user", userID)

	return movieID, nil
}

// AddToWatchlist puts the movie on the user's watchlist, adding the movie
// first if needed, and returns the movie's ID.
func (i *Intake) AddToWatchlist(userID string, ref MovieRef, opts MovieOptions) (int, error) {
	return i.withMovie(ref, opts, false, func(tx *sqlx.Tx, movieID int) error {
		_, err := tx.Exec(`INSERT INTO watchlist (user_id, movie_id)
    VALUES ($1, $2)`, userID, movieID)
		if isUniqueViolation(err) {
			return ErrAlreadyWatchlisted
		}
		if err != nil {
			return fmt.Errorf("insert watchlist: %w", err)
		}
		return nil
	})
}

func insertWatch(tx *sqlx.Tx, userID string, movieID int, w Watch) error {
	locationID, err := db.ResolveLocationID(tx, userID, w.Location)
	if err != nil {
		return fmt.Errorf("resolve location: %w", err)
	}

	var seenID int

	// seen.date holds UTC. Postgres would drop another zone's offset.
	err = tx.Get(&seenID, `
INSERT INTO seen (user_id, movie_id, date, approximate_date, location_id)
    VALUES ($1, $2, $3, $4, $5)
RETURNING
    id`, userID, movieID, w.WatchedAt.UTC(), w.ApproximateDate, locationID)

	if err != nil {
		return fmt.Errorf("insert watch: %w", err)
	}

	return db.AddWatchFriends(tx, strconv.Itoa(seenID), userID, w.Friends, w.NewFriends)
}

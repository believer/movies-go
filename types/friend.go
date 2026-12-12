package types

import (
	"believer/movies/slug"
	"database/sql"
	"strconv"
	"time"
)

// Friend is someone a user watches movies with. See Friend in GLOSSARY.md.
type Friend struct {
	ID   int    `db:"id"`
	Name string `db:"name"`
	// Watches is how many of the user's Watches list the Friend
	Watches int `db:"watches"`
	// Username is the account the Friend is linked to, or that the user
	// asked to link them to. Empty when neither.
	Username string `db:"username"`
	// Linked is whether that account accepted
	Linked bool `db:"linked"`
}

// LinkRequest is another user asking to link one of their Friends to the
// user's account.
type LinkRequest struct {
	// FriendID is the asking user's Friend
	FriendID int `db:"friend_id"`
	// Name and Username are the asking user's
	Name     string `db:"name"`
	Username string `db:"username"`
}

// Profile is what a user sees of a linked Friend. See Profile in
// GLOSSARY.md.
type Profile struct {
	FriendID int    `db:"friend_id"`
	Name     string `db:"name"`
	Username string `db:"username"`
	// WatchedTogether counts the user's Watches with the Friend, and
	// LastTogether is the latest one's date
	WatchedTogether int          `db:"watched_together"`
	LastTogether    sql.NullTime `db:"last_together"`
	// Movies and MoviesThisYear are the Friend's own, each counted once
	Movies         int     `db:"movies"`
	MoviesThisYear int     `db:"movies_this_year"`
	AverageRating  float64 `db:"average_rating"`
}

// LinkTo is the Friend's Profile, for a linked Friend.
func (f Friend) LinkTo() string {
	return slug.URL("friend", f.Name, strconv.Itoa(f.ID))
}

// WatchFriend is a Friend on a Watch. ID is set for a Friend linked both
// ways, to link to their Profile.
type WatchFriend struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

func (f WatchFriend) LinkTo() string {
	return slug.URL("friend", f.Name, strconv.Itoa(f.ID))
}

type WatchFriends []WatchFriend

func (w *WatchFriends) Scan(v any) error {
	return scanJSON(v, w)
}

// WatchSuggestion is a Watch a linked Friend logged with the user. See
// Suggested Watch in GLOSSARY.md.
type WatchSuggestion struct {
	ID        int       `db:"id"`
	MovieID   int       `db:"movie_id"`
	Title     string    `db:"title"`
	ImdbID    string    `db:"imdb_id"`
	WatchedAt time.Time `db:"watched_at"`
	// FriendID and FriendName are the user's Friend who logged it
	FriendID   int    `db:"friend_id"`
	FriendName string `db:"friend_name"`
	// LoggedAt is the user's own latest Watch of the movie, which is more
	// than 24 hours from this one. Null when they have none.
	LoggedAt sql.NullTime `db:"logged_at"`
}

func (s WatchSuggestion) Movie() Movie {
	return Movie{ID: s.MovieID, Title: s.Title}
}

package db

import "github.com/jmoiron/sqlx"

// WatchYearsQuerier is embedded in the Queriers of pages with a year picker,
// which offers the years from the user's first exact Watch on.
type WatchYearsQuerier interface {
	FirstWatchYear(userID string) (int, error)
}

// WatchYears is embedded in the repositories of pages with a year picker.
type WatchYears struct {
	db *sqlx.DB
}

func NewWatchYears(db *sqlx.DB) WatchYears {
	return WatchYears{db}
}

// FirstWatchYear returns the year of the user's earliest Watch with an exact
// date, or 0 without one.
func (w WatchYears) FirstWatchYear(userID string) (int, error) {
	var year int
	err := w.db.Get(&year, `
SELECT
    coalesce(EXTRACT(YEAR FROM min(date))::int, 0)
FROM
    seen
WHERE
    user_id = $1
    -- A stand-in date isn't the year it was watched
    AND NOT approximate_date
	`, userID)
	return year, err
}

package format

import "time"

// Date formats t as a date, e.g. January 2, 2006. It shows t in t's own
// location: convert a moment, such as a Watch, with timezone.In first. A
// calendar date, such as a release date, has no time zone to convert.
func Date(t time.Time) string {
	return t.Format("January 2, 2006")
}

// ISODate formats t as an ISO 8601 date, e.g. 2006-01-02, for lists where
// dates line up. Like Date, it shows t in t's own location.
func ISODate(t time.Time) string {
	return t.Format(time.DateOnly)
}

// DateTime formats t as a date, time and weekday, e.g. 2006-01-02 15:04
// (Monday), for a tooltip on a date. Like Date, it shows t in t's own
// location.
func DateTime(t time.Time) string {
	return t.Format("2006-01-02 15:04 (Monday)")
}

// WatchTime is DateTime for a Watch's tooltip. An Approximate Watch's time
// is made up, so it says the date is approximate instead.
func WatchTime(t time.Time, approximate bool) string {
	if approximate {
		return "Approximate date"
	}

	return DateTime(t)
}

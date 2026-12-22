package handlers

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	imdbPattern = regexp.MustCompile(`^tt\d{7,}$`)
	tmdbPattern = regexp.MustCompile(`^\d+$`)
)

// errUnusableID is what a form says when ParseID rejects its ID. ParseID's own
// errors can quote the input, so they stay out of the response.
const errUnusableID = "Enter an IMDb or TMDB ID"

// ParseID returns the IMDb ID (tt0111161) or TMDB ID (27205) in s, which can
// be the ID itself or a URL ending in it.
func ParseID(s string) (string, error) {
	if s == "" {
		return "", fmt.Errorf("empty ID")
	}

	parsedUrl, err := url.Parse(s)

	if err != nil {
		return "", err
	}

	id := strings.ToLower(strings.TrimRight(path.Base(parsedUrl.Path), "/"))

	if id == "" {
		return "", fmt.Errorf("empty ID")
	}

	if imdbPattern.MatchString(id) || tmdbPattern.MatchString(id) {
		return id, nil
	}

	return "", fmt.Errorf("invalid ID format: %s", id)
}

// errRatingRange is ParseRating's error for anything but a whole number from
// 1 to 10
var errRatingRange = errors.New("rating isn't 1 to 10")

// ParseRating parses a Rating from a form: a whole number from 1 to 10.
func ParseRating(s string) (int, error) {
	rating, err := strconv.Atoi(s)

	if err != nil || rating < 1 || rating > 10 {
		return 0, errRatingRange
	}

	return rating, nil
}

// AvailableYears returns the years a year picker offers, from now's back to
// first, the year of the user's first exact Watch. Without one, or with one
// dated after now, it's now's year alone.
func AvailableYears(now time.Time, first int) []string {
	endYear := now.Year()

	if first > 0 && first < endYear {
		endYear = first
	}

	years := make([]string, 0)

	for year := now.Year(); year >= endYear; year-- {
		y := strconv.Itoa(year)
		years = append(years, y)
	}

	return years
}

// ParseFriendNames parses the new_friends form value: names separated by
// commas. It drops blank names and names given before in another case.
func ParseFriendNames(value string) []string {
	var names []string
	seen := map[string]bool{}

	for _, name := range strings.Split(value, ",") {
		name = strings.TrimSpace(name)
		key := strings.ToLower(name)

		if name == "" || seen[key] {
			continue
		}

		seen[key] = true
		names = append(names, name)
	}

	return names
}

// ParseWatchedAt parses the watched_at form value in the form's time zone,
// either a date and time ("2006-01-02T15:04") or a date. A date gets the
// time of day from now in that zone, and anything else falls back to now.
func ParseWatchedAt(value string, zone *time.Location, now time.Time) time.Time {
	if t, err := time.ParseInLocation("2006-01-02T15:04", value, zone); err == nil {
		return t
	}

	if d, err := time.ParseInLocation("2006-01-02", value, zone); err == nil {
		now := now.In(zone)

		return time.Date(d.Year(), d.Month(), d.Day(), now.Hour(), now.Minute(), now.Second(), 0, zone)
	}

	return now
}

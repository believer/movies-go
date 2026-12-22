package handlers

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestParseID(t *testing.T) {
	tests := []struct {
		url  string
		want string
		err  error
	}{
		{"https://www.imdb.com/title/tt0111161/", "tt0111161", nil},
		{"https://www.imdb.com/title/tt0068646", "tt0068646", nil},
		{"https://www.imdb.com/title/tt0339230/?ref_=ext_shr_lnk", "tt0339230", nil},
		{"https://www.imdb.com/", "", fmt.Errorf("empty ID")},
		{"TT0111161", "tt0111161", nil},
		{"321405", "321405", nil},
		{"", "", fmt.Errorf("empty ID")},
		{"not_a_url", "", fmt.Errorf("invalid ID format: not_a_url")},
	}
	for _, tc := range tests {
		t.Run(tc.url, func(t *testing.T) {
			got, err := ParseID(tc.url)
			assert.Equal(t, tc.want, got)
			if tc.err != nil {
				assert.EqualError(t, err, tc.err.Error())
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestParseRating(t *testing.T) {
	for _, s := range []string{"1", "7", "10"} {
		got, err := ParseRating(s)
		assert.NoError(t, err, s)
		assert.Equal(t, s, fmt.Sprint(got))
	}

	for _, s := range []string{"", "0", "11", "-3", "abc", "7.5", "40000", "99999999999999999999"} {
		_, err := ParseRating(s)
		assert.ErrorIs(t, err, errRatingRange, s)
	}
}

func TestAvailableYears(t *testing.T) {
	fixedTime := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	t.Run("runs from this year back to the first Watch's", func(t *testing.T) {
		assert.Equal(t, []string{"2024", "2023", "2022", "2021"}, AvailableYears(fixedTime, 2021))
	})

	t.Run("goes before 2012", func(t *testing.T) {
		got := AvailableYears(fixedTime, 2009)

		assert.Len(t, got, 16)
		assert.Equal(t, "2009", got[len(got)-1])
	})

	t.Run("is this year alone without a Watch, or with one dated later", func(t *testing.T) {
		assert.Equal(t, []string{"2024"}, AvailableYears(fixedTime, 0))
		assert.Equal(t, []string{"2024"}, AvailableYears(fixedTime, 2025))
	})
}

func TestParseWatchedAt(t *testing.T) {
	stockholm, err := time.LoadLocation("Europe/Stockholm")
	assert.NoError(t, err)
	newYork, err := time.LoadLocation("America/New_York")
	assert.NoError(t, err)

	// Already October 26 in Stockholm
	now := time.Date(2026, 10, 25, 23, 30, 15, 0, time.UTC)

	tests := []struct {
		name  string
		value string
		zone  *time.Location
		want  time.Time
	}{
		// Summer time, UTC+2
		{"summer", "2018-06-01T22:00", stockholm, time.Date(2018, 6, 1, 20, 0, 0, 0, time.UTC)},
		// Winter time, UTC+1
		{"winter", "2019-01-15T21:00", stockholm, time.Date(2019, 1, 15, 20, 0, 0, 0, time.UTC)},
		{"another zone", "2018-06-01T20:00", newYork, time.Date(2018, 6, 2, 0, 0, 0, 0, time.UTC)},
		// The time of day is now's in the zone, 00:30 summer time
		{"date", "2026-10-20", stockholm, time.Date(2026, 10, 19, 22, 30, 15, 0, time.UTC)},
		{"empty", "", stockholm, now},
		{"not a date", "yesterday", stockholm, now},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseWatchedAt(tc.value, tc.zone, now)

			assert.True(t, tc.want.Equal(got), "want %s, got %s", tc.want, got.UTC())
		})
	}
}

func TestParseFriendNames(t *testing.T) {
	tests := []struct {
		value string
		want  []string
	}{
		{"", nil},
		{" , ", nil},
		{"Robin", []string{"Robin"}},
		// The first spelling of a name wins
		{" Robin ,Alex,, robin", []string{"Robin", "Alex"}},
	}

	for _, tc := range tests {
		t.Run(tc.value, func(t *testing.T) {
			assert.Equal(t, tc.want, ParseFriendNames(tc.value))
		})
	}
}

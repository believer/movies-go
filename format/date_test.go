package format

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestDate(t *testing.T) {
	assert.Equal(t, "March 5, 2024", Date(time.Date(2024, time.March, 5, 23, 30, 0, 0, time.UTC)))
	assert.Equal(t, "November 15, 2024", Date(time.Date(2024, time.November, 15, 0, 0, 0, 0, time.UTC)))
}

func TestISODate(t *testing.T) {
	assert.Equal(t, "2024-03-05", ISODate(time.Date(2024, time.March, 5, 23, 30, 0, 0, time.UTC)))
}

func TestWatchTime(t *testing.T) {
	date := time.Date(2011, time.August, 10, 12, 0, 0, 0, time.UTC)

	assert.Equal(t, "2011-08-10 12:00 (Wednesday)", WatchTime(date, false))
	assert.Equal(t, "Approximate date", WatchTime(date, true))
}

func TestDateTime(t *testing.T) {
	assert.Equal(t, "2024-03-05 09:07 (Tuesday)", DateTime(time.Date(2024, time.March, 5, 9, 7, 0, 0, time.UTC)))
	assert.Equal(t, "2024-03-05 23:30 (Tuesday)", DateTime(time.Date(2024, time.March, 5, 23, 30, 0, 0, time.UTC)))
}

package types

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMovieProgressFormatting(t *testing.T) {
	tests := []struct {
		name      string
		movie     Movie
		position  string
		remaining string
		percent   string
		progress  string
	}{
		{
			name:      "fractional position borrows a minute for remaining",
			movie:     Movie{Runtime: 100, Position: 10.75},
			position:  "10m 45s",
			remaining: "-1h 29m 15s",
			percent:   "11%",
			progress:  "width: 10.750000%",
		},
		{
			name:      "whole minute position",
			movie:     Movie{Runtime: 100, Position: 10.0},
			position:  "10m 0s",
			remaining: "-1h 30m 0s",
			percent:   "10%",
			progress:  "width: 10.000000%",
		},
		{
			name:      "zero position",
			movie:     Movie{Runtime: 100, Position: 0},
			position:  "0m 0s",
			remaining: "-1h 40m 0s",
			percent:   "0%",
			progress:  "width: 0.000000%",
		},
		{
			name:      "under one minute left",
			movie:     Movie{Runtime: 100, Position: 99.75},
			position:  "1h 39m 45s",
			remaining: "-0m 15s",
			percent:   "100%",
			progress:  "width: 99.750000%",
		},
		{
			name:      "float32 round-trip from postgres real",
			movie:     Movie{Runtime: 100, Position: float64(float32(10 + 20.0/60.0))},
			position:  "10m 20s",
			remaining: "-1h 29m 40s",
			percent:   "10%",
			progress:  "width: 10.333333%",
		},
		{
			name:      "position rounding up to runtime",
			movie:     Movie{Runtime: 100, Position: 99.999},
			position:  "1h 40m",
			remaining: "-0m 0s",
			percent:   "100%",
			progress:  "width: 99.999000%",
		},
		{
			name:      "position equals runtime",
			movie:     Movie{Runtime: 100, Position: 100},
			position:  "1h 40m",
			remaining: "-0m 0s",
			percent:   "100%",
			progress:  "width: 100.000000%",
		},
		{
			name:      "position exceeds runtime",
			movie:     Movie{Runtime: 100, Position: 120.5},
			position:  "1h 40m",
			remaining: "-0m 0s",
			percent:   "100%",
			progress:  "width: 100.000000%",
		},
		{
			name:      "zero runtime and zero position",
			movie:     Movie{Runtime: 0, Position: 0},
			position:  "0m 0s",
			remaining: "-0m 0s",
			percent:   "0%",
			progress:  "width: 0.000000%",
		},
		{
			name:      "zero runtime with positive position",
			movie:     Movie{Runtime: 0, Position: 10.5},
			position:  "10m 30s",
			remaining: "-0m 0s",
			percent:   "0%",
			progress:  "width: 0.000000%",
		},
		{
			name:      "negative runtime",
			movie:     Movie{Runtime: -10, Position: 5.5},
			position:  "5m 30s",
			remaining: "-0m 0s",
			percent:   "0%",
			progress:  "width: 0.000000%",
		},
		{
			name:      "negative position clamped to zero",
			movie:     Movie{Runtime: 100, Position: -5.5},
			position:  "0m 0s",
			remaining: "-1h 40m 0s",
			percent:   "0%",
			progress:  "width: 0.000000%",
		},
		{
			name:      "NaN position clamped to zero",
			movie:     Movie{Runtime: 100, Position: math.NaN()},
			position:  "0m 0s",
			remaining: "-1h 40m 0s",
			percent:   "0%",
			progress:  "width: 0.000000%",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.position, tt.movie.PositionFormatted())
			assert.Equal(t, tt.remaining, tt.movie.RemainingRuntimeFormatted())
			assert.Equal(t, tt.percent, tt.movie.PositionPercent())
			assert.Equal(t, tt.progress, tt.movie.Progress())
		})
	}
}

func TestMovieEntityLinkTo(t *testing.T) {
	tests := []struct {
		name string
		link string
		want string
	}{
		{"genre", MovieGenre{Entity{ID: "18", Name: "Science Fiction"}}.LinkTo(), "/genre/science-fiction-18"},
		{"language", MovieLanguage{Entity{ID: "4", Name: "Français"}}.LinkTo(), "/language/francais-4"},
		{"production company", MovieProductionCompany{Entity: Entity{ID: "9", Name: "Syncopy"}}.LinkTo(), "/production-company/syncopy-9"},
		{"production country", MovieProductionCountry{Entity{ID: "US", Name: "United States of America"}}.LinkTo(), "/production-country/united-states-of-america-US"},
		{"company owner", MovieCompanyOwner{Entity{ID: "7", Name: "Adam Sandler"}}.LinkTo(), "/person/adam-sandler-7"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.link)
		})
	}
}

func TestMoviesSeen(t *testing.T) {
	movies := Movies{{Title: "Alien", Seen: true}, {Title: "Aliens"}, {Title: "Alien 3", Seen: true}}

	assert.Equal(t, 2, movies.Seen())
	assert.Equal(t, 0, Movies{}.Seen())
}

func TestOwnershipRelation(t *testing.T) {
	tests := []struct {
		ownership Ownership
		want      string
	}{
		{Ownership{Founded: true, Owned: true}, "Founder and owner"},
		{Ownership{Founded: true}, "Founder"},
		{Ownership{Owned: true}, "Owner"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.ownership.Relation())
			assert.Equal(t, tt.want, OwnCompany{Ownership: tt.ownership}.Relation())
			assert.Equal(t, tt.want, CompanyOwner{Ownership: tt.ownership}.Relation())
		})
	}
}

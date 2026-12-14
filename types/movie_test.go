package types

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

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

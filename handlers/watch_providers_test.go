package handlers

import (
	"believer/movies/services/tmdb"
	"believer/movies/views"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSplitProviders(t *testing.T) {
	names := func(providers []tmdb.Provider) []string {
		var out []string

		for _, p := range providers {
			out = append(out, p.Name)
		}

		return out
	}

	country := tmdb.ProviderCountry{
		Ads:          []tmdb.Provider{{Name: "TV4 Play"}},
		Buy:          []tmdb.Provider{{Name: "Apple TV Store"}, {Name: "Rakuten TV"}, {Name: "SF Anytime"}},
		Free:         []tmdb.Provider{{Name: "SVT Play"}},
		Rent:         []tmdb.Provider{{Name: "SF Anytime"}},
		Subscription: []tmdb.Provider{{Name: "Apple TV"}, {Name: "Netflix"}, {Name: "Viaplay"}},
	}

	mine, others := splitProviders(country, "Netflix,SF Anytime,Apple TV Store,SVT Play")

	assert.Equal(t, []string{"Apple TV Store", "SF Anytime"}, names(mine.Buy))
	assert.Equal(t, []string{"Rakuten TV"}, names(others.Buy))
	assert.Equal(t, []string{"SVT Play"}, names(mine.Free))
	assert.Equal(t, []string{"SF Anytime"}, names(mine.Rent))
	assert.Equal(t, []string{"Netflix"}, names(mine.Subscription))
	// A provider is the user's only when its whole name was saved: the Apple
	// TV subscription isn't Apple TV Store
	assert.Equal(t, []string{"Apple TV", "Viaplay"}, names(others.Subscription))
	assert.Equal(t, []string{"TV4 Play"}, names(others.Ads))
	assert.Empty(t, mine.Ads)
	assert.Empty(t, others.Free)
	assert.Empty(t, others.Rent)
	assert.True(t, mine.Any())
	assert.True(t, others.Any())

	none, all := splitProviders(country, "")

	assert.False(t, none.Any())
	assert.True(t, all.Any())
	assert.False(t, views.WatchProviderCategories{}.Any())
}

package types

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSeriesMoviesSeenInSeries(t *testing.T) {
	series := SeriesMovies{Movies: Movies{{Title: "Alien", Seen: true}, {Title: "Aliens"}, {Title: "Alien 3", Seen: true}}}

	assert.Equal(t, "Seen 2 of 3 movies", series.SeenInSeries())
}

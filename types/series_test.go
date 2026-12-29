package types

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSeriesMoviesSeenInSeries(t *testing.T) {
	series := SeriesMovies{Movies: Movies{{Title: "Alien", Seen: true}, {Title: "Aliens"}, {Title: "Alien 3", Seen: true}}}

	assert.Equal(t, "Seen 2 of 3 movies", series.SeenInSeries())
}

func TestSeriesMoviesRuntime(t *testing.T) {
	t.Run("all seen", func(t *testing.T) {
		series := SeriesMovies{Movies: Movies{{Runtime: 1500, Seen: true}, {Runtime: 1574, Seen: true}}}

		assert.Equal(t, " – 3,074 min", series.Runtime())
	})

	t.Run("some seen", func(t *testing.T) {
		series := SeriesMovies{Movies: Movies{{Runtime: 1500, Seen: true}, {Runtime: 1574}}}

		assert.Equal(t, " – 1,500 / 3,074 min", series.Runtime())
	})
}

func TestSeriesStatCounts(t *testing.T) {
	assert.Equal(t, "1 watch, 1 movie", SeriesStat{Watches: 1, Movies: 1}.Counts())
	assert.Equal(t, "1,024 watches, 8 movies", SeriesStat{Watches: 1024, Movies: 8}.Counts())
}

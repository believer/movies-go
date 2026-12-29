package types

import (
	"believer/movies/format"
	"fmt"
)

type ParentSeries struct {
	Name string `db:"name"`
	ID   int    `db:"id"`
}

type ParentSeriesMult []ParentSeries

func (u *ParentSeriesMult) Scan(v any) error {
	return scanJSON(v, u)
}

func (p ParentSeries) LinkTo() string {
	return seriesLink(p.Name, p.ID)
}

// SeriesScorePadding is how many unwatched movies the most watched series
// stat adds to every series. Without it, a short series wins on a few
// rewatches; the higher it is, the closer the ranking gets to total Watches.
const SeriesScorePadding = 3

// SeriesStat is a top-level series with a user's Watches of its movies,
// rewatches included, counting the movies of its child series.
type SeriesStat struct {
	ID      int    `db:"id"`
	Name    string `db:"name"`
	Watches int    `db:"watches"`
	Movies  int    `db:"movies"`
}

func (s SeriesStat) LinkTo() string {
	return seriesLink(s.Name, s.ID)
}

// Counts is the series' Watches and movies, e.g. "12 watches, 3 movies".
func (s SeriesStat) Counts() string {
	return fmt.Sprintf("%s, %s", format.Plural(format.Watches, s.Watches), format.Plural(format.Movies, s.Movies))
}

type Series struct {
	ID           int              `db:"id"`
	Name         string           `db:"name"`
	ParentSeries ParentSeriesMult `db:"parent_series"`
}

// AdminSeries is a series as the admin area manages it: its parents, its
// child series and its own movies, without those of its child series.
type AdminSeries struct {
	ID       int              `db:"id"`
	Name     string           `db:"name"`
	Parents  ParentSeriesMult `db:"parents"`
	Children ParentSeriesMult `db:"children"`
	Movies   Movies           `db:"movies"`
}

// LinkTo links to the series' public page.
func (s AdminSeries) LinkTo() string {
	return seriesLink(s.Name, s.ID)
}

// IsEmpty reports whether the series has no movies, parents or child
// series, and so can be deleted.
func (s AdminSeries) IsEmpty() bool {
	return len(s.Movies) == 0 && len(s.Parents) == 0 && len(s.Children) == 0
}

type SeriesMovies struct {
	ID     int    `db:"id"`
	Name   string `db:"name"`
	Movies Movies `db:"movies"`
}

// Link to series
func (s SeriesMovies) LinkTo() string {
	return seriesLink(s.Name, s.ID)
}

func (s SeriesMovies) Runtime() string {
	runtime := 0
	totalRuntime := 0

	for _, m := range s.Movies {
		if m.Seen {
			runtime += m.Runtime
		}
		totalRuntime += m.Runtime
	}

	if runtime == 0 {
		return ""
	}

	if runtime == totalRuntime {
		return fmt.Sprintf(" – %s min", format.Number(totalRuntime))
	}

	return fmt.Sprintf(" – %s / %s min", format.Number(runtime), format.Number(totalRuntime))
}

func (s SeriesMovies) SeenInSeries() string {
	return fmt.Sprintf("Seen %d of %d movies", s.Movies.Seen(), len(s.Movies))
}

func (s SeriesMovies) AverageRating() string {
	total := 0
	movies := 0

	for _, m := range s.Movies {
		if m.Rating.Valid {
			total += int(m.Rating.Int64)
			movies++
		}
	}

	if total == 0 {
		return ""
	}

	return fmt.Sprintf(" - Average rating %d/10", total/movies)
}

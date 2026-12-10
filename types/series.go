package types

import (
	"believer/movies/slug"
	"fmt"
)

type ParentSeries struct {
	Name string `db:"name"`
	ID   int    `db:"int"`
}

type ParentSeriesMult []ParentSeries

func (u *ParentSeriesMult) Scan(v any) error {
	return scanJSON(v, u)
}

func seriesLink(name string, id int) string {
	return fmt.Sprintf("/series/%s-%d", slug.Make(name), id)
}

func (p *ParentSeries) LinkTo() string {
	return seriesLink(p.Name, p.ID)
}

type Series struct {
	ID           int              `db:"id"`
	Name         string           `db:"name"`
	ParentSeries ParentSeriesMult `db:"parent_series"`
}

// Link to series
func (s Series) LinkToParent(id int) string {
	return seriesLink(s.Name, id)
}

// AdminSeries is a series as the admin area manages it: its parents, its
// child series and its own movies, without those of its child series.
type AdminSeries struct {
	ID       int              `db:"id"`
	Name     string           `db:"name"`
	Parents  ParentSeriesMult `db:"parents"`
	Children ParentSeriesMult `db:"children"`
	Movies   MoviesInSeries   `db:"movies"`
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
	ID     int            `db:"id"`
	Name   string         `db:"name"`
	Movies MoviesInSeries `db:"movies"`
	Seen   int
}

type MoviesInSeries Movies

func (u *MoviesInSeries) Scan(v any) error {
	return scanJSON(v, u)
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
		return fmt.Sprintf(" – %d min", totalRuntime)
	}

	return fmt.Sprintf(" – %d / %d min", runtime, totalRuntime)
}

func (s SeriesMovies) SeenInSeries() string {
	return fmt.Sprintf("Seen %d of %d movies", s.Seen, len(s.Movies))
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

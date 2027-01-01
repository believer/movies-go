package types

import (
	"believer/movies/format"
	"believer/movies/null"
	"believer/movies/slug"
	"database/sql"
	"fmt"
	"math"
	"time"
)

type Entity struct {
	ID   string `db:"id" json:"id"`
	Name string `db:"name" json:"name"`
}

func (e Entity) link(root string) string {
	return slug.URL(root, e.Name, e.ID)
}

// Movie sub structs
// ======================================================

// Genre
type MovieGenre struct{ Entity }

func (g MovieGenre) LinkTo() string {
	return g.link("genre")
}

type MovieGenres []MovieGenre

func (u *MovieGenres) Scan(v any) error {
	return scanJSON(v, u)
}

// Language
type MovieLanguage struct{ Entity }

func (l MovieLanguage) LinkTo() string {
	return l.link("language")
}

type MovieLanguages []MovieLanguage

func (u *MovieLanguages) Scan(v any) error {
	return scanJSON(v, u)
}

// Production Companies
type MovieProductionCompany struct {
	Entity
	// Owners are the people who founded or own the company
	Owners []MovieCompanyOwner `json:"owners"`
}

type MovieCompanyOwner struct{ Entity }

func (o MovieCompanyOwner) LinkTo() string {
	return o.link("person")
}

func (c MovieProductionCompany) LinkTo() string {
	return c.link("production-company")
}

type MovieProductionCompanies []MovieProductionCompany

func (u *MovieProductionCompanies) Scan(v any) error {
	return scanJSON(v, u)
}

// Production Countries
type MovieProductionCountry struct{ Entity }

func (c MovieProductionCountry) LinkTo() string {
	return c.link("production-country")
}

type MovieProductionCountries []MovieProductionCountry

func (u *MovieProductionCountries) Scan(v any) error {
	return scanJSON(v, u)
}

type MovieSeries struct {
	ID             string  `json:"id" db:"id"`
	Name           string  `json:"name" db:"name"`
	NumberInSeries float64 `json:"number_in_series" db:"number_in_series"`
}

func (s MovieSeries) LinkTo() string {
	return slug.URL("series", s.Name, s.ID)
}

type MovieSeriesList []MovieSeries

func (s *MovieSeriesList) Scan(v any) error {
	return scanJSON(v, s)
}

// Movie
// ======================================================

type Movie struct {
	AllSeries           MovieSeriesList          `db:"all_series"`
	CreatedAt           time.Time                `db:"created_at"`
	Genres              MovieGenres              `db:"genres"`
	ID                  int                      `db:"id" json:"id"`
	ImdbID              string                   `db:"imdb_id"`
	Languages           MovieLanguages           `db:"languages"`
	OriginalTitle       sql.NullString           `db:"original_title"`
	Overview            string                   `db:"overview"`
	Position            float64                  `db:"position"`
	ProductionCompanies MovieProductionCompanies `db:"production_companies"`
	ProductionCountries MovieProductionCountries `db:"production_countries"`
	Rank                int                      `db:"rank"`
	RatedAt             sql.NullTime             `db:"rated_at"`
	Rating              null.Int64               `db:"rating" json:"rating"`
	ReleaseDate         null.Time                `db:"release_date" json:"releaseDate"`
	Runtime             int                      `db:"runtime" json:"runtime"`
	Seen                bool                     `db:"seen" json:"seen"`
	Tagline             string                   `db:"tagline"`
	Title               string                   `db:"title" json:"title"`
	TmdbID              sql.NullInt64            `db:"tmdb_id"`
	WatchedAt           null.Time                `db:"watched_at"`
	// ApproximateDate is set when WatchedAt is a stand-in. See Approximate
	// Watch in GLOSSARY.md.
	ApproximateDate bool `db:"approximate_date"`
	NowPlaying      bool `db:"now_playing"`

	// Used on series page for numbering
	NumberInSeries float64 `json:"numberInSeries"`
}

// Format runtime in hours and minutes from minutes
func (m Movie) RuntimeFormatted() string {
	return format.Runtime(m.Runtime)
}

func (m Movie) RemainingRuntimeFormatted() string {
	if m.Runtime <= 0 || m.Position >= float64(m.Runtime) {
		return "-0m 0s"
	}

	remaining := max(0, m.Runtime*60-m.positionSeconds())

	return fmt.Sprintf("-%s %ds", format.Runtime(remaining/60), remaining%60)
}

func (m Movie) PositionFormatted() string {
	if m.Runtime > 0 && m.Position >= float64(m.Runtime) {
		return format.Runtime(m.Runtime)
	}

	elapsed := m.positionSeconds()
	if m.Runtime > 0 && elapsed >= m.Runtime*60 {
		return format.Runtime(m.Runtime)
	}

	return fmt.Sprintf("%s %ds", format.Runtime(elapsed/60), elapsed%60)
}

func (m Movie) PositionPercent() string {
	return fmt.Sprintf("%.0f%%", m.progressPercent())
}

func (m Movie) positionSeconds() int {
	if m.Position <= 0 || math.IsNaN(m.Position) {
		return 0
	}

	return int(math.Round(m.Position * 60))
}

func (m Movie) progressPercent() float64 {
	if m.Runtime <= 0 || m.Position <= 0 || math.IsNaN(m.Position) {
		return 0
	}

	return min((m.Position/float64(m.Runtime))*100, 100)
}

// The movie's release date formatted as ISO 8601 - YYYY-MM-DD
func (m Movie) ISOReleaseDate() string { return m.ReleaseDate.Format() }
func (m Movie) ISOWatchedAt() string   { return m.WatchedAt.Format() }

func (m Movie) ISOCreatedDate() string {
	return format.ISODate(m.CreatedAt)
}

// Link to the movie
func (m Movie) LinkTo() string {
	return movieLink(m.Title, m.ID)
}

func (m Movie) LinkToCreatedYear() string {
	return yearLink(m.CreatedAt)
}

func (m Movie) LinkToWatchedYear() string {
	return yearLink(m.WatchedAt.Time)
}

func (m Movie) LinkToLists() string {
	return fmt.Sprintf("/movie/%d/lists", m.ID)
}

func (m Movie) Progress() string {
	return fmt.Sprintf("width: %f%%", m.progressPercent())
}

// Link to the movie's release year. A movie without a release date has no
// year to link to, so check ReleaseDate.Valid first.
func (m Movie) LinkToYear() string {
	return yearLink(m.ReleaseDate.Time)
}

// Link to the movie's watchlist add
func (m Movie) LinkToWatchlistAdd() string {
	return fmt.Sprintf("/movie/new?imdbId=%s&id=%d", m.ImdbID, m.ID)
}

// Movies
// ======================================================

type Movies []Movie

func (u *Movies) Scan(v any) error {
	return scanJSON(v, u)
}

// Seen counts the movies the user has seen.
func (u Movies) Seen() int {
	seen := 0

	for _, m := range u {
		if m.Seen {
			seen++
		}
	}

	return seen
}

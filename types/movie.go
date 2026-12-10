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

func (e Entity) LinkTo(prefix string) string {
	return fmt.Sprintf("/%s/%s-%s", prefix, slug.Make(e.Name), e.ID)
}

// Movie sub structs
// ======================================================

type CastAndCrew struct {
	Name string `db:"name" json:"name"`
	Job  string `db:"job" json:"job"`
}

// Genre
type MovieGenre struct{ Entity }
type MovieGenres []MovieGenre

func (u *MovieGenres) Scan(v any) error {
	return scanJSON(v, u)
}

// Language
type MovieLanguage struct{ Entity }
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
	return o.Entity.LinkTo("person")
}

func (mpc *MovieProductionCompany) LinkTo() string {
	return mpc.Entity.LinkTo("production-company")
}

type MovieProductionCompanies []MovieProductionCompany

func (u *MovieProductionCompanies) Scan(v any) error {
	return scanJSON(v, u)
}

// Production Countries
type MovieProductionCountry struct{ Entity }

func (mpc *MovieProductionCountry) LinkTo() string {
	return mpc.Entity.LinkTo("production-country")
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
	return fmt.Sprintf("/series/%s-%s", slug.Make(s.Name), s.ID)
}

type MovieSeriesList []MovieSeries

func (s *MovieSeriesList) Scan(v any) error {
	return scanJSON(v, s)
}

// Movie
// ======================================================

type Movie struct {
	AllSeries           MovieSeriesList          `db:"all_series" json:"allSeries"`
	Cast                []CastAndCrew            `db:"cast" json:"cast"`
	CreatedAt           time.Time                `db:"created_at" json:"createdAt"`
	Genres              MovieGenres              `db:"genres" json:"genres"`
	ID                  int                      `db:"id" json:"id"`
	ImdbId              string                   `db:"imdb_id" json:"imdbId"`
	ImdbRating          sql.NullFloat64          `db:"imdb_rating" json:"imdbRating"`
	Languages           MovieLanguages           `db:"languages" json:"languages"`
	OriginalTitle       sql.NullString           `db:"original_title" json:"originaTitle"`
	Overview            string                   `db:"overview" json:"overview"`
	Percent             string                   `db:"percent" json:"percent"`
	Position            float64                  `db:"position" json:"position"`
	Poster              string                   `db:"poster" json:"poster"`
	ProductionCompanies MovieProductionCompanies `db:"production_companies" json:"productionCompanies"`
	ProductionCountries MovieProductionCountries `db:"production_countries" json:"productionCountries"`
	Rank                int                      `db:"rank" json:"rank"`
	RatedAt             sql.NullTime             `db:"rated_at" json:"ratedAt"`
	Rating              null.Int64               `db:"rating" json:"rating"`
	ReleaseDate         null.Time                `db:"release_date" json:"releaseDate"`
	Runtime             int                      `db:"runtime" json:"runtime"`
	Seen                bool                     `db:"seen" json:"seen"`
	Tagline             string                   `db:"tagline" json:"tagline"`
	Title               string                   `db:"title" json:"title"`
	UpdatedAt           time.Time                `db:"updated_at" json:"updatedAt"`
	WatchedAt           null.Time                `db:"watched_at" json:"watchedAt"`
	WilhelmScream       sql.NullBool             `db:"wilhelm" json:"wilhelm"`
	NowPlaying          bool                     `db:"now_playing" json:"nowPlaying"`

	// Used on series page for numbering
	NumberInSeries float64 `json:"numberInSeries"`
}

// Format runtime in hours and minutes from minutes
func (m Movie) RuntimeFormatted() string {
	return format.Runtime(m.Runtime)
}

func (m Movie) RemainingRuntimeFormatted() string {
	minutes := m.Runtime - int(m.Position)

	return fmt.Sprintf("-%s %ds", format.Runtime(minutes), seconds(m.Position))
}

func (m Movie) PositionFormatted() string {
	minutes := int(m.Position)

	if minutes >= m.Runtime {
		return format.Runtime(m.Runtime)
	}

	return fmt.Sprintf("%s %ds", format.Runtime(minutes), seconds(m.Position))
}

func (m Movie) PositionPercent() string {
	minutes := int(m.Position)

	if minutes >= m.Runtime {
		return "100%"
	}

	return fmt.Sprintf("%.0f%%", (m.Position/float64(m.Runtime))*100)
}

func seconds(position float64) int {
	return int(math.Mod(position, 1) * 60)
}

// The movie's release date formatted as ISO 8601 - YYYY-MM-DD
func (m Movie) ISOReleaseDate() string { return m.ReleaseDate.Format() }
func (m Movie) ISOWatchedAt() string   { return m.WatchedAt.Format() }

func (m Movie) ISOCreatedDate() string {
	return m.CreatedAt.Format("2006-01-02")
}

func (m Movie) ReleaseDateOrCreatedAt() string {
	if !m.ReleaseDate.Valid {
		return ""
	}

	if m.ReleaseDate.Time.Year() == 1 {
		return m.CreatedAt.Format("2006-01-02")
	}

	return m.ISOReleaseDate()
}

// Release year
func (m Movie) ReleaseYear() string {
	if !m.ReleaseDate.Valid {
		return ""
	}

	return m.ReleaseDate.Time.Format("2006")
}

// Link to the movie
func (m Movie) LinkTo() string {
	return fmt.Sprintf("/movie/%s-%d", slug.Make(m.Title), m.ID)
}

func (m Movie) LinkToReleaseYear() string {
	return fmt.Sprintf("/year/%s", m.ReleaseDate.Time.Format("2006"))
}

func (m Movie) LinkToCreatedYear() string {
	return fmt.Sprintf("/year/%s", m.CreatedAt.Format("2006"))
}

func (m Movie) LinkToWatchedYear() string {
	return fmt.Sprintf("/year/%s", m.WatchedAt.Time.Format("2006"))
}

func (m Movie) LinkToLists() string {
	return fmt.Sprintf("/movie/%d/lists", m.ID)
}

func (m Movie) Progress() string {
	percent := (m.Position / float64(m.Runtime)) * 100

	return fmt.Sprintf("width: %f%%", percent)
}

// Link to the movie's release year
func (m Movie) LinkToYear() string {
	year := m.ReleaseDate.Time

	if year.Year() == 1 {
		year = m.CreatedAt
	}

	return fmt.Sprintf("/year/%s", year.Format("2006"))
}

// Link to the movie's watchlist add
func (m Movie) LinkToWatchlistAdd() string {
	return fmt.Sprintf("/movie/new?imdbId=%s&id=%d", m.ImdbId, m.ID)
}

// Movies
// ======================================================

type Movies []Movie

func (u *Movies) Scan(v any) error {
	return scanJSON(v, u)
}

func (m Movies) NumberOfMovies() string {
	numberOfMovies := len(m)
	text := "movies"

	if numberOfMovies == 1 {
		text = "movie"
	}

	return fmt.Sprintf("%d %s", numberOfMovies, text)
}

func (m Movies) NumberOfSeenMovies(seen int) string {
	numberOfMovies := m.NumberOfMovies()

	return fmt.Sprintf("Seen %d / %s", seen, numberOfMovies)
}

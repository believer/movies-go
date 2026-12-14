package types

import (
	"believer/movies/null"
)

type PersonMovie struct {
	ID          int       `json:"id" db:"id"`
	Title       string    `json:"title" db:"title"`
	ReleaseDate null.Time `json:"releaseDate" db:"release_date"`
	Seen        bool      `json:"seen" db:"seen"`
	Character   string    `json:"character" db:"character"`
}

// Link to the movie
func (m PersonMovie) LinkTo() string {
	return movieLink(m.Title, m.ID)
}

// Release year
func (m PersonMovie) ReleaseYear() string {
	if !m.ReleaseDate.Valid {
		return ""
	}

	return m.ReleaseDate.Time.Format("2006")
}

// The movie's release date formatted as ISO 8601 - YYYY-MM-DD
func (m PersonMovie) ISOReleaseDate() string {
	return m.ReleaseDate.Format()
}

// Link to the movie's release year
func (m PersonMovie) LinkToYear() string {
	if !m.ReleaseDate.Valid {
		return ""
	}

	return yearLink(m.ReleaseDate.Time)
}

type PersonMovies []PersonMovie

func (u *PersonMovies) Scan(v any) error {
	return scanJSON(v, u)
}

type Person struct {
	ID              int          `json:"id" db:"id"`
	Name            string       `json:"name" db:"name"`
	Cast            PersonMovies `json:"cast" db:"cast"`
	Cinematographer PersonMovies `json:"cinematographer" db:"cinematographer"`
	Director        PersonMovies `json:"director" db:"director"`
	Editor          PersonMovies `json:"editor" db:"editor"`
	Writer          PersonMovies `json:"writer" db:"writer"`
	Composer        PersonMovies `json:"composer" db:"composer"`
	Producer        PersonMovies `json:"producer" db:"producer"`
	NumberOfMovies  int          `db:"count"`
}

// Link to the person
func (p Person) LinkTo() string {
	return personLink(p.Name, p.ID)
}

type Persons []Person

func (u *Persons) Scan(v any) error {
	return scanJSON(v, u)
}

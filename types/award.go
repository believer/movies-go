package types

import (
	"believer/movies/null"
	"fmt"
)

// Award
// ======================================================

type Award struct {
	Category string      `db:"category" json:"category"`
	Detail   null.String `db:"detail" json:"detail"`
	MovieID  null.Int64  `db:"movie_id" json:"movieId"`
	Nominees Persons     `db:"nominees" json:"nominees"`
	Person   null.String `db:"person" json:"person"`
	PersonID null.Int64  `db:"person_id" json:"personId"`
	Title    null.String `db:"title" json:"title"`
	Winner   bool        `db:"winner" json:"winner"`
	Year     string      `db:"year" json:"year"`
}

type Awards []Award

func (u *Awards) Scan(v any) error {
	return scanJSON(v, u)
}

func (a Award) LinkToMovie() string {
	if a.Title.Valid && a.MovieID.Valid {
		return movieLink(a.Title.String, int(a.MovieID.Int64))
	}

	return "#"
}

func (a Award) LinkToPerson() string {
	if a.Person.Valid && a.PersonID.Valid {
		return personLink(a.Person.String, int(a.PersonID.Int64))
	}

	return "#"
}

func (a Award) LinkToYear(awardType string) string {
	return fmt.Sprintf("/awards/year/%s?type=%s", a.Year, awardType)
}

// Awards for person
// ======================================================

type AwardPersonStat struct {
	Count int    `db:"count" json:"count"`
	ID    int    `db:"person_id" json:"id"`
	Name  string `db:"person" json:"name"`
}

func (a AwardPersonStat) LinkTo() string {
	return personLink(a.Name, a.ID)
}

// Awards for movie
// ======================================================

type AwardMovieStat struct {
	Count int    `db:"award_count" json:"count"`
	ID    int    `db:"id" json:"id"`
	Title string `db:"title" json:"title"`
}

func (a AwardMovieStat) LinkTo() string {
	return movieLink(a.Title, a.ID)
}

// Awards
// ======================================================

type AwardsByYear struct {
	MovieID int    `db:"movie_id" json:"movieId"`
	Title   string `db:"title" json:"title"`
	Awards  Awards `db:"awards" json:"awards"`
}

func (g AwardsByYear) LinkToMovie() string {
	return movieLink(g.Title, g.MovieID)
}

// Awards by category
// ======================================================

type AwardsByCategory struct {
	Category string `db:"category" json:"category"`
	Nominees Awards `db:"nominees" json:"nominees"`
}

// Award texts
// ======================================================

type AwardConfig struct {
	WinName        string
	NominationName string
	EmptyState     string
}

var awardConfigs = map[string]AwardConfig{
	"academy-award": {
		WinName:        "%d Academy Award wins",
		NominationName: "%d Academy Award nominations",
		EmptyState:     "No movies with this amount of Academy Awards",
	},
	"bafta": {
		WinName:        "%d BAFTA wins",
		NominationName: "%d BAFTA nominations",
		EmptyState:     "No movies with this amount of BAFTAs",
	},
}

func GetAwardConfig(awardType string) (cfg AwardConfig, ok bool) {
	cfg, ok = awardConfigs[awardType]
	return
}

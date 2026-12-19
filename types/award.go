package types

import (
	"believer/movies/format"
	"believer/movies/null"
	"fmt"
	"sort"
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
	Type     string      `db:"type" json:"type"`
	Winner   bool        `db:"winner" json:"winner"`
	Year     string      `db:"year"`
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

func (a Award) LinkToYear() string {
	return awardsYearLink(a.Year, a.Type)
}

func awardsYearLink(year, awardType string) string {
	return fmt.Sprintf("/awards/year/%s?type=%s", year, awardType)
}

// Awards for person
// ======================================================

type AwardPersonStat struct {
	Count int    `db:"count"`
	ID    int    `db:"person_id"`
	Name  string `db:"person"`
}

func (a AwardPersonStat) LinkTo() string {
	return personLink(a.Name, a.ID)
}

// Awards for movie
// ======================================================

type AwardMovieStat struct {
	Count int    `db:"award_count"`
	ID    int    `db:"id"`
	Title string `db:"title"`
}

func (a AwardMovieStat) LinkTo() string {
	return movieLink(a.Title, a.ID)
}

// Awards
// ======================================================

type AwardsByYear struct {
	MovieID int    `db:"movie_id"`
	Title   string `db:"title"`
	Awards  Awards `db:"awards"`
}

func (g AwardsByYear) LinkToMovie() string {
	return movieLink(g.Title, g.MovieID)
}

// Awards by category
// ======================================================

type AwardsByCategory struct {
	Category string `db:"category"`
	Nominees Awards `db:"nominees"`
}

// Ceremonies
// ======================================================

// A Ceremony hands out the awards of one award type.
type Ceremony struct {
	// Type is the award's type in the database
	Type string
	Name string
	// Nominated is what a nomination reads as, "Nominated" when empty
	Nominated      string
	WinName        string
	NominationName string
	EmptyState     string
}

// Ceremonies in the order their awards show.
var Ceremonies = []Ceremony{
	{
		Type:           "academy-award",
		Name:           "Academy Awards",
		WinName:        "%d Academy Award wins",
		NominationName: "%d Academy Award nominations",
		EmptyState:     "No movies with this amount of Academy Awards",
	},
	{
		Type:           "golden-globe",
		Name:           "Golden Globes",
		WinName:        "%d Golden Globe wins",
		NominationName: "%d Golden Globe nominations",
		EmptyState:     "No movies with this amount of Golden Globes",
	},
	{
		Type:           "bafta",
		Name:           "BAFTA",
		WinName:        "%d BAFTA wins",
		NominationName: "%d BAFTA nominations",
		EmptyState:     "No movies with this amount of BAFTAs",
	},
	{
		Type:           "guldbagge",
		Name:           "Guldbagge Awards",
		WinName:        "%d Guldbagge wins",
		NominationName: "%d Guldbagge nominations",
		EmptyState:     "No movies with this amount of Guldbagge Awards",
	},
	{
		Type: "cannes",
		Name: "Cannes Film Festival",
		// The films in competition are the top prize's nominees
		Nominated:      "In competition",
		WinName:        "%d Cannes wins",
		NominationName: "%d Cannes competition entries",
		EmptyState:     "No movies with this amount of Cannes competition entries",
	},
	{
		Type:           "venice",
		Name:           "Venice Film Festival",
		Nominated:      "In competition",
		WinName:        "%d Venice wins",
		NominationName: "%d Venice competition entries",
		EmptyState:     "No movies with this amount of Venice competition entries",
	},
	{
		Type:           "berlin",
		Name:           "Berlin Film Festival",
		Nominated:      "In competition",
		WinName:        "%d Berlin wins",
		NominationName: "%d Berlin competition entries",
		EmptyState:     "No movies with this amount of Berlin competition entries",
	},
}

// Title names the ceremony's year: "Academy Awards 2024".
func (c Ceremony) Title(year string) string {
	return c.Name + " " + year
}

func GetCeremony(awardType string) (Ceremony, bool) {
	for _, c := range Ceremonies {
		if c.Type == awardType {
			return c, true
		}
	}

	return Ceremony{}, false
}

// Result reads "Won" for a win, and the ceremony's word for a nomination.
func (c Ceremony) Result(winner bool) string {
	switch {
	case winner:
		return "Won"
	case c.Nominated != "":
		return c.Nominated
	default:
		return "Nominated"
	}
}

// CeremonyAwards are a ceremony's awards, in the order they were given.
type CeremonyAwards struct {
	Ceremony Ceremony
	Awards   Awards
}

// GroupByCeremony groups awards by their ceremony, in the order of
// Ceremonies, and leaves out ceremonies without any.
func GroupByCeremony(awards Awards) []CeremonyAwards {
	var groups []CeremonyAwards

	for _, c := range Ceremonies {
		g := CeremonyAwards{Ceremony: c}

		for _, a := range awards {
			if a.Type == c.Type {
				g.Awards = append(g.Awards, a)
			}
		}

		if len(g.Awards) > 0 {
			groups = append(groups, g)
		}
	}

	return groups
}

func (g CeremonyAwards) Wins() int {
	wins := 0

	for _, a := range g.Awards {
		if a.Winner {
			wins++
		}
	}

	return wins
}

// Year is the year of the first award, which a movie's awards share.
func (g CeremonyAwards) Year() string {
	if len(g.Awards) == 0 {
		return ""
	}

	return g.Awards[0].Year
}

// LinkToYear links to the ceremony's awards of Year.
func (g CeremonyAwards) LinkToYear() string {
	return awardsYearLink(g.Year(), g.Ceremony.Type)
}

// Counts reads like "3 nominations / 1 win", leaving out wins when there are
// none.
func (g CeremonyAwards) Counts() string {
	return AwardCounts(len(g.Awards), g.Wins())
}

// AwardCounts reads like "3 nominations / 1 win", leaving out wins when there
// are none.
func AwardCounts(nominations, wins int) string {
	if wins == 0 {
		return format.Plural(format.Nominations, nominations)
	}

	return fmt.Sprintf("%s / %s", format.Plural(format.Nominations, nominations), format.Plural(format.Wins, wins))
}

// ByCategory groups the awards by category, in name order, keeping their
// order within a category.
func (g CeremonyAwards) ByCategory() []AwardsByCategory {
	var groups []AwardsByCategory
	index := map[string]int{}

	for _, a := range g.Awards {
		i, ok := index[a.Category]

		if !ok {
			i = len(groups)
			index[a.Category] = i
			groups = append(groups, AwardsByCategory{Category: a.Category})
		}

		groups[i].Nominees = append(groups[i].Nominees, a)
	}

	sort.SliceStable(groups, func(i, j int) bool { return groups[i].Category < groups[j].Category })

	return groups
}

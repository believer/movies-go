package awards

import "github.com/jmoiron/sqlx"

// Academy Awards in these categories go to the nominees among the movie's
// people. The rest, such as Best Picture, go to the movie.
var oscarPersonCategories = map[string]bool{
	"Actor in a Leading Role":       true,
	"Actor in a Supporting Role":    true,
	"Actress in a Leading Role":     true,
	"Actress in a Supporting Role":  true,
	"Cinematography":                true,
	"Directing":                     true,
	"Film Editing":                  true,
	"Music (Original Score)":        true,
	"Writing (Adapted Screenplay)":  true,
	"Writing (Original Screenplay)": true,
}

var oscars = ceremony{
	key:       "oscars",
	name:      "Academy Awards",
	file:      "oscars.csv",
	awardType: "academy-award",
	namesPeople: func(category string) bool {
		return oscarPersonCategories[category]
	},
}

// AddOscars adds the Academy Awards in oscars.csv for the movie with the
// IMDb ID id.
func AddOscars(tx *sqlx.Tx, id string) error {
	if id == "" {
		return nil
	}

	_, err := oscars.add(tx, map[string]string{id: ""}, nil)

	return err
}

package awards

import "github.com/jmoiron/sqlx"

// Guldbagge Awards in these categories go to the nominees among the movie's
// people. The rest, such as Best Film, go to the movie.
var guldbaggePersonCategories = map[string]bool{
	"Best Actor in a Leading Role":      true,
	"Best Actor in a Supporting Role":   true,
	"Best Actress in a Leading Role":    true,
	"Best Actress in a Supporting Role": true,
	"Best Cinematography":               true,
	"Best Director":                     true,
	"Best Editing":                      true,
	"Best Original Score":               true,
	"Best Screenplay":                   true,
}

var guldbagge = ceremony{
	key:       "guldbagge",
	name:      "Guldbagge Awards",
	file:      "guldbagge.csv",
	awardType: "guldbagge",
	namesPeople: func(category string) bool {
		return guldbaggePersonCategories[category]
	},
}

// AddGuldbagge adds the Guldbagge Awards in guldbagge.csv for the movie with
// the IMDb ID id.
func AddGuldbagge(tx *sqlx.Tx, id string) error {
	if id == "" {
		return nil
	}

	_, err := guldbagge.add(tx, map[string]string{id: ""}, nil)

	return err
}

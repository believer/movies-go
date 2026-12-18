package awards

import "github.com/jmoiron/sqlx"

// Cannes's top prize goes to the movie: the Palme d'Or, called the Grand
// Prix du Festival in 1946–1954 and 1964–1974. The films in competition are
// its nominees.
var cannes = ceremony{
	key:         "cannes",
	name:        "Cannes Film Festival",
	file:        "cannes.csv",
	awardType:   "cannes",
	namesPeople: func(string) bool { return false },
}

// AddCannes adds the Cannes awards in cannes.csv for the movie with the IMDb
// ID id.
func AddCannes(tx *sqlx.Tx, id string) error {
	if id == "" {
		return nil
	}

	_, err := cannes.add(tx, map[string]string{id: ""}, nil)

	return err
}

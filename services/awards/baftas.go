package awards

import "github.com/jmoiron/sqlx"

// Every BAFTA goes to the nominees among the movie's people, Best Film to its
// producers.
var baftas = ceremony{
	file:        "baftas.csv",
	awardType:   "bafta",
	namesPeople: func(string) bool { return true },
	matchTitle:  true,
}

// AddBaftas adds the BAFTAs in baftas.csv for the movie with the IMDb ID id.
func AddBaftas(tx *sqlx.Tx, id string) error {
	if id == "" {
		return nil
	}

	return baftas.add(tx, id)
}

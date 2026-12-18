package awards

// Every BAFTA goes to the nominees among the movie's people, Best Film to its
// producers.
var baftas = ceremony{
	key:         "baftas",
	name:        "BAFTAs",
	file:        "baftas.csv",
	awardType:   "bafta",
	namesPeople: func(string) bool { return true },
	matchTitle:  true,
}

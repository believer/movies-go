package awards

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

package awards

// Golden Globes in these categories go to the nominees among the movie's
// people. The rest, Best Motion Picture and Original Song, go to the movie.
var goldenGlobePersonCategories = map[string]bool{
	"Best Actor – Drama":               true,
	"Best Actor – Musical or Comedy":   true,
	"Best Actress – Drama":             true,
	"Best Actress – Musical or Comedy": true,
	"Best Director":                    true,
	"Best Original Score":              true,
	"Best Screenplay":                  true,
	"Best Supporting Actor":            true,
	"Best Supporting Actress":          true,
}

// The film categories only, without the television ones or honorary awards
// such as the Cecil B. DeMille Award
var goldenGlobes = ceremony{
	key:       "golden-globes",
	name:      "Golden Globes",
	file:      "golden-globes.csv",
	awardType: "golden-globe",
	namesPeople: func(category string) bool {
		return goldenGlobePersonCategories[category]
	},
	songCategory: "Best Original Song",
}

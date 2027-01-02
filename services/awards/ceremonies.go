package awards

// ceremonies are in the order movie intake adds them.
var ceremonies = []ceremony{
	{
		key:       "oscars",
		name:      "Academy Awards",
		file:      "oscars.csv",
		awardType: "academy-award",
		// Academy Awards in these categories go to the nominees among the
		// movie's people. The rest, such as Best Picture, go to the movie.
		personCategories: map[string]bool{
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
		},
		songCategory: "Music (Original Song)",
	},
	{
		// The film categories only, without the television ones or honorary
		// awards such as the Cecil B. DeMille Award
		key:       "golden-globes",
		name:      "Golden Globes",
		file:      "golden-globes.csv",
		awardType: "golden-globe",
		// Golden Globes in these categories go to the nominees among the
		// movie's people. The rest, Best Motion Picture and Original Song,
		// go to the movie.
		personCategories: map[string]bool{
			"Best Actor – Drama":               true,
			"Best Actor – Musical or Comedy":   true,
			"Best Actress – Drama":             true,
			"Best Actress – Musical or Comedy": true,
			"Best Director":                    true,
			"Best Original Score":              true,
			"Best Screenplay":                  true,
			"Best Supporting Actor":            true,
			"Best Supporting Actress":          true,
		},
		songCategory: "Best Original Song",
	},
	{
		// Every BAFTA goes to the nominees among the movie's people, Best
		// Film to its producers.
		key:        "baftas",
		name:       "BAFTAs",
		file:       "baftas.csv",
		awardType:  "bafta",
		allPeople:  true,
		matchTitle: true,
	},
	{
		key:       "guldbagge",
		name:      "Guldbagge Awards",
		file:      "guldbagge.csv",
		awardType: "guldbagge",
		// Guldbagge Awards in these categories go to the nominees among the
		// movie's people. The rest, such as Best Film, go to the movie.
		personCategories: map[string]bool{
			"Best Actor in a Leading Role":      true,
			"Best Actor in a Supporting Role":   true,
			"Best Actress in a Leading Role":    true,
			"Best Actress in a Supporting Role": true,
			"Best Cinematography":               true,
			"Best Director":                     true,
			"Best Editing":                      true,
			"Best Original Score":               true,
			"Best Screenplay":                   true,
		},
	},
	// The Palme d'Or, called the Grand Prix du Festival in 1946–1954 and
	// 1964–1974
	festival("cannes", "Cannes Film Festival"),
	// The Golden Lion, and the International Grand Prize in 1947–1948
	festival("venice", "Venice Film Festival"),
	// The Golden Bear
	festival("berlin", "Berlin Film Festival"),
}

// festival is a film festival whose top prize goes to the movie, with the
// films in its main competition as the prize's nominees. Its CSV is named
// after its key, which is also its award type.
func festival(key, name string) ceremony {
	return ceremony{
		key:       key,
		name:      name,
		file:      key + ".csv",
		awardType: key,
	}
}

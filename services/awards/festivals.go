package awards

// festival is a film festival whose top prize goes to the movie, with the
// films in its main competition as the prize's nominees. Its CSV is named
// after its key, which is also its award type.
func festival(key, name string) ceremony {
	return ceremony{
		key:         key,
		name:        name,
		file:        key + ".csv",
		awardType:   key,
		namesPeople: func(string) bool { return false },
	}
}

var (
	// The Palme d'Or, called the Grand Prix du Festival in 1946–1954 and
	// 1964–1974
	cannes = festival("cannes", "Cannes Film Festival")
	// The Golden Lion, and the International Grand Prize in 1947–1948
	venice = festival("venice", "Venice Film Festival")
	// The Golden Bear
	berlin = festival("berlin", "Berlin Film Festival")
)

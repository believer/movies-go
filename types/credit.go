package types

// Credit is a person's credit on a movie, with their character for the cast.
type Credit struct {
	Name      string
	ID        int
	Character string
}

func (c Credit) LinkTo() string {
	return personLink(c.Name, c.ID)
}

// JobCredits are a movie's credits for one job, such as its cast or its
// directors.
type JobCredits struct {
	Job    string
	People []Credit
}

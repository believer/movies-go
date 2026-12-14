package types

// Credit is a person's credit on a movie, with their character for the cast.
type Credit struct {
	Name      string `json:"name"`
	ID        int    `json:"id"`
	Character string `json:"character"`
}

func (c Credit) LinkTo() string {
	return personLink(c.Name, c.ID)
}

// JobCredits are a movie's credits for one job, such as its cast or its
// directors.
type JobCredits struct {
	Job    string   `json:"job"`
	People []Credit `json:"people"`
}

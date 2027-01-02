package types

// Location is where a user watched a movie. See Location in GLOSSARY.md.
type Location struct {
	ID   int    `db:"id"`
	Name string `db:"name"`
	// Watches is how many of the user's Watches list the Location
	Watches int `db:"watches"`
}

// LinkTo is the Location's page of movies watched there.
func (l Location) LinkTo() string {
	return locationLink(l.Name, l.ID)
}

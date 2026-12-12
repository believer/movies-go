package types

// Friend is someone a user watches movies with. See Friend in GLOSSARY.md.
type Friend struct {
	ID   int    `db:"id"`
	Name string `db:"name"`
	// Watches is how many of the user's Watches list the Friend
	Watches int `db:"watches"`
}

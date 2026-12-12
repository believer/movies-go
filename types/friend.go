package types

// Friend is someone a user watches movies with. See Friend in GLOSSARY.md.
type Friend struct {
	ID   int    `db:"id"`
	Name string `db:"name"`
	// Watches is how many of the user's Watches list the Friend
	Watches int `db:"watches"`
	// Username is the account the Friend is linked to, or that the user
	// asked to link them to. Empty when neither.
	Username string `db:"username"`
	// Linked is whether that account accepted
	Linked bool `db:"linked"`
}

// LinkRequest is another user asking to link one of their Friends to the
// user's account.
type LinkRequest struct {
	// FriendID is the asking user's Friend
	FriendID int `db:"friend_id"`
	// Name and Username are the asking user's
	Name     string `db:"name"`
	Username string `db:"username"`
}

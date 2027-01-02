package types

import (
	"time"

	"github.com/lib/pq"
)

// WatchForm is a Watch as its edit form shows it: its date, the IDs of the
// Friends on it, and the name of its Location.
type WatchForm struct {
	Date time.Time `db:"date"`
	// ApproximateDate is set when Date is a stand-in. See Approximate Watch
	// in GLOSSARY.md.
	ApproximateDate bool           `db:"approximate_date"`
	FriendIDs       pq.StringArray `db:"friend_ids"`
	// Location is where the Watch happened, empty when none.
	Location string `db:"location"`
}

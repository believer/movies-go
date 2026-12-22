package types

import (
	"time"

	"github.com/lib/pq"
)

// WatchForm is a Watch as its edit form shows it: its date and the IDs of
// the Friends on it.
type WatchForm struct {
	Date time.Time `db:"date"`
	// ApproximateDate is set when Date is a stand-in. See Approximate Watch
	// in GLOSSARY.md.
	ApproximateDate bool           `db:"approximate_date"`
	FriendIDs       pq.StringArray `db:"friend_ids"`
}

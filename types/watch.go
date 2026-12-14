package types

import (
	"time"

	"github.com/lib/pq"
)

// WatchForm is a Watch as its edit form shows it: its date and the IDs of
// the Friends on it.
type WatchForm struct {
	Date      time.Time      `db:"date"`
	FriendIDs pq.StringArray `db:"friend_ids"`
}

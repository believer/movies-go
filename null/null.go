package null

import (
	"believer/movies/format"
	"database/sql"
	"encoding/json"
)

func unmarshal[T any](b []byte, val *T, valid *bool) error {
	var ptr *T
	if err := json.Unmarshal(b, &ptr); err != nil {
		return err
	}

	if ptr != nil {
		*val = *ptr
		*valid = true
	} else {
		var zero T
		*val = zero
		*valid = false
	}

	return nil
}

type Int64 struct {
	sql.NullInt64
}

func (ni *Int64) UnmarshalJSON(b []byte) error {
	return unmarshal(b, &ni.Int64, &ni.Valid)
}

type String struct {
	sql.NullString
}

func (ns *String) UnmarshalJSON(b []byte) error {
	return unmarshal(b, &ns.String, &ns.Valid)
}

type Time struct {
	sql.NullTime
}

func (nt *Time) UnmarshalJSON(b []byte) error {
	return unmarshal(b, &nt.Time, &nt.Valid)
}

func (nt Time) Format() string {
	if !nt.Valid {
		return ""
	}

	return format.ISODate(nt.Time)
}

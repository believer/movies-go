package types

import (
	"encoding/json"
	"fmt"
)

// JSONSlice scans a JSON array column into a Go slice.
type JSONSlice[T any] []T

func (s *JSONSlice[T]) Scan(v any) error {
	switch vv := v.(type) {
	case []byte:
		return json.Unmarshal(vv, s)
	case string:
		return json.Unmarshal([]byte(vv), s)
	default:
		return fmt.Errorf("unsupported type: %T", v)
	}
}

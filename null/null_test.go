package null

import (
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStringJSON(t *testing.T) {
	tests := []struct {
		json string
		want String
	}{
		{`"Nolan"`, String{sql.NullString{String: "Nolan", Valid: true}}},
		{`null`, String{}},
	}

	for _, tc := range tests {
		t.Run(tc.json, func(t *testing.T) {
			var got String
			require.NoError(t, json.Unmarshal([]byte(tc.json), &got))
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestInt64JSON(t *testing.T) {
	tests := []struct {
		json string
		want Int64
	}{
		{`4`, Int64{sql.NullInt64{Int64: 4, Valid: true}}},
		{`null`, Int64{}},
	}

	for _, tc := range tests {
		t.Run(tc.json, func(t *testing.T) {
			var got Int64
			require.NoError(t, json.Unmarshal([]byte(tc.json), &got))
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestTimeJSON(t *testing.T) {
	ts := time.Date(2024, time.May, 6, 12, 34, 56, 0, time.UTC)

	t.Run("parses RFC3339", func(t *testing.T) {
		var got Time
		require.NoError(t, json.Unmarshal([]byte(`"2024-05-06T12:34:56Z"`), &got))
		assert.Equal(t, Time{sql.NullTime{Time: ts, Valid: true}}, got)
		assert.Equal(t, "2024-05-06", got.Format())
	})

	t.Run("clears value on null", func(t *testing.T) {
		got := Time{sql.NullTime{Time: ts, Valid: true}}
		require.NoError(t, json.Unmarshal([]byte(`null`), &got))
		assert.Equal(t, Time{}, got)
		assert.Empty(t, got.Format())
	})

	t.Run("rejects invalid timestamp", func(t *testing.T) {
		var got Time
		assert.Error(t, json.Unmarshal([]byte(`"not-a-date"`), &got))
	})
}

package views

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFeedHeaderHelpers(t *testing.T) {
	tests := []struct {
		header string
		year   string
		month  string
	}{
		{header: "2024-05-May", year: "2024", month: "May"},
		{header: "0000-00-January", year: "0000", month: "January"},
		{header: "TBD", year: "", month: "TBD"},
		{header: "", year: "", month: ""},
		{header: "abc", year: "", month: "abc"},
		{header: "2024", year: "", month: "2024"},
		{header: "2024-05", year: "", month: "2024-05"},
		{header: "2024-05-", year: "", month: "2024-05-"},
	}

	for _, tc := range tests {
		t.Run(tc.header, func(t *testing.T) {
			assert.Equal(t, tc.year, headerYear(tc.header))
			assert.Equal(t, tc.month, headerMonth(tc.header))
		})
	}
}

package types

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAwardLinkToYear(t *testing.T) {
	a := Award{Year: "1991"}

	assert.Equal(t, "/awards/year/1991?type=academy-award", a.LinkToYear("academy-award"))
	assert.Equal(t, "/awards/year/1991?type=bafta", a.LinkToYear("bafta"))
}

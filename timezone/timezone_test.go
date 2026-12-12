package timezone

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestParse(t *testing.T) {
	assert.Equal(t, "Europe/Stockholm", Default.String())

	tests := []struct {
		name string
		want string
	}{
		{"America/New_York", "America/New_York"},
		{"UTC", "UTC"},
		// The browser hasn't named its time zone yet
		{"", Default.String()},
		{"Mars/Olympus_Mons", Default.String()},
		{"../../etc/passwd", Default.String()},
		// The server's own time zone, which isn't the viewer's
		{"Local", Default.String()},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, Parse(tc.name).String())
		})
	}
}

func TestFromContext(t *testing.T) {
	newYork, err := time.LoadLocation("America/New_York")
	assert.NoError(t, err)

	// A string key, since the middleware sets it with fiber's Locals and
	// fasthttp's context reads Locals back by string
	assert.Equal(t, Default, FromContext(context.Background()), "missing key")
	assert.Equal(t, newYork, FromContext(context.WithValue(context.Background(), Key, newYork))) //nolint:staticcheck
}

func TestIn(t *testing.T) {
	newYork, err := time.LoadLocation("America/New_York")
	assert.NoError(t, err)

	ctx := context.WithValue(context.Background(), Key, newYork) //nolint:staticcheck
	got := In(ctx, time.Date(2018, 6, 1, 2, 30, 0, 0, time.UTC))

	assert.Equal(t, "2018-05-31 22:30", got.Format("2006-01-02 15:04"))
}

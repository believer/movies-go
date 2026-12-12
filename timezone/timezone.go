// Package timezone is the viewer's time zone. The database holds times in
// UTC, and pages and forms show them in the time zone of the browser that
// views them.
package timezone

import (
	"context"
	"time"

	// The production image has no zoneinfo of its own
	_ "time/tzdata"
)

// Cookie holds the browser's time zone, an IANA name such as
// Europe/Stockholm. The layout's script sets it on every page.
const Cookie = "tz"

// Key is the Locals key the middleware sets the viewer's time zone under.
const Key = "TimeZone"

// Default is the time zone of a browser that hasn't named its own yet, on
// the first page it loads. The embedded tzdata always has it, so UTC is
// never used.
var Default = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Stockholm")

	if err != nil {
		return time.UTC
	}

	return loc
}()

// Parse returns the time zone called name, or Default for an empty or
// unknown name.
func Parse(name string) *time.Location {
	// LoadLocation reads "" as UTC and "Local" as the server's time zone
	if name == "" || name == "Local" {
		return Default
	}

	loc, err := time.LoadLocation(name)

	if err != nil {
		return Default
	}

	return loc
}

// FromContext returns the viewer's time zone, as the middleware set it, or
// Default without one. Components read it from the context they render in.
func FromContext(ctx context.Context) *time.Location {
	if loc, ok := ctx.Value(Key).(*time.Location); ok {
		return loc
	}

	return Default
}

// In returns t in the viewer's time zone.
func In(ctx context.Context, t time.Time) time.Time {
	return t.In(FromContext(ctx))
}

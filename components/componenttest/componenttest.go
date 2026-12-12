// Package componenttest renders templ components in tests and parses what
// they write, so a test asserts on elements and attributes.
package componenttest

import (
	"believer/movies/timezone"
	"bytes"
	"context"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/a-h/templ"
	"github.com/stretchr/testify/require"
)

// Option sets up the context a component renders in
type Option func(context.Context) context.Context

// LoggedIn renders the component for a logged-in user, as auth.Authenticated
// reads it. Without it the user is logged out.
func LoggedIn() Option {
	return func(ctx context.Context) context.Context {
		return context.WithValue(ctx, "IsAuthenticated", true) //nolint:staticcheck
	}
}

// TimeZone renders the component for a viewer in the time zone called name,
// as timezone.FromContext reads it. Without it the viewer is in
// timezone.Default.
func TimeZone(name string) Option {
	return func(ctx context.Context) context.Context {
		return context.WithValue(ctx, timezone.Key, timezone.Parse(name)) //nolint:staticcheck
	}
}

// Children passes children to the component, for its { children... }
func Children(children templ.Component) Option {
	return func(ctx context.Context) context.Context {
		return templ.WithChildren(ctx, children)
	}
}

// Text passes plain text as the component's children
func Text(text string) Option {
	return Children(templ.Raw(templ.EscapeString(text)))
}

// Render renders c and parses it. A fragment ends up in the document's body.
func Render(t testing.TB, c templ.Component, opts ...Option) *goquery.Document {
	t.Helper()

	ctx := context.Background()

	for _, opt := range opts {
		ctx = opt(ctx)
	}

	var buf bytes.Buffer
	require.NoError(t, c.Render(ctx, &buf))

	doc, err := goquery.NewDocumentFromReader(&buf)
	require.NoError(t, err)

	return doc
}

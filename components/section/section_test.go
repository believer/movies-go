package section

import (
	"bytes"
	"context"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLazy(t *testing.T) {
	var buf bytes.Buffer

	require.NoError(t, Lazy("/stats/streaks").Render(context.Background(), &buf))

	doc, err := goquery.NewDocumentFromReader(&buf)
	require.NoError(t, err)

	// An empty placeholder the section replaces once it loads
	el := doc.Find("body").Children()
	require.Equal(t, 1, el.Length())
	assert.Equal(t, "div", goquery.NodeName(el))
	assert.Empty(t, el.Children().Nodes)
	assert.Empty(t, el.Text())

	for attr, want := range map[string]string{
		"hx-get":     "/stats/streaks",
		"hx-trigger": "load",
		"hx-swap":    "outerHTML",
	} {
		got, _ := el.Attr(attr)
		assert.Equal(t, want, got, attr)
	}
}

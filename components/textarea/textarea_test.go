package textarea

import (
	"believer/movies/components/componenttest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTextarea(t *testing.T) {
	doc := componenttest.Render(t,
		Textarea(Props{Name: "review", Label: "Content", Value: "A <great> film"}),
		componenttest.Text("Review is private"),
	)

	area := doc.Find("textarea")
	require.Equal(t, 1, area.Length())
	assert.Equal(t, "review", area.AttrOr("name", ""))
	assert.Equal(t, "review", area.AttrOr("id", ""))
	// Escaped, so the value can't close the textarea
	assert.Equal(t, "A <great> film", area.Text())
	assert.Equal(t, "Content", doc.Find(`label[for="review"]`).Text())
	assert.Contains(t, doc.Find(".input").Text(), "Review is private")
}

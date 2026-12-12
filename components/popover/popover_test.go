package popover

import (
	"believer/movies/components/componenttest"
	"testing"

	"github.com/a-h/templ"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPopover(t *testing.T) {
	p := Popover(Props{
		Toggle:  templ.Raw(`<span class="toggle">Seen</span>`),
		Content: templ.Raw(`<a href="/movie/new">Add watch</a>`),
	})

	// A list of movies renders one per row, so each opens its own
	page := componenttest.Render(t, templ.Join(p, p))

	buttons := page.Find("button.popover-button")
	popovers := page.Find("div.popover[popover]")
	require.Equal(t, 2, buttons.Length())
	require.Equal(t, 2, popovers.Length())

	for i := range 2 {
		target := buttons.Eq(i).AttrOr("popovertarget", "")

		assert.NotEmpty(t, target)
		assert.Equal(t, target, popovers.Eq(i).AttrOr("id", ""))
		assert.Equal(t, 1, buttons.Eq(i).Find(".toggle").Length())
		assert.Equal(t, "/movie/new", popovers.Eq(i).Find("a").AttrOr("href", ""))
	}

	assert.NotEqual(t, popovers.Eq(0).AttrOr("id", ""), popovers.Eq(1).AttrOr("id", ""))
}

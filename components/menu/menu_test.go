package menu

import (
	"believer/movies/components/componenttest"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMenu(t *testing.T) {
	items := componenttest.Children(templ.Raw(`<button class="item">Delete</button>`))
	page := componenttest.Render(t, templ.Join(
		Menu(Props{ID: "friend-menu-5", Label: "Options for Robin"}),
		Menu(Props{ID: "friend-menu-7", Label: "Options for Alex"}),
	), items)

	toggles := page.Find("button.menu__toggle")
	menus := page.Find("div.menu[popover]")
	require.Equal(t, 2, toggles.Length())
	require.Equal(t, 2, menus.Length())

	// Each opens its own, by the ID it's given, so a page renders the same
	// every time
	for i, id := range []string{"friend-menu-5", "friend-menu-7"} {
		assert.Equal(t, id, toggles.Eq(i).AttrOr("popovertarget", ""))
		assert.Equal(t, id, menus.Eq(i).AttrOr("id", ""))
		assert.Equal(t, "button", toggles.Eq(i).AttrOr("type", ""))
		assert.Equal(t, 1, menus.Eq(i).Find("button.item").Length())
	}

	assert.Equal(t, "Options for Robin", toggles.Eq(0).AttrOr("aria-label", ""))
}

func TestItem(t *testing.T) {
	t.Run("a button sending its request", func(t *testing.T) {
		item := componenttest.Render(t, Item(ItemProps{
			Attrs: templ.Attributes{"hx-delete": "/friends/5", "hx-confirm": "Delete Robin?"},
		}), componenttest.Children(templ.Raw("Delete"))).Find(".menu__item")

		require.Equal(t, 1, item.Length())
		assert.True(t, item.Is(`button[type="button"]`))
		assert.Equal(t, "/friends/5", item.AttrOr("hx-delete", ""))
		assert.Equal(t, "Delete Robin?", item.AttrOr("hx-confirm", ""))
		assert.Equal(t, "Delete", strings.TrimSpace(item.Text()))
		assert.False(t, item.HasClass("menu__item--destructive"))
	})

	t.Run("a link to a page", func(t *testing.T) {
		item := componenttest.Render(t, Item(ItemProps{Href: "/movie/1/seen/2/edit"}),
			componenttest.Children(templ.Raw("Edit"))).Find(".menu__item")

		require.Equal(t, 1, item.Length())
		assert.True(t, item.Is("a"))
		assert.Equal(t, "/movie/1/seen/2/edit", item.AttrOr("href", ""))
	})

	t.Run("a destructive one", func(t *testing.T) {
		item := componenttest.Render(t, Item(ItemProps{Destructive: true}),
			componenttest.Children(templ.Raw("Delete"))).Find(".menu__item")

		assert.True(t, item.HasClass("menu__item--destructive"))
	})
}

package dialog

import (
	"believer/movies/components/componenttest"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDialog(t *testing.T) {
	page := componenttest.Render(t, Dialog(Props{ID: "edit-dialog-5", Title: "Interstellar"}),
		componenttest.Children(templ.Raw(`<form class="body"></form>`)))

	d := page.Find("dialog.dialog")
	require.Equal(t, 1, d.Length())
	assert.Equal(t, "edit-dialog-5", d.AttrOr("id", ""))
	assert.Equal(t, "any", d.AttrOr("closedby", ""))

	// Named by its title
	title := d.Find("h2")
	assert.Equal(t, "Interstellar", strings.TrimSpace(title.Text()))
	assert.Equal(t, title.AttrOr("id", "x"), d.AttrOr("aria-labelledby", "y"))

	// Closes without script, through a dialog form
	closeButton := d.Find(`form[method="dialog"] button.dialog__close`)
	require.Equal(t, 1, closeButton.Length())
	assert.Equal(t, "Close", closeButton.AttrOr("aria-label", ""))

	assert.Equal(t, 1, d.Find("form.body").Length())
}

func TestOpen(t *testing.T) {
	assert.Equal(t, templ.Attributes{"_": "on click call #edit-dialog-5.showModal()"}, Open("edit-dialog-5"))
}

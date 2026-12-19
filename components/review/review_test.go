package review

import (
	"believer/movies/components/componenttest"
	"believer/movies/types"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	public  = types.Review{ID: 7, Content: "Dreams within dreams"}
	private = types.Review{ID: 7, Content: "Dreams within dreams", Private: true}
)

func TestReview(t *testing.T) {
	for _, tc := range []struct {
		name     string
		review   types.Review
		loggedIn bool
		content  bool
		edit     bool
		add      bool
	}{
		{"a public review, logged out", public, false, true, false, false},
		{"a public review, logged in", public, true, true, true, false},
		{"a private review, logged out", private, false, false, false, false},
		{"a private review, logged in", private, true, true, true, false},
		{"no review, logged out", types.Review{}, false, false, false, false},
		{"no review, logged in", types.Review{}, true, false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var opts []componenttest.Option

			if tc.loggedIn {
				opts = append(opts, componenttest.LoggedIn())
			}

			doc := componenttest.Render(t, Review(tc.review, 456), opts...)

			assert.Equal(t, tc.content, strings.Contains(doc.Find("section").Text(), "Dreams within dreams"), "content")

			edit := doc.Find(`button:contains("Edit review")`)
			assert.Equal(t, tc.edit, edit.Length() == 1, "edit")

			if tc.edit {
				assert.Equal(t, "/review/7/edit?movieId=456", edit.AttrOr("hx-get", ""))
			}

			add := doc.Find(`button:contains("Add review")`)
			assert.Equal(t, tc.add, add.Length() == 1, "add")

			if tc.add {
				assert.Equal(t, "/review/new?movieId=456", add.AttrOr("hx-get", ""))
			}
		})
	}
}

func TestEditReview(t *testing.T) {
	t.Run("updates the review, or deletes it", func(t *testing.T) {
		f := componenttest.Render(t, EditReview(private, 456)).Find("form")

		require.Equal(t, 1, f.Length())
		assert.Equal(t, "/review/7?movieId=456", f.AttrOr("hx-put", ""))
		assert.Equal(t, "Dreams within dreams", f.Find(`textarea[name="review"]`).Text())
		assert.True(t, f.Find(`input[name="review_private"]`).Is("[checked]"))

		del := f.Find(".form__actions button[hx-delete]")
		assert.Equal(t, "/review/7?movieId=456", del.AttrOr("hx-delete", ""))
		assert.Equal(t, "button", del.AttrOr("type", ""))
	})

	t.Run("a public review leaves private unchecked", func(t *testing.T) {
		f := componenttest.Render(t, EditReview(public, 456)).Find("form")

		assert.False(t, f.Find(`input[name="review_private"]`).Is("[checked]"))
	})
}

func TestAddReview(t *testing.T) {
	doc := componenttest.Render(t, AddReview("456"))

	f := doc.Find("section form")
	require.Equal(t, 1, f.Length())
	assert.Equal(t, "/review/new?movieId=456", f.AttrOr("hx-post", ""))
	assert.Empty(t, f.Find(`textarea[name="review"]`).Text())
	assert.False(t, f.Find(`input[name="review_private"]`).Is("[checked]"))
	assert.Zero(t, f.Find("[hx-delete]").Length())

	// A rejected Review's message
	assert.Equal(t, 1, f.Find("#review-error[role='alert']").Length())
}

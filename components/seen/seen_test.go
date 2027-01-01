package seen

import (
	"believer/movies/components/componenttest"
	"believer/movies/types"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSeen(t *testing.T) {
	t.Run("a movie seen", func(t *testing.T) {
		doc := componenttest.Render(t, Seen(Props{ID: 456, ImdbId: "tt1375666", Seen: true}))

		assert.Equal(t, 1, doc.Find(".popover-button .seen").Length())
		assert.Zero(t, doc.Find(".unseen").Length())
		assert.Equal(t, "Seen", doc.Find(".seen-popover span").Text())
	})

	t.Run("a movie unseen", func(t *testing.T) {
		doc := componenttest.Render(t, Seen(Props{ID: 456, ImdbId: "tt1375666"}))

		assert.Equal(t, 1, doc.Find(".popover-button .unseen").Length())
		assert.Zero(t, doc.Find(".seen").Length())
		assert.Equal(t, "Unseen", doc.Find(".seen-popover span").Text())
	})

	t.Run("a logged-in user adds a Watch", func(t *testing.T) {
		doc := componenttest.Render(t, Seen(Props{ID: 456, ImdbId: "tt1375666"}), componenttest.LoggedIn())

		a := doc.Find(".seen-popover a")
		assert.Equal(t, "/movie/new?imdbId=tt1375666&id=456", a.AttrOr("href", ""))
	})

	t.Run("a logged-out user can't", func(t *testing.T) {
		assert.Zero(t, componenttest.Render(t, Seen(Props{ID: 456, ImdbId: "tt1375666"})).Find(".seen-popover a").Length())
	})
}

func TestMovieOthersSeen(t *testing.T) {
	t.Run("the average Rating of the users who've seen it", func(t *testing.T) {
		doc := componenttest.Render(t, MovieOthersSeen(MovieOthersSeenProps{
			ID:     456,
			Others: types.OthersStats{Seen: 3, AverageRating: 7.36},
		}))

		rating := doc.Find(".global-rating")
		require.Equal(t, 1, rating.Length())
		assert.Equal(t, "7.4 (3 users)", strings.Join(strings.Fields(rating.Text()), " "))
		assert.Equal(t, "/movie/456/seen/others", rating.AttrOr("hx-get", ""))
		// A Rating changed on the page updates it, replacing the whole DlItem wrapper
		assert.Equal(t, "closest .contents", rating.AttrOr("hx-target", ""))
		assert.Equal(t, "outerHTML", rating.AttrOr("hx-swap", ""))
		assert.Equal(t, "update-rating from:body", rating.AttrOr("hx-trigger", ""))
	})

	t.Run("one user", func(t *testing.T) {
		doc := componenttest.Render(t, MovieOthersSeen(MovieOthersSeenProps{
			ID:     456,
			Others: types.OthersStats{Seen: 1, AverageRating: 8},
		}))

		assert.Equal(t, "8.0 (1 user)", strings.Join(strings.Fields(doc.Find(".global-rating").Text()), " "))
	})

	t.Run("nothing when nobody has seen it", func(t *testing.T) {
		doc := componenttest.Render(t, MovieOthersSeen(MovieOthersSeenProps{ID: 456}))

		assert.Empty(t, doc.Find("body").Children().Nodes)
	})
}

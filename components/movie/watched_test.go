package movie

import (
	"believer/movies/components/componenttest"
	"believer/movies/types"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var inception = types.Movie{ID: 456, ImdbID: "tt1375666", Runtime: 148}

func playing(position float64) types.Movie {
	m := inception
	m.NowPlaying = true
	m.Position = position

	return m
}

func watches(n int) []WatchedAt {
	w := make([]WatchedAt, n)

	for i := range w {
		w[i] = WatchedAt{ID: i + 1, Date: time.Date(2024, 5, 1+i, 20, 30, 0, 0, time.UTC)}
	}

	return w
}

func renderWatched(t *testing.T, p WatchedProps, opts ...componenttest.Option) *goquery.Selection {
	t.Helper()

	section := componenttest.Render(t, Watched(p), opts...).Find("section")
	require.Equal(t, 1, section.Length())

	return section
}

func text(s *goquery.Selection) string {
	return strings.Join(strings.Fields(s.Text()), " ")
}

func TestNewWatchedProps(t *testing.T) {
	t.Run("a movie never watched", func(t *testing.T) {
		p := NewWatchedProps(inception, nil, true)

		assert.True(t, p.IsUnseen)
		assert.True(t, p.InWatchlist)
		assert.Nil(t, p.NowPlaying)
		assert.Equal(t, 456, p.ID)
		assert.Equal(t, "tt1375666", p.ImdbId)
	})

	t.Run("a movie watched and playing again", func(t *testing.T) {
		p := NewWatchedProps(playing(30), watches(1), false)

		assert.False(t, p.IsUnseen)
		require.NotNil(t, p.NowPlaying)
		assert.Equal(t, 30.0, p.NowPlaying.Position)
	})
}

func TestWatched(t *testing.T) {
	t.Run("lists the Watches without Friends when logged out", func(t *testing.T) {
		w := watches(2)
		w[1].Friends = types.WatchFriends{{Name: "Alice"}, {ID: 3, Name: "Bob"}}

		// The viewer's time zone is a day ahead of UTC's
		section := renderWatched(t, NewWatchedProps(inception, w, false), componenttest.TimeZone("Asia/Tokyo"))

		assert.Equal(t, "Watched (2)", text(section.Find("h2")))

		items := section.Find("ol > li")
		require.Equal(t, 2, items.Length())

		first := items.First().Find("time")
		assert.Equal(t, "2024-05-01T20:30:00Z", first.AttrOr("datetime", ""))
		assert.Equal(t, "2024-05-02 05:30 (Thursday)", first.AttrOr("title", ""))
		assert.Equal(t, "May 2, 2024", first.Text())
		assert.Zero(t, section.Find(".watched__secondary").Length())
		assert.NotContains(t, text(section), "Alice")
		assert.NotContains(t, text(section), "Bob")
	})

	// Its time is made up, and its date a stand-in
	t.Run("marks an approximate Watch, without a time", func(t *testing.T) {
		w := watches(2)
		w[1].ApproximateDate = true
		w[1].Friends = types.WatchFriends{{Name: "Alice"}}

		loggedIn := renderWatched(t, NewWatchedProps(inception, w, false), componenttest.LoggedIn()).Find("ol > li")
		require.Equal(t, 2, loggedIn.Length())

		approximate := loggedIn.Last()
		assert.Equal(t, "Approximate date", approximate.Find("time").AttrOr("title", ""))
		assert.Equal(t, "May 2, 2024", approximate.Find("time").Text())
		assert.Equal(t, []string{"Approximate date", "Alice"}, approximate.Find(".watched__secondary").Map(func(_ int, s *goquery.Selection) string {
			return text(s)
		}))

		exact := loggedIn.First()
		assert.Equal(t, "2024-05-01 22:30 (Wednesday)", exact.Find("time").AttrOr("title", ""))
		assert.NotContains(t, text(exact), "Approximate date")

		// Logged out, the approximate date still shows, without Friends
		loggedOut := renderWatched(t, NewWatchedProps(inception, w, false)).Find("ol > li")
		assert.Equal(t, []string{"Approximate date"}, loggedOut.Last().Find(".watched__secondary").Map(func(_ int, s *goquery.Selection) string {
			return text(s)
		}))
	})

	t.Run("a logged-in user sees Friends and follows a linked Friend to their Profile", func(t *testing.T) {
		w := watches(1)
		w[0].Friends = types.WatchFriends{{Name: "Alice"}, {ID: 3, Name: "Bob"}}

		section := renderWatched(t, NewWatchedProps(inception, w, false), componenttest.LoggedIn())

		links := section.Find(".watched__secondary a")
		require.Equal(t, 1, links.Length())
		assert.Equal(t, "/friend/bob-3", links.AttrOr("href", ""))
		assert.Equal(t, "Bob", text(links))
		// The raw text, so stray whitespace shows
		assert.Equal(t, "Alice, Bob", section.Find(".watched__secondary").Text())
	})

	t.Run("shows a Watch's Location only when logged in", func(t *testing.T) {
		w := watches(1)
		w[0].LocationID = 4
		w[0].Location = "Filmstaden"

		loggedOut := renderWatched(t, NewWatchedProps(inception, w, false))
		assert.Zero(t, loggedOut.Find(".watched__secondary").Length())
		assert.NotContains(t, text(loggedOut), "Filmstaden")

		loggedIn := renderWatched(t, NewWatchedProps(inception, w, false), componenttest.LoggedIn())
		secondary := loggedIn.Find(".watched__secondary")
		require.Equal(t, 1, secondary.Length())
		assert.Equal(t, "Filmstaden", secondary.Text())
		link := secondary.Find("a")
		require.Equal(t, 1, link.Length())
		assert.Equal(t, "/location/filmstaden-4", link.AttrOr("href", ""))
	})

	t.Run("joins Friends and Location on one line with a bullet", func(t *testing.T) {
		w := watches(1)
		w[0].Friends = types.WatchFriends{{Name: "Alice"}, {ID: 3, Name: "Bob"}}
		w[0].LocationID = 4
		w[0].Location = "Filmstaden"

		loggedIn := renderWatched(t, NewWatchedProps(inception, w, false), componenttest.LoggedIn())
		secondary := loggedIn.Find(".watched__secondary")
		require.Equal(t, 1, secondary.Length())
		assert.Equal(t, "Alice, Bob • Filmstaden", secondary.Text())

		links := secondary.Find("a")
		require.Equal(t, 2, links.Length())
		assert.Equal(t, "/friend/bob-3", links.Eq(0).AttrOr("href", ""))
		assert.Equal(t, "/location/filmstaden-4", links.Eq(1).AttrOr("href", ""))
	})

	t.Run("a logged-out user can't change them", func(t *testing.T) {
		section := renderWatched(t, NewWatchedProps(inception, watches(1), false))

		assert.Zero(t, section.Find("[hx-post], [hx-delete], .trailing").Length())
	})

	t.Run("a logged-in user adds, edits and deletes them", func(t *testing.T) {
		section := renderWatched(t, NewWatchedProps(inception, watches(2), false), componenttest.LoggedIn())

		add := section.Find(`.section__title button[hx-post]`)
		assert.Equal(t, "/movie/456/seen", add.AttrOr("hx-post", ""))
		assert.Equal(t, "Add new watch", text(add.Find(".content")))
		// Like other sections' buttons beside their title
		assert.True(t, add.Is("button.button.secondary"))

		// Editing and deleting a Watch wait in its menu
		second := section.Find("ol > li").Last()
		menu := second.Find(".menu[popover]")
		require.Equal(t, 1, menu.Length())
		assert.Equal(t, "Options for the Watch on "+text(second.Find("time")), second.Find(".menu__toggle").AttrOr("aria-label", ""))
		assert.Equal(t, "/movie/456/seen/2/edit", menu.Find(`a.menu__item:contains("Edit")`).AttrOr("href", ""))

		del := menu.Find("button.menu__item--destructive[hx-delete]")
		assert.Equal(t, "/movie/456/seen/2", del.AttrOr("hx-delete", ""))
		assert.Equal(t, "Delete this watch date?", del.AttrOr("hx-confirm", ""))
	})

	t.Run("a movie playing shows its progress first", func(t *testing.T) {
		section := renderWatched(t, NewWatchedProps(playing(37), watches(1), false), componenttest.LoggedIn())

		items := section.Find("ol > li")
		require.Equal(t, 2, items.Length())
		assert.Equal(t, "Currently watching", text(items.First().Find(".watched__primary")))
		assert.Equal(t, "37m 0s (25%)", text(items.First().Find(".watched__secondary")))

		del := items.First().Find("button[hx-delete]")
		assert.Equal(t, "/movie/456/now-playing", del.AttrOr("hx-delete", ""))
		assert.Equal(t, "Delete this in-progress watch?", del.AttrOr("hx-confirm", ""))
	})

	// A position can pass the runtime, which only counts whole minutes
	t.Run("progress past the runtime reads as done", func(t *testing.T) {
		section := renderWatched(t, NewWatchedProps(playing(150), nil, false))

		assert.Equal(t, "2h 28m (100%)", text(section.Find("li .watched__secondary")))
	})

	t.Run("a movie playing for the first time can get its first Watch", func(t *testing.T) {
		section := renderWatched(t, NewWatchedProps(playing(37), nil, false), componenttest.LoggedIn())

		assert.Equal(t, 1, section.Find("ol > li").Length())
		assert.Equal(t, "/movie/456/seen", section.Find(".section__title button[hx-post]").AttrOr("hx-post", ""))
	})

	t.Run("a movie never watched links to adding a Watch", func(t *testing.T) {
		section := renderWatched(t, NewWatchedProps(inception, nil, false), componenttest.LoggedIn())

		assert.Equal(t, "Watched", text(section.Find("h2")))
		assert.Zero(t, section.Find("ol").Length())
		// Adding a first Watch starts from the movie, not from a Watch
		assert.Zero(t, section.Find("[hx-post]").Length())

		empty := section.Find(".watched__in-watchlist")
		assert.Contains(t, text(empty), "No watches")
		assert.Equal(t, "/movie/new?imdbId=tt1375666&id=456", empty.Find(`a:contains("Add watch")`).AttrOr("href", ""))
		assert.Zero(t, empty.Find(`a[href="/watchlist"]`).Length())
	})

	t.Run("a movie never watched, logged out", func(t *testing.T) {
		section := renderWatched(t, NewWatchedProps(inception, nil, false))

		assert.Contains(t, text(section), "No watches")
		assert.Zero(t, section.Find("a").Length())
	})

	t.Run("a movie on the watchlist links to it", func(t *testing.T) {
		section := renderWatched(t, NewWatchedProps(inception, nil, true), componenttest.LoggedIn())

		empty := section.Find(".watched__in-watchlist")
		assert.Equal(t, "In watchlist", text(empty.Find(`a[href="/watchlist"]`)))
		assert.Equal(t, "/movie/new?imdbId=tt1375666&id=456", empty.Find(`a[title="Add watch"]`).AttrOr("href", ""))
		assert.NotContains(t, text(section), "No watches")
	})

	t.Run("a movie on the watchlist, logged out", func(t *testing.T) {
		section := renderWatched(t, NewWatchedProps(inception, nil, true))

		assert.Equal(t, 1, section.Find(`a[href="/watchlist"]`).Length())
		assert.Zero(t, section.Find(`a[title="Add watch"]`).Length())
	})
}

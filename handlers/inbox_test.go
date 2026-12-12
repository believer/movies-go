package handlers

import (
	"believer/movies/db/mocks"
	"believer/movies/timezone"
	"believer/movies/types"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type inboxTest struct {
	app     *fiber.App
	friends *mocks.MockFriendQuerier
}

func setupInboxApp(t *testing.T) inboxTest {
	t.Helper()

	it := inboxTest{friends: mocks.NewMockFriendQuerier(t)}
	it.app = fiber.New()

	it.app.Use(func(c *fiber.Ctx) error {
		c.Locals("UserId", "user-123")
		c.Locals("IsAuthenticated", true)
		// A day ahead of UTC at 20:00
		c.Locals(timezone.Key, timezone.Parse("Asia/Tokyo"))
		return c.Next()
	})

	InboxRoutes(it.app.Group("/inbox"), NewInboxHandler(it.friends))

	return it
}

func (it inboxTest) request(t *testing.T, method string, path string) (*http.Response, string) {
	t.Helper()

	resp, err := it.app.Test(httptest.NewRequest(method, path, nil))
	require.NoError(t, err)

	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return resp, string(b)
}

var robinAsks = types.LinkRequest{FriendID: 5, Name: "Robin", Username: "robin"}

var heatWithRobin = types.WatchSuggestion{
	ID:         9,
	MovieID:    7,
	Title:      "Heat",
	WatchedAt:  time.Date(2022, 6, 1, 20, 0, 0, 0, time.UTC),
	FriendID:   5,
	FriendName: "Robin",
}

func TestInbox(t *testing.T) {
	t.Run("lists the link requests and suggested Watches", func(t *testing.T) {
		it := setupInboxApp(t)
		loggedBefore := heatWithRobin
		loggedBefore.ID = 10
		loggedBefore.LoggedAt = sql.NullTime{Time: time.Date(2022, 5, 3, 20, 0, 0, 0, time.UTC), Valid: true}

		it.friends.On("GetLinkRequests", "user-123").Return([]types.LinkRequest{robinAsks}, nil)
		it.friends.On("GetWatchSuggestions", "user-123").Return([]types.WatchSuggestion{heatWithRobin, loggedBefore}, nil)

		resp, body := it.request(t, http.MethodGet, "/inbox")
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, body, "Robin (robin) wants to link with you")
		assert.Contains(t, body, `hx-post="/inbox/links/5"`)
		assert.Contains(t, body, `hx-delete="/inbox/links/5"`)

		assert.Contains(t, body, "Robin watched it with you on June 02, 2022")
		assert.Contains(t, body, `href="/movie/heat-7"`)
		assert.Contains(t, body, `href="/movie/new?suggestion=9"`)
		assert.Contains(t, body, `hx-delete="/inbox/suggestions/9"`)
		assert.Contains(t, body, "You logged it on May 04, 2022")
		assert.Equal(t, 1, strings.Count(body, "You logged it on"))
	})

	t.Run("says when nothing waits", func(t *testing.T) {
		it := setupInboxApp(t)
		it.friends.On("GetLinkRequests", "user-123").Return([]types.LinkRequest{}, nil)
		it.friends.On("GetWatchSuggestions", "user-123").Return([]types.WatchSuggestion{}, nil)

		_, body := it.request(t, http.MethodGet, "/inbox")
		assert.Equal(t, 2, strings.Count(body, "Nothing waiting"))
	})
}

func TestInboxCount(t *testing.T) {
	t.Run("links to the Inbox with what waits", func(t *testing.T) {
		it := setupInboxApp(t)
		it.friends.On("CountLinkRequests", "user-123").Return(2, nil)
		it.friends.On("CountWatchSuggestions", "user-123").Return(3, nil)

		_, body := it.request(t, http.MethodGet, "/inbox/count")
		assert.Contains(t, body, `href="/inbox"`)
		assert.Contains(t, body, `aria-label="Inbox, 5 waiting"`)
	})

	t.Run("is empty when nothing waits", func(t *testing.T) {
		it := setupInboxApp(t)
		it.friends.On("CountLinkRequests", "user-123").Return(0, nil)
		it.friends.On("CountWatchSuggestions", "user-123").Return(0, nil)

		resp, body := it.request(t, http.MethodGet, "/inbox/count")
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Empty(t, body)
	})
}

func TestInboxAcceptLink(t *testing.T) {
	t.Run("accepts and answers with the requests left", func(t *testing.T) {
		it := setupInboxApp(t)
		it.friends.On("AcceptLink", 5, "user-123").Return(nil)
		it.friends.On("GetLinkRequests", "user-123").Return([]types.LinkRequest{}, nil)

		resp, body := it.request(t, http.MethodPost, "/inbox/links/5")
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, body, `id="inbox-links"`)
		assert.Equal(t, "inbox-answered", resp.Header.Get("HX-Trigger"))
	})

	t.Run("doesn't find a request to someone else", func(t *testing.T) {
		it := setupInboxApp(t)
		it.friends.On("AcceptLink", 6, "user-123").Return(sql.ErrNoRows)

		resp, _ := it.request(t, http.MethodPost, "/inbox/links/6")
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestInboxDeclineLink(t *testing.T) {
	t.Run("declines and answers with the requests left", func(t *testing.T) {
		it := setupInboxApp(t)
		it.friends.On("DeclineLink", 5, "user-123").Return(nil)
		it.friends.On("GetLinkRequests", "user-123").Return([]types.LinkRequest{}, nil)

		resp, body := it.request(t, http.MethodDelete, "/inbox/links/5")
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, body, `id="inbox-links"`)
		assert.Equal(t, "inbox-answered", resp.Header.Get("HX-Trigger"))
	})

	t.Run("doesn't find a request to someone else", func(t *testing.T) {
		it := setupInboxApp(t)
		it.friends.On("DeclineLink", 6, "user-123").Return(sql.ErrNoRows)

		resp, _ := it.request(t, http.MethodDelete, "/inbox/links/6")
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestInboxDismissSuggestion(t *testing.T) {
	t.Run("dismisses and answers with the suggestions left", func(t *testing.T) {
		it := setupInboxApp(t)
		it.friends.On("DismissWatchSuggestion", 9, "user-123").Return(nil)
		it.friends.On("GetWatchSuggestions", "user-123").Return([]types.WatchSuggestion{}, nil)

		resp, body := it.request(t, http.MethodDelete, "/inbox/suggestions/9")
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, body, `id="inbox-suggestions"`)
		assert.Equal(t, "inbox-answered", resp.Header.Get("HX-Trigger"))
	})

	t.Run("doesn't find another user's", func(t *testing.T) {
		it := setupInboxApp(t)
		it.friends.On("DismissWatchSuggestion", 9, "user-123").Return(sql.ErrNoRows)

		resp, _ := it.request(t, http.MethodDelete, "/inbox/suggestions/9")
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

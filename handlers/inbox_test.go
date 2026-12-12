package handlers

import (
	"believer/movies/db/mocks"
	"believer/movies/types"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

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

func TestInbox(t *testing.T) {
	t.Run("lists the link requests", func(t *testing.T) {
		it := setupInboxApp(t)
		it.friends.On("GetLinkRequests", "user-123").Return([]types.LinkRequest{robinAsks}, nil)

		resp, body := it.request(t, http.MethodGet, "/inbox")
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, body, "Robin (robin) wants to link with you")
		assert.Contains(t, body, `hx-post="/inbox/links/5"`)
		assert.Contains(t, body, `hx-delete="/inbox/links/5"`)
	})

	t.Run("says when nothing waits", func(t *testing.T) {
		it := setupInboxApp(t)
		it.friends.On("GetLinkRequests", "user-123").Return([]types.LinkRequest{}, nil)

		_, body := it.request(t, http.MethodGet, "/inbox")
		assert.Contains(t, body, "Nothing waiting")
	})
}

func TestInboxCount(t *testing.T) {
	t.Run("links to the Inbox with what waits", func(t *testing.T) {
		it := setupInboxApp(t)
		it.friends.On("CountLinkRequests", "user-123").Return(2, nil)

		_, body := it.request(t, http.MethodGet, "/inbox/count")
		assert.Contains(t, body, `href="/inbox"`)
		assert.Contains(t, body, `aria-label="Inbox, 2 waiting"`)
	})

	t.Run("is empty when nothing waits", func(t *testing.T) {
		it := setupInboxApp(t)
		it.friends.On("CountLinkRequests", "user-123").Return(0, nil)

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
	})

	t.Run("doesn't find a request to someone else", func(t *testing.T) {
		it := setupInboxApp(t)
		it.friends.On("DeclineLink", 6, "user-123").Return(sql.ErrNoRows)

		resp, _ := it.request(t, http.MethodDelete, "/inbox/links/6")
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

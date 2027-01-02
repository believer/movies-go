package handlers

import (
	"believer/movies/db"
	"believer/movies/db/mocks"
	"believer/movies/timezone"
	"believer/movies/types"
	"database/sql"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type settingsTest struct {
	app       *fiber.App
	repo      *mocks.MockSettingsQuerier
	admins    *mocks.MockAdminQuerier
	friends   *mocks.MockFriendQuerier
	locations *mocks.MockLocationQuerier
	imports   *fakeImportService
}

func setupSettingsApp(t *testing.T) settingsTest {
	t.Helper()

	st := settingsTest{
		repo:      mocks.NewMockSettingsQuerier(t),
		admins:    mocks.NewMockAdminQuerier(t),
		friends:   mocks.NewMockFriendQuerier(t),
		locations: mocks.NewMockLocationQuerier(t),
		imports:   &fakeImportService{},
	}

	st.app = fiber.New()

	st.app.Use(func(c *fiber.Ctx) error {
		c.Locals("UserId", "user-123")
		c.Locals("IsAuthenticated", c.Cookies("token") != "")
		c.Locals(timezone.Key, timezone.Parse("Asia/Tokyo"))
		return c.Next()
	})

	SettingsRoutes(st.app.Group("/settings"), NewSettingsHandler(st.repo, st.admins, st.friends, st.locations, st.imports))

	return st
}

func (st settingsTest) request(t *testing.T, method string, path string, form url.Values) (*http.Response, string) {
	t.Helper()

	var body io.Reader

	if form != nil {
		body = strings.NewReader(form.Encode())
	}

	req := httptest.NewRequest(method, path, body)
	req.AddCookie(&http.Cookie{Name: "token", Value: "active"})

	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	resp, err := st.app.Test(req)
	require.NoError(t, err)

	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return resp, string(b)
}

var robin = types.Friend{ID: 5, Name: "Robin", Watches: 2}

func TestSettings(t *testing.T) {
	for _, tc := range []struct {
		name    string
		isAdmin bool
	}{
		{"authorized as an admin", true},
		{"authorized as a user", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := setupSettingsApp(t)
			st.repo.On("GetWatchProviders", "user-123").Return("Netflix,HBO Max,Apple TV Store,SVT Play", nil)
			st.admins.On("IsAdmin", "user-123").Return(tc.isAdmin, nil)
			st.friends.On("GetFriends", "user-123").Return([]types.Friend{
				{ID: 7, Name: "Alex"},
				robin,
				{ID: 8, Name: "Sam", Watches: 1, Username: "sam", Linked: true},
				{ID: 9, Name: "Kim", Username: "kim"},
			}, nil)
			st.locations.On("GetLocations", "user-123").Return([]types.Location{
				{ID: 1, Name: "Flight"},
				{ID: 2, Name: "Filmstaden", Watches: 1},
				{ID: 3, Name: "Home", Watches: 4},
			}, nil)

			resp, body := st.request(t, http.MethodGet, "/settings", nil)
			assert.Equal(t, http.StatusOK, resp.StatusCode)

			// Only admins get the link to the admin area
			assert.Equal(t, tc.isAdmin, strings.Contains(body, `href="/admin"`))

			// The providers are named as TMDB/JustWatch name them, and the
			// saved choices stay checked
			assert.Contains(t, body, `value="SVT Play" checked>`)
			assert.NotContains(t, body, `value="SVT"`)

			// Apple TV, the subscription, and Apple TV Store, to buy or rent,
			// are separate choices: saving one doesn't check the other
			assert.Contains(t, body, `value="Apple TV Store" checked>`)
			assert.Contains(t, body, `value="Apple TV">`)

			// Deleting says how many Watches lose the Friend
			assert.Contains(t, body, `value="Robin"`)
			assert.Contains(t, body, `hx-confirm="Delete Alex?"`)
			assert.Contains(t, body, `hx-confirm="Delete Robin? 2 Watches will no longer list them."`)
			assert.Contains(t, body, `hx-confirm="Delete Sam? 1 Watch will no longer list them."`)

			// A linked or asked Friend says so, and only the others can be
			// picked to link
			assert.Contains(t, body, "Linked to <a")
			assert.Contains(t, body, `href="/friend/sam-8">sam</a>`)
			assert.Contains(t, body, "Asked kim")
			assert.Contains(t, body, `hx-confirm="Unlink Sam from sam?"`)
			assert.Contains(t, body, `<option value="7">Alex</option>`)

			// With Friends, the form for a new one waits behind the
			// section's Add
			assert.Contains(t, body, `<div id="friends-add" hidden>`)
			assert.Contains(t, body, `aria-controls="friends-add" aria-expanded="false"`)
			assert.NotContains(t, body, `<option value="8">`)
			assert.NotContains(t, body, `<option value="9">`)

			// Locations delete confirmations match watch counts, and the add
			// form waits behind Add
			assert.Contains(t, body, `hx-confirm="Delete Flight?"`)
			assert.Contains(t, body, `hx-confirm="Delete Filmstaden? 1 Watch will no longer list it."`)
			assert.Contains(t, body, `hx-confirm="Delete Home? 4 Watches will no longer list it."`)
			assert.Contains(t, body, `<div id="locations-add" hidden>`)
			assert.Contains(t, body, `aria-controls="locations-add" aria-expanded="false"`)
		})
	}
}

// Without Friends, adding one is all there is to do, so the form shows and
// there's nothing to open it with
func TestSettingsWithoutFriends(t *testing.T) {
	st := setupSettingsApp(t)
	st.repo.On("GetWatchProviders", "user-123").Return("", nil)
	st.admins.On("IsAdmin", "user-123").Return(false, nil)
	st.friends.On("GetFriends", "user-123").Return([]types.Friend{}, nil)
	st.locations.On("GetLocations", "user-123").Return([]types.Location{}, nil)

	_, body := st.request(t, http.MethodGet, "/settings", nil)

	assert.Contains(t, body, "No friends yet")
	assert.Contains(t, body, `<div id="friends-add">`)
	assert.NotContains(t, body, `aria-controls="friends-add"`)

	assert.Contains(t, body, "No locations yet")
	assert.Contains(t, body, `<div id="locations-add">`)
	assert.NotContains(t, body, `aria-controls="locations-add"`)
}

func TestSettingsWatchProviders(t *testing.T) {
	// The form swaps itself for the answer, so the answer is the form alone:
	// with the rest of Settings, every form on the page took its place (#385)
	t.Run("saves and answers with the providers form alone", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.repo.On("UpdateWatchProviders", "user-123", "Netflix,HBO Max").Return(nil)

		resp, body := st.request(t, http.MethodPut, "/settings/watch-providers", url.Values{"providers": {"Netflix", "HBO Max"}})
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.True(t, strings.HasPrefix(body, "<form"), body)
		assert.Equal(t, 1, strings.Count(body, "<form"))
		assert.Contains(t, body, `value="Netflix" checked>`)
		assert.Contains(t, body, `value="Viaplay">`)

		// Picking a provider saves it: there's no button to press
		assert.Contains(t, body, `hx-trigger="change"`)
		assert.NotContains(t, body, `type="submit"`)
		assert.NotContains(t, body, `id="friends"`)
	})
}

func TestSettingsAddFriend(t *testing.T) {
	t.Run("adds the Friend and answers with the Friends", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.friends.On("AddFriend", "user-123", "Robin").Return(nil)
		st.friends.On("GetFriends", "user-123").Return([]types.Friend{robin}, nil)

		resp, body := st.request(t, http.MethodPost, "/settings/friends", url.Values{"name": {" Robin "}})
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, body, `id="friends"`)
		assert.Contains(t, body, `value="Robin"`)

		// The form stays open, to add another
		assert.Contains(t, body, `<div id="friends-add">`)
		assert.Contains(t, body, `aria-expanded="true"`)
	})

	t.Run("rejects a taken name", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.friends.On("AddFriend", "user-123", "robin").Return(db.ErrFriendNameTaken)

		resp, body := st.request(t, http.MethodPost, "/settings/friends", url.Values{"name": {"robin"}})
		assert.Equal(t, http.StatusConflict, resp.StatusCode)
		assert.Equal(t, "#friends-add-error", resp.Header.Get("HX-Retarget"))
		assert.Equal(t, "You already have a friend called robin", body)
	})

	t.Run("rejects a blank name", func(t *testing.T) {
		st := setupSettingsApp(t)

		resp, body := st.request(t, http.MethodPost, "/settings/friends", url.Values{"name": {"  "}})
		assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		assert.Equal(t, "#friends-add-error", resp.Header.Get("HX-Retarget"))
		assert.Equal(t, "Enter a friend's name", html.UnescapeString(body))
	})
}

func TestSettingsRenameFriend(t *testing.T) {
	t.Run("renames the Friend and answers with the Friends", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.friends.On("RenameFriend", 5, "user-123", "Robyn").Return(nil)
		st.friends.On("GetFriends", "user-123").Return([]types.Friend{{ID: 5, Name: "Robyn"}}, nil)

		resp, body := st.request(t, http.MethodPut, "/settings/friends/5", url.Values{"name": {"Robyn "}})
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, body, `value="Robyn"`)

		// Any other change closes the form for a new Friend
		assert.Contains(t, body, `<div id="friends-add" hidden>`)
		assert.Contains(t, body, `aria-expanded="false"`)
	})

	t.Run("rejects a taken name", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.friends.On("RenameFriend", 5, "user-123", "Alex").Return(db.ErrFriendNameTaken)

		resp, body := st.request(t, http.MethodPut, "/settings/friends/5", url.Values{"name": {"Alex"}})
		assert.Equal(t, http.StatusConflict, resp.StatusCode)
		assert.Equal(t, "#friends-rename-error", resp.Header.Get("HX-Retarget"))
		assert.Equal(t, "You already have a friend called Alex", body)
	})

	t.Run("rejects a blank name", func(t *testing.T) {
		st := setupSettingsApp(t)

		resp, body := st.request(t, http.MethodPut, "/settings/friends/5", url.Values{"name": {""}})
		assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		assert.Equal(t, "#friends-rename-error", resp.Header.Get("HX-Retarget"))
		assert.Equal(t, "Enter a friend's name", html.UnescapeString(body))
	})

	t.Run("doesn't find another user's Friend", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.friends.On("RenameFriend", 6, "user-123", "Robyn").Return(sql.ErrNoRows)

		resp, _ := st.request(t, http.MethodPut, "/settings/friends/6", url.Values{"name": {"Robyn"}})
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run("doesn't find an ID that isn't a number", func(t *testing.T) {
		st := setupSettingsApp(t)

		resp, _ := st.request(t, http.MethodPut, "/settings/friends/robin", url.Values{"name": {"Robyn"}})
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestSettingsDeleteFriend(t *testing.T) {
	t.Run("deletes the Friend and answers with the Friends", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.friends.On("DeleteFriend", 5, "user-123").Return(nil)
		st.friends.On("GetFriends", "user-123").Return([]types.Friend{}, nil)

		resp, body := st.request(t, http.MethodDelete, "/settings/friends/5", nil)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, body, `id="friends"`)
		assert.NotContains(t, body, "Robin")
	})

	t.Run("doesn't find another user's Friend", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.friends.On("DeleteFriend", 6, "user-123").Return(sql.ErrNoRows)

		resp, _ := st.request(t, http.MethodDelete, "/settings/friends/6", nil)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestSettingsLinkFriend(t *testing.T) {
	t.Run("asks the username and answers with the Friends", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.friends.On("RequestLink", 5, "user-123", "robin").Return(nil)
		st.friends.On("GetFriends", "user-123").Return([]types.Friend{{ID: 5, Name: "Robin", Username: "robin"}}, nil)

		resp, body := st.request(t, http.MethodPost, "/settings/friends/link", url.Values{"friend": {"5"}, "username": {" robin "}})
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, body, "Asked robin")
	})

	t.Run("rejects a username another Friend asked", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.friends.On("RequestLink", 5, "user-123", "robin").Return(db.ErrUsernameAsked)

		resp, body := st.request(t, http.MethodPost, "/settings/friends/link", url.Values{"friend": {"5"}, "username": {"robin"}})
		assert.Equal(t, http.StatusConflict, resp.StatusCode)
		assert.Equal(t, "#friends-link-error", resp.Header.Get("HX-Retarget"))
		assert.Equal(t, "robin is already linked to another friend, or has a pending request", body)
	})

	t.Run("rejects a blank username", func(t *testing.T) {
		st := setupSettingsApp(t)

		resp, body := st.request(t, http.MethodPost, "/settings/friends/link", url.Values{"friend": {"5"}, "username": {" "}})
		assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		assert.Equal(t, "Enter their username", body)
	})

	t.Run("rejects a missing Friend", func(t *testing.T) {
		st := setupSettingsApp(t)

		resp, body := st.request(t, http.MethodPost, "/settings/friends/link", url.Values{"username": {"robin"}})
		assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		assert.Equal(t, "Pick a friend to link", body)
	})

	t.Run("doesn't find another user's Friend", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.friends.On("RequestLink", 6, "user-123", "robin").Return(sql.ErrNoRows)

		resp, _ := st.request(t, http.MethodPost, "/settings/friends/link", url.Values{"friend": {"6"}, "username": {"robin"}})
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestSettingsUnlinkFriend(t *testing.T) {
	t.Run("unlinks and answers with the Friends", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.friends.On("Unlink", 5, "user-123").Return(nil)
		st.friends.On("GetFriends", "user-123").Return([]types.Friend{{ID: 5, Name: "Robin"}}, nil)

		resp, body := st.request(t, http.MethodDelete, "/settings/friends/5/link", nil)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, body, `value="Robin"`)
	})

	t.Run("doesn't find another user's Friend", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.friends.On("Unlink", 6, "user-123").Return(sql.ErrNoRows)

		resp, _ := st.request(t, http.MethodDelete, "/settings/friends/6/link", nil)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestSettingsAddLocation(t *testing.T) {
	t.Run("adds the Location and answers with the Locations", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.locations.On("AddLocation", "user-123", "Home").Return(nil)
		st.locations.On("GetLocations", "user-123").Return([]types.Location{{ID: 3, Name: "Home"}}, nil)

		resp, body := st.request(t, http.MethodPost, "/settings/locations", url.Values{"name": {" Home "}})
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, body, `id="locations"`)
		assert.Contains(t, body, `value="Home"`)

		// The form stays open, to add another
		assert.Contains(t, body, `<div id="locations-add">`)
		assert.Contains(t, body, `aria-expanded="true"`)
	})

	t.Run("rejects a taken name", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.locations.On("AddLocation", "user-123", "home").Return(db.ErrLocationNameTaken)

		resp, body := st.request(t, http.MethodPost, "/settings/locations", url.Values{"name": {"home"}})
		assert.Equal(t, http.StatusConflict, resp.StatusCode)
		assert.Equal(t, "#locations-add-error", resp.Header.Get("HX-Retarget"))
		assert.Equal(t, "You already have a location called home", body)
	})

	t.Run("rejects a blank name", func(t *testing.T) {
		st := setupSettingsApp(t)

		resp, body := st.request(t, http.MethodPost, "/settings/locations", url.Values{"name": {"  "}})
		assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		assert.Equal(t, "#locations-add-error", resp.Header.Get("HX-Retarget"))
		assert.Equal(t, "Enter a location name", body)
	})
}

func TestSettingsRenameLocation(t *testing.T) {
	t.Run("renames the Location and answers with the Locations", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.locations.On("RenameLocation", 3, "user-123", "Living room").Return(nil)
		st.locations.On("GetLocations", "user-123").Return([]types.Location{{ID: 3, Name: "Living room"}}, nil)

		resp, body := st.request(t, http.MethodPut, "/settings/locations/3", url.Values{"name": {"Living room "}})
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, body, `value="Living room"`)

		// Any other change closes the form for a new Location
		assert.Contains(t, body, `<div id="locations-add" hidden>`)
		assert.Contains(t, body, `aria-expanded="false"`)
	})

	t.Run("rejects a taken name", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.locations.On("RenameLocation", 3, "user-123", "Cinema").Return(db.ErrLocationNameTaken)

		resp, body := st.request(t, http.MethodPut, "/settings/locations/3", url.Values{"name": {"Cinema"}})
		assert.Equal(t, http.StatusConflict, resp.StatusCode)
		assert.Equal(t, "#locations-rename-error", resp.Header.Get("HX-Retarget"))
		assert.Equal(t, "You already have a location called Cinema", body)
	})

	t.Run("rejects a blank name", func(t *testing.T) {
		st := setupSettingsApp(t)

		resp, body := st.request(t, http.MethodPut, "/settings/locations/3", url.Values{"name": {""}})
		assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		assert.Equal(t, "#locations-rename-error", resp.Header.Get("HX-Retarget"))
		assert.Equal(t, "Enter a location name", body)
	})

	t.Run("doesn't find another user's Location", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.locations.On("RenameLocation", 6, "user-123", "Cinema").Return(sql.ErrNoRows)

		resp, _ := st.request(t, http.MethodPut, "/settings/locations/6", url.Values{"name": {"Cinema"}})
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run("doesn't find an ID that isn't a number", func(t *testing.T) {
		st := setupSettingsApp(t)

		resp, _ := st.request(t, http.MethodPut, "/settings/locations/home", url.Values{"name": {"Cinema"}})
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestSettingsDeleteLocation(t *testing.T) {
	t.Run("deletes the Location and answers with the Locations", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.locations.On("DeleteLocation", 3, "user-123").Return(nil)
		st.locations.On("GetLocations", "user-123").Return([]types.Location{}, nil)

		resp, body := st.request(t, http.MethodDelete, "/settings/locations/3", nil)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, body, `id="locations"`)
		assert.NotContains(t, body, "Home")
	})

	t.Run("doesn't find another user's Location", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.locations.On("DeleteLocation", 6, "user-123").Return(sql.ErrNoRows)

		resp, _ := st.request(t, http.MethodDelete, "/settings/locations/6", nil)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

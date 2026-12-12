package auth

import (
	"believer/movies/components/componenttest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsAuthenticated(t *testing.T) {
	children := componenttest.Text("Settings")

	t.Run("shows its children to a logged-in user", func(t *testing.T) {
		doc := componenttest.Render(t, IsAuthenticated(), children, componenttest.LoggedIn())

		assert.Equal(t, "Settings", doc.Text())
	})

	t.Run("hides them from a logged-out user", func(t *testing.T) {
		assert.Empty(t, componenttest.Render(t, IsAuthenticated(), children).Text())
	})
}

func TestIsNotAuthenticated(t *testing.T) {
	children := componenttest.Text("Login")

	t.Run("shows its children to a logged-out user", func(t *testing.T) {
		assert.Equal(t, "Login", componenttest.Render(t, IsNotAuthenticated(), children).Text())
	})

	t.Run("hides them from a logged-in user", func(t *testing.T) {
		doc := componenttest.Render(t, IsNotAuthenticated(), children, componenttest.LoggedIn())

		assert.Empty(t, doc.Text())
	})
}

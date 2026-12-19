package app

import (
	"compress/gzip"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A page goes out compressed to a client that accepts it, and as it is to
// one that doesn't
func TestCompressesResponses(t *testing.T) {
	page := strings.Repeat("<li>The Dark Knight</li>", 100)
	app := newApp()
	app.Get("/", func(c *fiber.Ctx) error {
		c.Type("html")

		return c.SendString(page)
	})

	t.Run("accepts gzip", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set(fiber.HeaderAcceptEncoding, "gzip")

		resp, err := app.Test(req)
		require.NoError(t, err)

		assert.Equal(t, "gzip", resp.Header.Get(fiber.HeaderContentEncoding))
		assert.Contains(t, resp.Header.Get(fiber.HeaderVary), fiber.HeaderAcceptEncoding)

		body, err := gzip.NewReader(resp.Body)
		require.NoError(t, err)

		decoded, err := io.ReadAll(body)
		require.NoError(t, err)

		assert.Equal(t, page, string(decoded))
	})

	t.Run("accepts none", func(t *testing.T) {
		resp, err := app.Test(httptest.NewRequest("GET", "/", nil))
		require.NoError(t, err)

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)

		assert.Empty(t, resp.Header.Get(fiber.HeaderContentEncoding))
		assert.Equal(t, page, string(body))
	})
}

// slowApp serves a request that waits for release, and closes started once
// the request is in flight
func slowApp(started chan<- struct{}, release <-chan struct{}) *fiber.App {
	app := newApp()
	app.Get("/slow", func(c *fiber.Ctx) error {
		close(started)
		<-release

		return c.SendString("saved")
	})

	return app
}

// On a stop signal the server stops taking connections, and the request in
// flight still gets its response
func TestServeFinishesRequestsInFlight(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	started, release := make(chan struct{}), make(chan struct{})
	stop, signal := context.WithCancel(context.Background())
	served := make(chan error, 1)

	go func() { served <- serve(stop, slowApp(started, release), ln, time.Second) }()

	type result struct {
		body string
		err  error
	}

	responses := make(chan result, 1)

	go func() {
		resp, err := http.Get("http://" + ln.Addr().String() + "/slow")

		if err != nil {
			responses <- result{err: err}
			return
		}

		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		responses <- result{string(body), err}
	}()

	<-started
	signal()

	// The listener closes while the request is still in flight
	assert.Eventually(t, func() bool {
		conn, err := net.Dial("tcp", ln.Addr().String())

		if err == nil {
			_ = conn.Close()
		}

		return err != nil
	}, time.Second, 10*time.Millisecond)

	close(release)

	response := <-responses
	require.NoError(t, response.err)
	assert.Equal(t, "saved", response.body)
	assert.NoError(t, <-served)
}

// A request that outlasts the timeout doesn't hold up the shutdown
func TestServeGivesUpAfterTimeout(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	started, release := make(chan struct{}), make(chan struct{})
	defer close(release)

	stop, signal := context.WithCancel(context.Background())
	served := make(chan error, 1)

	go func() { served <- serve(stop, slowApp(started, release), ln, 100*time.Millisecond) }()
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String() + "/slow")

		if err == nil {
			_ = resp.Body.Close()
		}
	}()

	<-started
	signal()

	select {
	case err := <-served:
		assert.ErrorIs(t, err, context.DeadlineExceeded)
	case <-time.After(2 * time.Second):
		t.Fatal("serve waited past its timeout")
	}
}

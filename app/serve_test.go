package app

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// slowServer runs serve on an app whose /slow waits for release
type slowServer struct {
	addr    string
	started chan struct{}      // closed once /slow is in flight
	release chan struct{}      // close to let /slow respond
	cancel  context.CancelFunc // the stop signal
	served  chan error         // what serve returned
}

func startSlowServer(t *testing.T, timeout time.Duration) *slowServer {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	stop, cancel := context.WithCancel(context.Background())
	s := &slowServer{
		addr:    ln.Addr().String(),
		started: make(chan struct{}),
		release: make(chan struct{}),
		cancel:  cancel,
		served:  make(chan error, 1),
	}

	app := newApp()
	app.Get("/slow", func(c *fiber.Ctx) error {
		close(s.started)
		<-s.release

		return c.SendString("saved")
	})

	go func() { s.served <- serve(stop, app, ln, timeout) }()

	return s
}

// get requests /slow and sends its body, or the error, once it ends
func (s *slowServer) get() <-chan string {
	bodies := make(chan string, 1)

	go func() {
		resp, err := http.Get("http://" + s.addr + "/slow")

		if err != nil {
			bodies <- err.Error()
			return
		}

		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)

		if err != nil {
			bodies <- err.Error()
			return
		}

		bodies <- string(body)
	}()

	return bodies
}

// On a stop signal the server stops taking connections, and the request in
// flight still gets its response
func TestServeFinishesRequestsInFlight(t *testing.T) {
	s := startSlowServer(t, time.Second)
	body := s.get()

	<-s.started
	s.cancel()

	// The listener closes while the request is still in flight
	assert.Eventually(t, func() bool {
		conn, err := net.Dial("tcp", s.addr)

		if err == nil {
			_ = conn.Close()
		}

		return err != nil
	}, time.Second, 10*time.Millisecond)

	close(s.release)

	assert.Equal(t, "saved", <-body)
	assert.NoError(t, <-s.served)
}

// A request that outlasts the timeout doesn't hold up the shutdown
func TestServeGivesUpAfterTimeout(t *testing.T) {
	s := startSlowServer(t, 100*time.Millisecond)
	defer close(s.release)

	s.get()

	<-s.started
	s.cancel()

	select {
	case err := <-s.served:
		assert.ErrorIs(t, err, context.DeadlineExceeded)
	case <-time.After(2 * time.Second):
		t.Fatal("serve waited past its timeout")
	}
}

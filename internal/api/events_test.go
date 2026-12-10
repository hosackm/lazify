package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// TestEvents_CloseHandshake verifies that cancelling the context makes Run
// close the WebSocket with a NormalClosure frame instead of dropping the
// TCP connection, which go-librespot would report as a read error (EOF).
func TestEvents_CloseHandshake(t *testing.T) {
	serverClosed := make(chan error, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		for {
			mt, _, err := c.ReadMessage()
			if mt == websocket.CloseMessage || err != nil {
				serverClosed <- err
				return
			}
		}
	}))
	defer srv.Close()

	events, err := NewEvents(srv.URL, "secret")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan struct{})
	go func() {
		defer close(runDone)
		events.Run(ctx)
	}()

	// Wait for the connection to be established (first Reconnected notice).
	select {
	case <-events.Reconnected:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for connection")
	}

	cancel()

	select {
	case <-runDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after context cancellation")
	}

	// By the time Run returns the close frame must have been written.
	select {
	case got := <-serverClosed:
		// A plain EOF (or any other error) means the client hung up
		// without a close frame: exactly what this test guards against.
		if !websocket.IsCloseError(got, websocket.CloseNormalClosure) {
			t.Fatalf("server did not see a normal closure: %v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("server never observed the close")
	}
}

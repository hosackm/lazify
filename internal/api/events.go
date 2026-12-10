package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// closeHandshakeTimeout bounds the attempt to send the WebSocket close
// frame when the subscription is shut down.
const closeHandshakeTimeout = time.Second

// Event is the JSON envelope used by the /events WebSocket stream.
type Event struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// Event type names emitted by go-librespot (daemon/api_server.go).
const (
	EventPlaying        = "playing"
	EventNotPlaying     = "not_playing"
	EventWillPlay       = "will_play"
	EventPaused         = "paused"
	EventActive         = "active"
	EventInactive       = "inactive"
	EventMetadata       = "metadata"
	EventVolume         = "volume"
	EventSeek           = "seek"
	EventStopped        = "stopped"
	EventRepeatTrack    = "repeat_track"
	EventRepeatContext  = "repeat_context"
	EventShuffleContext = "shuffle_context"
	EventPlaybackReady  = "playback_ready"
	EventPlaybackError  = "playback_error"
	EventCluster        = "cluster"
	EventQueue          = "queue"
)

// TrackChangeData is the payload of will_play/playing/paused/not_playing.
// Note that go-librespot does NOT include a playback position here; the
// consumer must resynchronize via GET /status (which includes
// track.position).
type TrackChangeData struct {
	ContextURI string `json:"context_uri"`
	URI        string `json:"uri"`
	// Resume is true when playing resumes from an existing position.
	Resume     bool   `json:"resume"`
	PlayOrigin string `json:"play_origin"`
}

// StoppedData is the payload of stopped events.
type StoppedData struct {
	PlayOrigin string `json:"play_origin"`
}

// SeekData is the payload of seek events.
type SeekData struct {
	ContextURI string `json:"context_uri"`
	URI        string `json:"uri"`
	Position   int64  `json:"position"`
	Duration   int64  `json:"duration"`
	PlayOrigin string `json:"play_origin"`
}

// PlaybackErrorData is the payload of playback_error events.
type PlaybackErrorData struct {
	ContextURI string `json:"context_uri"`
	URI        string `json:"uri"`
	PlayOrigin string `json:"play_origin"`
	Stage      string `json:"stage"`
	Kind       string `json:"kind"`
	Unplayable bool   `json:"unplayable"`
	Message    string `json:"message"`
}

// Events manages the /events WebSocket subscription.
//
// Run connects, decodes the envelope and pushes events into Events. When the
// connection drops it reconnects with a small backoff and signals the
// consumer through the Reconnected channel so it can refresh /status.
type Events struct {
	// Events receives decoded events; closed when Run returns.
	Events chan Event
	// Reconnected receives a notice every time the socket is (re)established.
	Reconnected chan struct{}

	url   string
	token string
}

// NewEvents derives the /events WebSocket URL from an HTTP base URL.
func NewEvents(base string, token string) (*Events, error) {
	u, err := url.Parse(base)
	if err != nil {
		return nil, fmt.Errorf("parse base url: %w", err)
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	}
	u.Path = strings.TrimSuffix(u.Path, "/") + "/events"
	return &Events{
		Events:      make(chan Event, 64),
		Reconnected: make(chan struct{}, 1),
		url:         u.String(),
		token:       token,
	}, nil
}

// Run blocks until ctx is cancelled, keeping the subscription alive. Before
// it returns the socket has been closed with a proper WebSocket close
// handshake (see closeSocket), so callers that want the daemon to see a
// clean disconnect must wait for Run to return before exiting.
func (e *Events) Run(ctx context.Context) {
	defer close(e.Events)

	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		err := e.stream(ctx)
		_ = err
		if ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff < 5*time.Second {
			backoff *= 2
		}
	}
}

func (e *Events) notifyReconnected() {
	select {
	case e.Reconnected <- struct{}{}:
	default:
	}
}

func (e *Events) stream(ctx context.Context) error {
	hdr := make(map[string][]string, 1)
	if e.token != "" {
		hdr["Authorization"] = []string{"Bearer " + e.token}
	}
	dialCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, _, err := websocket.DefaultDialer.DialContext(dialCtx, e.url, hdr)
	if err != nil {
		return fmt.Errorf("dial %s: %w", e.url, err)
	}
	defer conn.Close()

	// Announce every successful (re)connection so the consumer can
	// resynchronize. The very first connection counts too: the consumer
	// fetches its initial snapshot on this notice.
	e.notifyReconnected()

	// Stop the blocking read when ctx is cancelled. closeSocket sends the
	// close frame first so go-librespot logs a normal closure rather than
	// a read error; conn.Close() then unblocks ReadMessage. closed is
	// signalled when the helper is finished, so stream only returns once
	// the handshake is complete.
	done := make(chan struct{})
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		select {
		case <-ctx.Done():
			closeSocket(conn)
		case <-done:
		}
	}()
	defer func() {
		close(done)
		<-closed
	}()

	for {
		_, payload, err := conn.ReadMessage()
		if err != nil {
			select {
			case <-ctx.Done():
				return nil
			default:
			}
			return fmt.Errorf("read event: %w", err)
		}
		ev := Event{}
		if err := json.Unmarshal(payload, &ev); err != nil {
			// Ignore malformed lines rather than killing the stream.
			continue
		}
		select {
		case e.Events <- ev:
		case <-ctx.Done():
			return nil
		}
	}
}

// closeSocket closes a WebSocket connection the polite way: a close frame
// with status NormalClosure, then the TCP connection. Dropping the socket
// without the frame makes the server's read fail with EOF, which
// go-librespot reports as "websocket connection errored". WriteControl
// is safe to call while another goroutine is blocked in ReadMessage.
func closeSocket(conn *websocket.Conn) {
	_ = conn.WriteControl(
		websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
		time.Now().Add(closeHandshakeTimeout),
	)
	_ = conn.Close()
}

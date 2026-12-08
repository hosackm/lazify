# Player TUI Prototype

## Goal

Build a small Bubble Tea application that displays the current go-librespot playback state.

The TUI is a **client of the go-librespot daemon**, not the player itself. Playback must continue uninterrupted when the TUI is closed.

The first prototype is intentionally read-only. It should display:

- Album artwork
- Track title
- Artist name(s)
- Playback position
- Track duration
- A playback progress indicator

## Architecture

The application has three main responsibilities:

1. **HTTP client**: retrieves the initial player state and refreshes it when necessary.
2. **WebSocket client**: subscribes to go-librespot events and keeps the application state synchronized.
3. **Bubble Tea UI**: renders the current state and updates the playback clock.

Keep the API client and playback state independent of the Bubble Tea model so they can be tested separately.

## Startup sequence

1. Read the go-librespot API base URL from configuration or an environment variable, defaulting to `http://localhost:3678`.
2. Establish a WebSocket connection to `/events`.
3. Fetch the initial player state with `GET /status`.
4. Initialize the application model from the response.
5. Start the playback clock if the player is currently playing.
6. Render the player view.

Establishing the WebSocket before fetching the initial state avoids a gap in which a playback event could be missed. Process incoming events after applying the initial snapshot.

If the WebSocket disconnects, attempt to reconnect and refresh the HTTP status once connected.

## Player state

Maintain a small application-level state model:

- `TrackURI`
- `Title`
- `Artists`
- `Album`
- `AlbumCoverURL`
- `Position`
- `Duration`
- `IsPlaying`
- `IsPaused`
- `IsStopped`
- `LastPositionUpdate`

Represent position and duration as milliseconds.

`LastPositionUpdate` is the local time at which the position was last synchronized with the daemon. It is used to calculate the displayed playback position without continuously polling the API.

## Event handling

Subscribe to `/events` and decode messages using the JSON envelope:

`{"type": "...", "data": {...}}`

Handle these events initially:

| Event | Action |
|---|---|
| `metadata` | Update track metadata, artwork, position and duration |
| `playing` | Mark playback as active and refresh `/status` |
| `paused` | Mark playback as paused and refresh `/status` |
| `seek` | Update position and reset the position timestamp |
| `not_playing` | Mark the current track as no longer playing |
| `stopped` | Clear the active playback state |
| `playback_error` | Record and display the playback error |

The event stream does not provide periodic playback-position updates. The application must therefore calculate elapsed time locally.

Refreshing `/status` on `playing` and `paused` transitions is important because those events do not contain a precise playback position.

## Playback clock

Do not increment the position directly and treat it as authoritative. Instead, maintain a position anchor:

- `Position`: last known position in milliseconds
- `LastPositionUpdate`: local timestamp when that position was synchronized
- `IsPlaying`: whether the clock should advance

Calculate the displayed position as:

- If playing: `Position + elapsed time since LastPositionUpdate`
- If paused or stopped: `Position`

Use a Bubble Tea ticker (for example, every 250 ms or 500 ms) to trigger UI redraws.

The ticker only updates the displayed position. It does not make HTTP requests.

Whenever a new position is received from the API or a `metadata` or `seek` event, update the anchor and timestamp.

Clamp the displayed position to the track duration.

## Album artwork

Use the `AlbumCoverURL` supplied by go-librespot.

1. Fetch the image asynchronously.
2. Decode it into an image format supported by the terminal renderer.
3. Render it using the Kitty graphics protocol.
4. Keep image fetching and decoding outside the Bubble Tea update loop.
5. Cache the decoded image by URL to avoid unnecessary downloads.

For the initial prototype, target Kitty-compatible terminals such as Ghostty.

If artwork is unavailable or cannot be rendered, display a placeholder rather than failing the player view.

## UI layout

Keep the first screen deliberately simple.

Suggested layout:

```text
┌──────────────────────────────────────────────┐
│                                              │
│              [ Album Artwork ]               │
│                                              │
│              Track Title                     │
│              Artist Name                     │
│                                              │
│        1:24 ━━━━━━━━━━━●━━━━━━ 4:12          │
│                                              │
│                  PLAYING                     │
│                                              │
└──────────────────────────────────────────────┘
```

The layout should adapt to the available terminal dimensions. Avoid making the artwork or text dependent on a fixed terminal size.

## Suggested implementation structure

```text
cmd/
  player/
    main.go

internal/
  api/
    client.go
    status.go
    events.go

  player/
    state.go
    clock.go

  ui/
    model.go
    update.go
    view.go
    artwork.go
```

Keep the first implementation small. These files are a suggested separation of responsibilities, not a requirement to build a large abstraction layer.

## Implementation milestones

### 1. HTTP status

- [ ] Create a small HTTP client.
- [ ] Implement `GET /status`.
- [ ] Decode the response into a typed Go structure.
- [ ] Print the current track, artist, position and duration to the terminal.

### 2. WebSocket events

- [ ] Connect to `/events`.
- [ ] Decode the event envelope.
- [ ] Handle `metadata`, `playing`, `paused`, `seek` and `stopped`.
- [ ] Deliver events to Bubble Tea through messages.
- [ ] Reconnect when the connection drops.

### 3. Playback clock

- [ ] Implement the position-anchor calculation.
- [ ] Add a Bubble Tea ticker.
- [ ] Start and stop clock advancement based on playback state.
- [ ] Synchronize position after seeks and playback transitions.

### 4. Player view

- [ ] Display title and artist.
- [ ] Display playback position and duration.
- [ ] Render a progress bar.
- [ ] Display playing, paused and stopped states.

### 5. Album artwork

- [ ] Fetch artwork asynchronously.
- [ ] Decode the image.
- [ ] Render it using Kitty graphics protocol.
- [ ] Add a placeholder and basic caching.

## Prototype acceptance criteria

The prototype is complete when:

- [ ] Opening the TUI displays the currently playing track.
- [ ] Artwork, title and artist are displayed correctly.
- [ ] Playback position advances while playing.
- [ ] Playback position freezes when paused.
- [ ] Resuming playback starts the clock from the correct position.
- [ ] Seeking updates the progress indicator.
- [ ] Changing tracks updates the metadata and artwork.
- [ ] Closing the TUI does not interrupt playback.
- [ ] Reopening the TUI correctly reconstructs the current player state.

## Out of scope

For this prototype, do not implement:

- Playback controls
- Search or browsing
- Queue and context views
- Volume controls
- Persistence of TUI state
- Starting or stopping the go-librespot daemon

These can be added once the player view and event synchronization are reliable.

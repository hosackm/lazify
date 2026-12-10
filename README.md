# lazify

A read-only Spotify player TUI for [go-librespot](https://github.com/devgianlu/go-librespot),
implemented as a prototype of `plan/plan.md`. It is a **client** of the
daemon — closing the TUI never interrupts playback.

```
┌──────────────────────────────────────────┐
│           [ album artwork ]              │
│           Track Title                    │
│           Artist — Album                 │
│                                          │
│    1:24  ━━━━━━━━━━●━━━━━━━━  4:12       │
│              ▶ PLAYING                   │
└──────────────────────────────────────────┘
```

## Build & run

```sh
go build -o lazify ./cmd/lazify
./lazify                       # assumes go-librespot on http://localhost:3678
LAZIFY_URL=http://host:3678 ./lazify
./lazify -no-artwork
```

Optional: `LAZIFY_TOKEN` / `-token` for daemons with an auth token.

## Configuration

`~/.config/lazify/config.yml` (or `$XDG_CONFIG_HOME/lazify/config.yml`, or
`$LAZIFY_CONFIG`) mirrors the environment variables. Precedence:
**flags > environment > config file > defaults**.

```yaml
# go-librespot web API (same as LAZIFY_URL / LAZIFY_TOKEN)
url: http://localhost:3678
# token: secret

cache:
  dir: ~/.cache/lazify/artwork   # same as LAZIFY_CACHE_DIR
  size: 100MB                    # eviction limit; 0 disables. LAZIFY_CACHE_SIZE
  images: 16                     # decoded covers kept in memory

theme:                           # same as LAZIFY_THEME_* (which win)
  text: "253"                    # hex ("#cdd6f4") or ANSI 0-255 ("253")
  dim: "250"
  accent: "219"
  ok: "46"
  warn: "214"
  err: "196"
  box_edge: "243"
```

Theme roles: `text` (titles, the search query), `dim` (secondary text),
`accent` (progress bar, hint keys, image-protocol selection), `ok`/`warn`/
`err` (playback state), `box_edge` (borders).

## Architecture

- `internal/api` — HTTP client (`GET /status`) and the `/events` WebSocket
  subscription with automatic reconnect and a clean close on shutdown.
- `internal/artwork` — on-disk cache of album covers keyed by URL, with
  LRU size limiting.
- `internal/player` — playback state and the position-anchor clock
  (`Position` + `LastPositionUpdate`, displayed position derived, never
  incremented in place). Fully unit-tested.
- `internal/ui` — the Bubble Tea model, update loop, view and artwork
  rendering.

Startup follows the plan: the WebSocket is established **before** the
initial `GET /status`, and events that arrive before the snapshot are
queued so no transition is lost. On `playing`/`paused` the client
resynchronizes via `/status` because those events carry no precise
position; `seek`/`metadata` update the anchor directly. The 250 ms ticker
only redraws — it never makes requests.

## Artwork note (deviation from plan.md)

plan.md targets the Kitty graphics protocol. This prototype renders
artwork as truecolor upper-half blocks instead, for two reasons:

1. Neovim's `:terminal` (an explicit target for this tool) does **not**
   support the Kitty graphics protocol.
2. Embedding the large base64 payload of a Kitty APC sequence inside a
   Bubble Tea frame breaks terminal line-wrapping; doing it properly needs
   a custom renderer.

The half-block renderer works in Ghostty, Kitty, iTerm2, Alacritty and
Neovim alike. Images are fetched/decoded off the update loop and cached
by URL; a placeholder is shown while loading or when artwork is missing.

go-librespot does not cache or proxy artwork — `album_cover_url` is a
Spotify CDN URL (`https://i.scdn.co/image/<id>`) that the client downloads
itself — so lazify keeps covers in an on-disk cache and fetches each one
once. The raw bytes land in `$LAZIFY_CACHE_DIR`, or
`<user cache dir>/lazify/artwork` by default (`~/.cache/lazify/artwork` on
Linux, `~/Library/Caches/lazify/artwork` on macOS), bounded to
`LAZIFY_CACHE_SIZE` (default `256MB`; e.g. `100MB`, `1.5GB`, `0` for no
limit) with least-recently-used eviction. The in-memory cache of decoded
images is capped at 16 covers. `-no-artwork` skips all of it.

### Clean disconnect from the daemon

On quit lazify closes the `/events` WebSocket with a proper close frame
(status 1000) and waits for that to be written before exiting. Dropping the
TCP connection instead is what made go-librespot log
`websocket connection errored ... failed to read frame header: EOF`.
Note that go-librespot ≤ v0.10.8 still logs *any* client disconnect at error
level, even a normal one (`received close frame: status = StatusNormalClosure`);
that line is harmless and can only be silenced upstream, e.g. by treating
`websocket.CloseStatus(err) != -1` in `GetEvents` as a debug-level event.

## Neovim integration

The repo doubles as a Neovim plugin (`plugin/lazify.lua` + `lua/lazify/`).
With [lazy.nvim](https://github.com/folke/lazy.nvim):

```lua
{
  "hosackm/lazify",
  cmd = { "Lazify", "LazifyClose" },
  -- Downloads the prebuilt binary for your platform from GitHub
  -- Releases; falls back to `go build` if the download fails.
  build = function(plugin)
    loadfile(plugin.dir .. "/lua/lazify/install.lua")().install(plugin.dir)
  end,
  keys = { { "<leader>p", "<cmd>Lazify<cr>", desc = "Spotify player" } },
  opts = {},
  config = function(_, opts)
    require("lazify").setup(opts)
  end,
}
```

Releases contain `lazify-{goos}-{goarch}` binaries (darwin/linux ×
amd64/arm64) built by CI on every `v*` tag.

- `:Lazify` toggles a floating terminal running the TUI; `q` (in terminal
  mode) or `:LazifyClose` closes it. Any other way of closing the window
  also tears the job down (a `WinClosed` autocmd handles it).
- `build` downloads the release binary to `bin/lazify` inside the plugin;
  the plugin prefers that binary and falls back to `lazify` on `$PATH`.
- `opts` accepts `{ binary = ..., env = { LAZIFY_URL = ... }, theme = ... }`.
- **Theme passthrough**: on launch the plugin reads the active colorscheme
  (Normal, Comment, Special, Diagnostic*, FloatBorder) and exports it as
  `LAZIFY_THEME_*` environment variables; the TUI uses those colors so it
  matches Neovim. Re-map groups with `opts.theme` (role → group name or
  ordered fallback list), or export `LAZIFY_THEME_*` yourself when running
  the binary outside Neovim — unset variables keep the built-in palette.
- Closing the window signals the job; lazify catches
  `SIGHUP`/`SIGTERM`/`SIGINT`, exits cleanly and restores the terminal —
  go-librespot keeps playing untouched.

### Keys inside the TUI

| Key | Action |
|-----|--------|
| `space` | play/pause |
| `n`, `N` | next / previous track |
| `/` | search (tracks, albums, artists, playlists — `tab` cycles) |
| `enter` | in search: play tracks, or drill into albums/artists/playlists |
| `enter` | in a listing: play the track *within its context* — the album or playlist keeps playing after it |
| `esc` | pop the pane stack (listing → search → player) |
| `q`, `esc`, `ctrl+c` | quit (player pane) |

`space` maps to the daemon's `POST /player/playpause`; the UI flips
optimistically and the daemon's `playing`/`paused` event corrects it.
Note `q` closes the TUI — if you want `q` free for the TUI's own use,
remove the buffer mapping in `lua/lazify/init.lua` (it is marked with a
comment).

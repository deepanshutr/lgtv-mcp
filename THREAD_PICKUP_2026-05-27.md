# Thread pickup — 2026-05-27

## What shipped

Two commits, both pushed to `origin/main`:

- `8ffffdc` — Feat: tv_app_close, tv_sound_output, tv_playback + extend tv_launch_app
- `7717829` — Feat: tv_pointer_move + tv_pointer_click MCP tools

Result: **tool count is now 16** (was 11).

| New tool | Wraps |
|---|---|
| `tv_app_close` | `POST /app/close` (param: `id` — NOT `app_id`) |
| `tv_sound_output` | `POST /sound_output {"output": ...}` |
| `tv_playback` | `GET /playback` |
| `tv_pointer_move` | `POST /pointer/move {dx,dy}` |
| `tv_pointer_click` | `POST /pointer/click` |
| `tv_launch_app` (extended) | `POST /app/launch` now also accepts `content_id` / `params` / `post_launch_delay_ms` / `post_keys` |

Verified via stdio MCP `initialize` + `tools/list`. Live curl traces confirmed against the running daemon.

## Schema corrections that bit us

The daemon's `AppReq` field is `id`, NOT `app_id`. Earlier docs and memory entries were wrong. The MCP wrappers and `lgtv-cli/scripts/lgtv-display` are now correct.

Power-off endpoint is `POST /power/off`, NOT `/power_off`. Same source of confusion. The Go client (`internal/core/client.go:59`) was already correct; only docs and the `lgtv-display` script needed fixing.

## Install gotcha

`cp` to `~/.local/bin/lgtv-mcp` failed with "Text file busy" because long-running Claude / MCP consumers hold the binary mmap'd. Use `install -m 0755 src dst` — atomic unlink+rename keeps existing processes happy on the now-orphan inode while new ones pick up the new file.

## State of running consumers

After install:

- 6 long-running Claude sessions are still mmap'd to the OLD binary (`readlink /proc/<pid>/exe` shows `(deleted)`).
- They will continue to expose 11 tools for their session lifetime.
- Restart `claude` (or whichever Claude session you want to upgrade) to pick up the 16-tool list.
- A fresh `claude mcp list` call already spawns lgtv-mcp using the new binary, confirmed working.

## Resume incantation

```bash
cd ~/github.com/deepanshutr/lgtv-mcp
unset GOROOT && export GOPROXY=https://proxy.golang.org,direct
go build ./...
go test ./...
go vet ./...
# Drop-in install for running consumers:
install -m 0755 ~/go/bin/lgtv-mcp ~/.local/bin/lgtv-mcp
# Smoke test:
printf '%s\n%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"smoke","version":"0"}}}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}' \
  | ~/.local/bin/lgtv-mcp 2>/dev/null
```

## Open follow-ups (not blocking, just ideas)

- Macros wiring new tools into orchctl-v2 `/tv` subcommands (movie-mode, late-mode, `/yt <id>` Telegram → TV). ~80 lines + 1 test file.
- PulseAudio ↔ TV ARC volume sync (`pactl subscribe` → `tv_set_volume`).
- The 6 stale-mmap consumers will self-resolve on their own restart cycles; nothing to chase.

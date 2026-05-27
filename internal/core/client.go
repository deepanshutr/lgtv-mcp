// Package core is a small HTTP client for the lgtv-core daemon.
// Intentional duplicate of lgtv-cli/internal/core — keeps lgtv-mcp self-contained.
package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client struct {
	BaseURL    string
	HTTPClient *http.Client
}

func New(baseURL string) *Client {
	return &Client{
		BaseURL:    baseURL,
		HTTPClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, rdr)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("call %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("call %s %s: status %d: %s", method, path, resp.StatusCode, string(data))
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

func (c *Client) Wake(ctx context.Context) error    { return c.do(ctx, "POST", "/wake", nil, nil) }
func (c *Client) PowerOff(ctx context.Context) error { return c.do(ctx, "POST", "/power/off", nil, nil) }

func (c *Client) State(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	return out, c.do(ctx, "GET", "/state", nil, &out)
}

func (c *Client) VolumeAbsolute(ctx context.Context, level int) error {
	return c.do(ctx, "POST", "/volume", map[string]any{"level": level}, nil)
}
func (c *Client) VolumeDelta(ctx context.Context, delta int) error {
	return c.do(ctx, "POST", "/volume", map[string]any{"delta": delta}, nil)
}
func (c *Client) Mute(ctx context.Context, on bool) error {
	return c.do(ctx, "POST", "/mute", map[string]any{"on": on}, nil)
}
// PostKey is a single remote-control key press scheduled after a launch.
// Mirrors the daemon's PostKey schema.
type PostKey struct {
	Name    string `json:"name"`
	AfterMS int    `json:"after_ms,omitempty"`
}

// LaunchAppOpts are optional deep-link extras for /app/launch.
// All fields are optional; any combination is passed through verbatim
// to the daemon, which forwards to aiowebostv's helpers and schedules
// any PostKeys after PostLaunchDelayMS.
type LaunchAppOpts struct {
	ContentID         string         // app-specific deep-link key (e.g. YouTube video ID)
	Params            map[string]any // arbitrary params payload (e.g. {"contentTarget": "..."})
	PostLaunchDelayMS int            // wait this many ms after launch before sending PostKeys
	PostKeys          []PostKey      // remote keys to press after the launch (e.g. ENTER to dismiss a profile screen)
}

func (c *Client) LaunchApp(ctx context.Context, id string, opts *LaunchAppOpts) error {
	body := map[string]any{"id": id}
	if opts != nil {
		if opts.ContentID != "" {
			body["content_id"] = opts.ContentID
		}
		if opts.Params != nil {
			body["params"] = opts.Params
		}
		if opts.PostLaunchDelayMS > 0 {
			body["post_launch_delay_ms"] = opts.PostLaunchDelayMS
		}
		if len(opts.PostKeys) > 0 {
			body["post_keys"] = opts.PostKeys
		}
	}
	return c.do(ctx, "POST", "/app/launch", body, nil)
}

// CloseApp closes a running app on the TV. If id is empty the daemon attempts
// to close the foreground app; the TV returns "403 access denied" when there
// is no closable foreground (e.g. already on the home dashboard or on an HDMI
// input), and that error is surfaced verbatim.
func (c *Client) CloseApp(ctx context.Context, id string) error {
	return c.do(ctx, "POST", "/app/close", map[string]any{"id": id}, nil)
}

// SoundOutput switches the TV's active audio sink. Valid values per the
// daemon include tv_speaker, external_arc, external_optical, bt_soundbar,
// headphone, tv_external_speaker; the daemon passes the string straight
// through so any value WebOS accepts will work.
func (c *Client) SoundOutput(ctx context.Context, output string) error {
	return c.do(ctx, "POST", "/sound_output", map[string]any{"output": output}, nil)
}

// Playback reports current foreground media, audio state, and current app id.
// On CX-era firmware media_foreground may come back as an error object
// ({"error": "404 no such service or method", ...}) while the overall HTTP
// response stays 200 — the caller should surface it as-is.
func (c *Client) Playback(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	return out, c.do(ctx, "GET", "/playback", nil, &out)
}
func (c *Client) PressKey(ctx context.Context, name string) error {
	return c.do(ctx, "POST", "/key", map[string]any{"name": name}, nil)
}

func (c *Client) PointerMove(ctx context.Context, dx, dy int) error {
	return c.do(ctx, "POST", "/pointer/move", map[string]any{"dx": dx, "dy": dy}, nil)
}

func (c *Client) PointerClick(ctx context.Context) error {
	return c.do(ctx, "POST", "/pointer/click", nil, nil)
}

// YoutubePair exchanges a 12-digit TV pairing code (from YouTube on TV →
// Settings → Link with TV code) for a permanent paired Lounge session.
// One-time setup; the daemon persists credentials at
// ~/.config/lgtv/youtube_lounge.json and reuses them for every Play call.
func (c *Client) YoutubePair(ctx context.Context, pairingCode string) (map[string]any, error) {
	var out map[string]any
	return out, c.do(ctx, "POST", "/youtube/pair", map[string]any{"pairing_code": pairingCode}, &out)
}

// YoutubePlay plays a YouTube video on the paired TV. Requires prior pairing
// (returns an error like "not paired" otherwise). The video_id is the
// 11-character YouTube ID (the `v=` query param), e.g. "jNQXAC9IVRw".
func (c *Client) YoutubePlay(ctx context.Context, videoID string, startTimeS int) error {
	return c.do(ctx, "POST", "/youtube/play",
		map[string]any{"video_id": videoID, "start_time_s": startTimeS}, nil)
}

// YoutubeStatus reports whether the daemon has cached Lounge pairing
// credentials and what the cached screen/device IDs look like.
func (c *Client) YoutubeStatus(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	return out, c.do(ctx, "GET", "/youtube/status", nil, &out)
}

// Package tools registers MCP tools against an mcp-go server.
package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/deepanshutr/lgtv-mcp/internal/core"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// Register attaches all TV-control tools to the server.
func Register(s *server.MCPServer, client *core.Client) {
	s.AddTool(mcp.NewTool("tv_wake",
		mcp.WithDescription("Wake the TV from standby. Sends a Wake-on-LAN magic packet and waits for the TV to be reachable. Use this first if the TV may be off."),
	), wrap(func(ctx context.Context, _ mcp.CallToolRequest) (string, error) {
		if err := client.Wake(ctx); err != nil {
			return "", err
		}
		return "TV is awake.", nil
	}))

	s.AddTool(mcp.NewTool("tv_power_off",
		mcp.WithDescription("Put the TV into standby."),
	), wrap(func(ctx context.Context, _ mcp.CallToolRequest) (string, error) {
		if err := client.PowerOff(ctx); err != nil {
			return "", err
		}
		return "TV is now off.", nil
	}))

	s.AddTool(mcp.NewTool("tv_state",
		mcp.WithDescription("Get the current TV state: volume, mute, current app, available apps, available inputs."),
	), wrap(func(ctx context.Context, _ mcp.CallToolRequest) (string, error) {
		s, err := client.State(ctx)
		if err != nil {
			return "", err
		}
		b, _ := json.MarshalIndent(s, "", "  ")
		return string(b), nil
	}))

	s.AddTool(mcp.NewTool("tv_set_volume",
		mcp.WithDescription("Set the TV volume to an absolute level (0-100)."),
		mcp.WithNumber("level", mcp.Required(), mcp.Description("Volume level, 0-100")),
	), wrap(func(ctx context.Context, req mcp.CallToolRequest) (string, error) {
		level, err := req.RequireInt("level")
		if err != nil {
			return "", err
		}
		if err := client.VolumeAbsolute(ctx, level); err != nil {
			return "", err
		}
		return fmt.Sprintf("Volume set to %d.", level), nil
	}))

	s.AddTool(mcp.NewTool("tv_volume_delta",
		mcp.WithDescription("Change the TV volume by a relative amount (positive or negative)."),
		mcp.WithNumber("delta", mcp.Required(), mcp.Description("Volume delta (e.g. -3 to lower by 3 steps)")),
	), wrap(func(ctx context.Context, req mcp.CallToolRequest) (string, error) {
		delta, err := req.RequireInt("delta")
		if err != nil {
			return "", err
		}
		if err := client.VolumeDelta(ctx, delta); err != nil {
			return "", err
		}
		return fmt.Sprintf("Volume changed by %+d.", delta), nil
	}))

	s.AddTool(mcp.NewTool("tv_mute",
		mcp.WithDescription("Mute or unmute the TV."),
		mcp.WithBoolean("on", mcp.Required(), mcp.Description("true to mute, false to unmute")),
	), wrap(func(ctx context.Context, req mcp.CallToolRequest) (string, error) {
		on, err := req.RequireBool("on")
		if err != nil {
			return "", err
		}
		if err := client.Mute(ctx, on); err != nil {
			return "", err
		}
		if on {
			return "Muted.", nil
		}
		return "Unmuted.", nil
	}))

	s.AddTool(mcp.NewTool("tv_launch_app",
		mcp.WithDescription("Launch an app on the TV by app ID. Use tv_state to see available app IDs. Optionally deep-link into a specific piece of content via `content_id` (e.g. a YouTube video ID like 'dQw4w9WgXcQ') or `content_target` (a deep-link URL such as 'https://www.youtube.com/tv?v=...' for the YouTube app, or any URL for the 'com.webos.app.browser' app). Pass `params` for arbitrary launch params the target app understands; `post_launch_delay_ms` + `post_keys` to chain remote-key presses after the launch lands (e.g. press ENTER to dismiss a profile picker)."),
		mcp.WithString("id", mcp.Required(), mcp.Description("App ID, e.g. 'netflix' or 'youtube.leanback.v4'")),
		mcp.WithString("content_id", mcp.Description("Optional deep-link content key for the target app (YouTube: video ID; Netflix: title ID)")),
		mcp.WithString("content_target", mcp.Description("Optional deep-link URL. Sent as params.contentTarget — used by YouTube and the LG browser. Ignored if `params` is also provided")),
		mcp.WithObject("params", mcp.Description("Optional arbitrary launch params object, passed through verbatim to the daemon (e.g. {\"contentTarget\":\"https://...\"}). Overrides content_target when both are set.")),
		mcp.WithNumber("post_launch_delay_ms", mcp.Description("Optional ms to wait after the launch call before sending post_keys. Use for apps that need time to render a profile/welcome screen. Max 30000.")),
		mcp.WithArray("post_keys",
			mcp.Description("Optional list of remote-control key presses to send after the launch. Each item is {name: string, after_ms?: int} where name is a key like ENTER/UP/DOWN/HOME and after_ms is an additional delay before that key (in addition to post_launch_delay_ms before the first one)."),
			mcp.Items(map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":     map[string]any{"type": "string"},
					"after_ms": map[string]any{"type": "integer", "minimum": 0, "maximum": 30000},
				},
				"required":             []string{"name"},
				"additionalProperties": false,
			}),
		),
	), wrap(func(ctx context.Context, req mcp.CallToolRequest) (string, error) {
		id, err := req.RequireString("id")
		if err != nil {
			return "", err
		}
		opts := &core.LaunchAppOpts{
			ContentID:         req.GetString("content_id", ""),
			PostLaunchDelayMS: req.GetInt("post_launch_delay_ms", 0),
		}
		if p := req.GetArguments()["params"]; p != nil {
			if m, ok := p.(map[string]any); ok && len(m) > 0 {
				opts.Params = m
			}
		}
		if opts.Params == nil {
			if target := req.GetString("content_target", ""); target != "" {
				opts.Params = map[string]any{"contentTarget": target}
			}
		}
		if raw := req.GetArguments()["post_keys"]; raw != nil {
			if list, ok := raw.([]any); ok {
				for _, item := range list {
					m, ok := item.(map[string]any)
					if !ok {
						continue
					}
					name, _ := m["name"].(string)
					if name == "" {
						continue
					}
					pk := core.PostKey{Name: name}
					switch v := m["after_ms"].(type) {
					case float64:
						pk.AfterMS = int(v)
					case int:
						pk.AfterMS = v
					case int64:
						pk.AfterMS = int(v)
					}
					opts.PostKeys = append(opts.PostKeys, pk)
				}
			}
		}
		if opts.ContentID == "" && opts.Params == nil && opts.PostLaunchDelayMS == 0 && len(opts.PostKeys) == 0 {
			opts = nil
		}
		if err := client.LaunchApp(ctx, id, opts); err != nil {
			return "", err
		}
		return "Launched " + id + ".", nil
	}))

	s.AddTool(mcp.NewTool("tv_app_close",
		mcp.WithDescription("Close a running app on the TV. Pass the app's id (e.g. 'netflix') to close that specific app; pass an empty string (or omit `id`) to close whatever app is currently in the foreground. Returns a 'detail: 403 access denied' error from the TV when there is no app to close — e.g. the TV is already on its home dashboard or on an HDMI input. That is the expected idle-state response, not a daemon bug."),
		mcp.WithString("id", mcp.Description("App ID to close (e.g. 'netflix'). Omit or pass an empty string to close the foreground app.")),
	), wrap(func(ctx context.Context, req mcp.CallToolRequest) (string, error) {
		id := req.GetString("id", "")
		if err := client.CloseApp(ctx, id); err != nil {
			return "", err
		}
		if id == "" {
			return "Closed foreground app.", nil
		}
		return "Closed " + id + ".", nil
	}))

	s.AddTool(mcp.NewTool("tv_sound_output",
		mcp.WithDescription("Switch the TV's active audio output. Valid values: 'tv_speaker' (built-in speakers), 'external_arc' (HDMI-ARC receiver/soundbar), 'external_optical' (S/PDIF), 'bt_soundbar' (paired Bluetooth audio), 'headphone' (3.5mm), 'tv_external_speaker' (Optical+TV simultaneous), and on some firmwares 'lineout', 'tv_speaker_headphone', 'tv_external_arc'. Gotcha: switching TO 'external_arc' resets the TV's volume to ~15, so re-set volume afterwards if needed."),
		mcp.WithString("output", mcp.Required(), mcp.Description("Target sound output (e.g. 'tv_speaker', 'external_arc', 'bt_soundbar').")),
	), wrap(func(ctx context.Context, req mcp.CallToolRequest) (string, error) {
		output, err := req.RequireString("output")
		if err != nil {
			return "", err
		}
		if err := client.SoundOutput(ctx, output); err != nil {
			return "", err
		}
		return "Sound output set to " + output + ".", nil
	}))

	s.AddTool(mcp.NewTool("tv_playback",
		mcp.WithDescription("Report current playback state: media_foreground (foreground media item, if any), audio_status (volume/mute/sound-output snapshot), and current_app_id. On CX-era WebOS firmware the 'media_foreground' field may come back as an error object like {\"error\":\"404 no such service or method\", ...} while the rest of the response is valid — surface and interpret it as 'no media foreground available on this firmware', not a tool failure."),
	), wrap(func(ctx context.Context, _ mcp.CallToolRequest) (string, error) {
		out, err := client.Playback(ctx)
		if err != nil {
			return "", err
		}
		b, _ := json.MarshalIndent(out, "", "  ")
		return string(b), nil
	}))

	s.AddTool(mcp.NewTool("tv_press_key",
		mcp.WithDescription("Press a remote-control key. Valid names: HOME, BACK, MENU, UP, DOWN, LEFT, RIGHT, ENTER, EXIT, PLAY, PAUSE, STOP, RED, GREEN, YELLOW, BLUE."),
		mcp.WithString("name", mcp.Required(), mcp.Description("Key name (e.g. HOME, BACK, UP)")),
	), wrap(func(ctx context.Context, req mcp.CallToolRequest) (string, error) {
		name, err := req.RequireString("name")
		if err != nil {
			return "", err
		}
		if err := client.PressKey(ctx, name); err != nil {
			return "", err
		}
		return "Pressed " + name + ".", nil
	}))

	s.AddTool(mcp.NewTool("tv_pointer_move",
		mcp.WithDescription("Move the on-screen pointer (Magic Remote cursor) by a relative offset. Use to navigate apps that respond to pointer input rather than D-pad keys. The pointer only renders inside apps that opt-in; if no cursor appears, fall back to tv_press_key."),
		mcp.WithNumber("dx", mcp.Required(), mcp.Description("Horizontal offset in pixels (positive = right, negative = left)")),
		mcp.WithNumber("dy", mcp.Required(), mcp.Description("Vertical offset in pixels (positive = down, negative = up)")),
	), wrap(func(ctx context.Context, req mcp.CallToolRequest) (string, error) {
		dx, err := req.RequireInt("dx")
		if err != nil {
			return "", err
		}
		dy, err := req.RequireInt("dy")
		if err != nil {
			return "", err
		}
		if err := client.PointerMove(ctx, dx, dy); err != nil {
			return "", err
		}
		return fmt.Sprintf("Pointer moved by (%d, %d).", dx, dy), nil
	}))

	s.AddTool(mcp.NewTool("tv_pointer_click",
		mcp.WithDescription("Click at the current on-screen pointer position. Pair with tv_pointer_move to drive cursor-based UIs."),
	), wrap(func(ctx context.Context, _ mcp.CallToolRequest) (string, error) {
		if err := client.PointerClick(ctx); err != nil {
			return "", err
		}
		return "Clicked.", nil
	}))

	s.AddTool(mcp.NewTool("tv_youtube_play",
		mcp.WithDescription("Play a specific YouTube video on the TV using the paired Lounge protocol. Reliable for deep-linking on LG WebOS (especially CX-era firmware where the standard launch surface ignores video IDs). Requires one-time pairing via tv_youtube_pair first; if not paired, returns an error with instructions. Fully autonomous — no profile-picker dance, no key presses needed."),
		mcp.WithString("video_id", mcp.Required(), mcp.Description("11-character YouTube video ID (the 'v=' query param from a YouTube URL, e.g. 'jNQXAC9IVRw' for 'Me at the zoo')")),
		mcp.WithNumber("start_time_s", mcp.Description("Optional start offset in seconds (default 0)")),
	), wrap(func(ctx context.Context, req mcp.CallToolRequest) (string, error) {
		videoID, err := req.RequireString("video_id")
		if err != nil {
			return "", err
		}
		startTime := req.GetInt("start_time_s", 0)
		if err := client.YoutubePlay(ctx, videoID, startTime); err != nil {
			return "", err
		}
		return "Playing YouTube video " + videoID + ".", nil
	}))

	s.AddTool(mcp.NewTool("tv_youtube_pair",
		mcp.WithDescription("One-time pair the daemon with the TV's YouTube app via a 12-digit TV code. To get the code: on the TV, open YouTube, press up to reveal the left nav, go to Settings (gear), select 'Link with TV code'. Pass the displayed 12-digit code (dashes/spaces optional) to this tool. The resulting paired loungeToken is stored locally and reused for all future tv_youtube_play calls."),
		mcp.WithString("pairing_code", mcp.Required(), mcp.Description("The 12-digit code displayed on the TV (dashes and spaces are stripped, so '893-949-732-447' or '893949732447' both work)")),
	), wrap(func(ctx context.Context, req mcp.CallToolRequest) (string, error) {
		code, err := req.RequireString("pairing_code")
		if err != nil {
			return "", err
		}
		out, err := client.YoutubePair(ctx, code)
		if err != nil {
			return "", err
		}
		b, _ := json.MarshalIndent(out, "", "  ")
		return "Paired:\n" + string(b), nil
	}))

	s.AddTool(mcp.NewTool("tv_youtube_status",
		mcp.WithDescription("Check whether the daemon has cached YouTube Lounge pairing credentials. Returns whether paired plus the cached screen/device IDs. Use this to decide whether tv_youtube_pair needs to run first."),
	), wrap(func(ctx context.Context, _ mcp.CallToolRequest) (string, error) {
		out, err := client.YoutubeStatus(ctx)
		if err != nil {
			return "", err
		}
		b, _ := json.MarshalIndent(out, "", "  ")
		return string(b), nil
	}))
}

// wrap turns a plain (text, error) handler into the mcp-go signature.
func wrap(fn func(context.Context, mcp.CallToolRequest) (string, error)) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		text, err := fn(ctx, req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(text), nil
	}
}

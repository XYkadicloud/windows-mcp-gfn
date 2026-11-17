package tools

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"time"

	"github.com/difyz9/windows-mcp-go/internal/desktop"
	"github.com/difyz9/windows-mcp-go/internal/mcp"
)

// ---------- 参数小工具（toInt 定义在 click.go，同包可直接用） ----------

func strArg(p map[string]interface{}, k, def string) string {
	if v, ok := p[k].(string); ok {
		return v
	}
	return def
}

func boolArg(p map[string]interface{}, k string, def bool) bool {
	if v, ok := p[k].(bool); ok {
		return v
	}
	return def
}

func intArgD(p map[string]interface{}, k string, def int) int {
	if v, ok := toInt(p[k]); ok {
		return v
	}
	return def
}

func asJSON(v interface{}) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}

// ---------- 1. 游戏按键（真扫描码） ----------

func GameKeyTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name: "Game-Key-Tool",
		Description: "Inject a HARDWARE SCAN CODE key event (KEYEVENTF_SCANCODE) for games and cloud streams. " +
			"Use action='down'/'up' to hold WASD, or 'tap' for a single press. " +
			"Unlike Type-Tool (KEYEVENTF_UNICODE, which only produces VK_PACKET + WM_CHAR), " +
			"scan codes are what game engines read. This is still injected user-mode input, NOT a real HID device. " +
			"Keys: w/a/s/d, q/e/r/f, space, shift, ctrl, alt, esc, enter, tab, 1-0, f1-f12, arrows, home/end/pageup/pagedown, etc.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"key": map[string]interface{}{
					"type":        "string",
					"description": "Key name, e.g. 'w', 'space', 'shift', 'esc', 'f1'",
				},
				"action": map[string]interface{}{
					"type":        "string",
					"enum":        []string{"tap", "down", "up"},
					"default":     "tap",
					"description": "down/up = hold for movement; tap = press and release",
				},
				"duration_ms": map[string]interface{}{
					"type":        "integer",
					"default":     0,
					"minimum":     0,
					"maximum":     60000,
					"description": "Hold time for 'tap', ignored for down/up",
				},
			},
			"required": []string{"key"},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			key := strArg(params, "key", "")
			if key == "" {
				return nil, fmt.Errorf("key is required")
			}
			action := strArg(params, "action", "tap")
			res, err := service.KeyScancode(key, action, intArgD(params, "duration_ms", 0))
			if err != nil {
				return nil, err
			}
			return asJSON(res), nil
		},
	}
}

// ---------- 2. 相对鼠标位移 ----------

func MouseMoveRelativeTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name: "Mouse-Move-Relative-Tool",
		Description: "Send ONE relative mouse movement (MOUSEEVENTF_MOVE, no ABSOLUTE flag). " +
			"REQUIRED for FPS camera look under pointer lock / cloud game streams. " +
			"Do NOT use Move-Tool (SetCursorPos) there: the cursor is pinned and absolute moves are clamped by screen edges. " +
			"Chain several calls, or use Mouse-Move-Path-Tool for smooth motion.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"dx": map[string]interface{}{"type": "integer", "description": "Horizontal delta (positive = right)"},
				"dy": map[string]interface{}{"type": "integer", "description": "Vertical delta (positive = down)"},
			},
			"required": []string{"dx", "dy"},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			res, err := service.MouseMoveRelative(intArgD(params, "dx", 0), intArgD(params, "dy", 0))
			if err != nil {
				return nil, err
			}
			return asJSON(res), nil
		},
	}
}

// ---------- 3. 平滑相对轨迹 ----------

func MouseMovePathTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name: "Mouse-Move-Path-Tool",
		Description: "Send a SMOOTH relative mouse path (smoothstep easing) for natural camera movement in games. " +
			"points are relative [dx,dy] waypoints, NOT absolute coordinates. " +
			"Human-like easing avoids the perfectly straight / instant jumps that browser anti-bot and game engines flag.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"points": map[string]interface{}{
					"type":        "array",
					"description": "Relative waypoints, e.g. [[12,0],[10,-3],[8,2]]",
					"items": map[string]interface{}{
						"type":     "array",
						"items":    map[string]interface{}{"type": "integer"},
						"minItems": 2, "maxItems": 2,
					},
				},
				"duration_ms": map[string]interface{}{"type": "integer", "default": 300, "minimum": 0, "maximum": 60000},
				"steps":       map[string]interface{}{"type": "integer", "default": 30, "minimum": 1, "maximum": 600},
			},
			"required": []string{"points"},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			raw, ok := params["points"].([]interface{})
			if !ok || len(raw) == 0 {
				return nil, fmt.Errorf("points must be a non-empty array of [dx,dy]")
			}
			points := make([][2]int, 0, len(raw))
			for i, item := range raw {
				pair, ok := item.([]interface{})
				if !ok || len(pair) != 2 {
					return nil, fmt.Errorf("points[%d] must be [dx,dy]", i)
				}
				x, ok1 := toInt(pair[0])
				y, ok2 := toInt(pair[1])
				if !ok1 || !ok2 {
					return nil, fmt.Errorf("points[%d] must contain integers", i)
				}
				points = append(points, [2]int{x, y})
			}
			res, err := service.MouseMovePath(points,
				intArgD(params, "duration_ms", 300), intArgD(params, "steps", 30))
			if err != nil {
				return nil, err
			}
			return asJSON(res), nil
		},
	}
}

// ---------- 4. 网页串流 / pointer lock 接入 ----------

func StreamAttachTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name: "Stream-Attach-Tool",
		Description: "Attach to a browser game stream (GeForce NOW web / other WebRTC streams): " +
			"focus the window, then send a trusted click so the page can call requestPointerLock(). " +
			"After this, drive the camera with Mouse-Move-Relative-Tool / Mouse-Move-Path-Tool and keys with Game-Key-Tool. " +
			"hwnd=0 uses the foreground window; click_x/click_y=-1 uses the window center. " +
			"VERIFIED 2026-11-15 on a real GeForce NOW WEB stream + Honkai: Star Rail: F/Esc/W scan-code keys and Mouse-Move-Path relative camera all reached the remote game. " +
			"Does NOT fix native clients that read Raw Input (chain C).",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"hwnd":      map[string]interface{}{"type": "integer", "default": 0, "description": "Window handle; 0 = foreground window"},
				"click_x":   map[string]interface{}{"type": "integer", "default": -1, "description": "Click X; -1 = window center"},
				"click_y":   map[string]interface{}{"type": "integer", "default": -1, "description": "Click Y; -1 = window center"},
				"settle_ms": map[string]interface{}{"type": "integer", "default": 250, "minimum": 0, "maximum": 5000},
			},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			res, err := service.StreamAttach(
				uintptr(intArgD(params, "hwnd", 0)),
				intArgD(params, "click_x", -1),
				intArgD(params, "click_y", -1),
				intArgD(params, "settle_ms", 250))
			if err != nil {
				return nil, err
			}
			return asJSON(res), nil
		},
	}
}

// ---------- 5. 释放所有按键 ----------

func ReleaseAllTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name: "Release-All-Tool",
		Description: "Release every held key and mouse button. Call this on interruption, before switching target, " +
			"or when leaving pointer lock, otherwise WASD/shift stay logically pressed in the game.",
		InputSchema: map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			res, err := service.ReleaseAll()
			if err != nil {
				return nil, err
			}
			return asJSON(res), nil
		},
	}
}

// ---------- 6. 快捷动作（"更多功能方便快捷调出"） ----------

type quickAction struct {
	ID    string   `json:"id"`
	Desc  string   `json:"desc"`
	Chain string   `json:"chain"`
	Plan  []string `json:"plan"`
	run   func(s *desktop.Service, durationMs, value int) (interface{}, error)
}

func holdKey(key string) func(*desktop.Service, int, int) (interface{}, error) {
	return func(s *desktop.Service, d, v int) (interface{}, error) {
		if _, err := s.KeyScancode(key, "down", 0); err != nil {
			return nil, err
		}
		if d > 0 {
			time.Sleep(time.Duration(d) * time.Millisecond)
		}
		return s.KeyScancode(key, "up", 0)
	}
}

func tapKey(key string) func(*desktop.Service, int, int) (interface{}, error) {
	return func(s *desktop.Service, d, v int) (interface{}, error) {
		return s.KeyScancode(key, "tap", d)
	}
}

func lookPath(dx, dy int) func(*desktop.Service, int, int) (interface{}, error) {
	return func(s *desktop.Service, d, v int) (interface{}, error) {
		if v <= 0 {
			v = 60
		}
		return s.MouseMovePath([][2]int{{dx * v / 60, dy * v / 60}}, d, 24)
	}
}

func holdMouse(button string) func(*desktop.Service, int, int) (interface{}, error) {
	return func(s *desktop.Service, d, v int) (interface{}, error) {
		if _, err := s.MouseButton(button, "down"); err != nil {
			return nil, err
		}
		if d > 0 {
			time.Sleep(time.Duration(d) * time.Millisecond)
		}
		return s.MouseButton(button, "up")
	}
}

func sprintAction(s *desktop.Service, d, v int) (interface{}, error) {
	if _, err := s.KeyScancode("shift", "down", 0); err != nil {
		return nil, err
	}
	if _, err := s.KeyScancode("w", "down", 0); err != nil {
		return nil, err
	}
	if d > 0 {
		time.Sleep(time.Duration(d) * time.Millisecond)
	}
	if _, err := s.KeyScancode("w", "up", 0); err != nil {
		return nil, err
	}
	return s.KeyScancode("shift", "up", 0)
}

func quickActions() []quickAction {
	return []quickAction{
		{"gfn_attach", "聚焦串流窗口并 trusted click 建立 pointer lock", "B",
			[]string{"StreamAttach(center click)", "wait settle"},
			func(s *desktop.Service, d, v int) (interface{}, error) { return s.StreamAttach(0, -1, -1, 350) }},
		{"look_left", "视角左转（相对位移）", "B", []string{"MouseMovePath([-v,0])"}, lookPath(-1, 0)},
		{"look_right", "视角右转（相对位移）", "B", []string{"MouseMovePath([+v,0])"}, lookPath(1, 0)},
		{"look_up", "视角上抬（相对位移）", "B", []string{"MouseMovePath([0,-v])"}, lookPath(0, -1)},
		{"look_down", "视角下压（相对位移）", "B", []string{"MouseMovePath([0,+v])"}, lookPath(0, 1)},
		{"move_forward", "W 长按前进", "B", []string{"scancode w down", "hold duration_ms", "scancode w up"}, holdKey("w")},
		{"move_back", "S 长按后退", "B", []string{"scancode s down", "hold", "scancode s up"}, holdKey("s")},
		{"move_left", "A 长按左移", "B", []string{"scancode a down", "hold", "scancode a up"}, holdKey("a")},
		{"move_right", "D 长按右移", "B", []string{"scancode d down", "hold", "scancode d up"}, holdKey("d")},
		{"jump", "空格跳跃", "B", []string{"scancode space tap"}, tapKey("space")},
		{"fire", "鼠标左键开火", "B", []string{"left down", "hold", "left up"}, holdMouse("left")},
		{"aim", "鼠标右键开镜", "B", []string{"right down", "hold", "right up"}, holdMouse("right")},
		{"reload", "R 换弹", "B", []string{"scancode r tap"}, tapKey("r")},
		{"crouch", "Ctrl 蹲下", "B", []string{"scancode ctrl down", "hold", "ctrl up"}, holdKey("ctrl")},
		{"sprint", "Shift + W 冲刺", "B", []string{"shift down", "w down", "hold", "w up", "shift up"}, sprintAction},
		{"interact", "E 交互", "B", []string{"scancode e tap"}, tapKey("e")},
		{"esc", "Esc 退出 pointer lock / 菜单", "B", []string{"scancode esc tap"}, tapKey("esc")},
		{"release_all", "释放所有按键和鼠标", "A/B", []string{"ReleaseAll()"},
			func(s *desktop.Service, d, v int) (interface{}, error) { return s.ReleaseAll() }},
	}
}

func QuickActionListTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name:        "Quick-Action-List-Tool",
		Description: "List all built-in one-call game actions (id, description, target chain, execution plan). Call this first to discover what Game-Action-Tool can do.",
		InputSchema: map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			acts := quickActions()
			out := make([]map[string]interface{}, 0, len(acts))
			for _, a := range acts {
				out = append(out, map[string]interface{}{
					"id": a.ID, "desc": a.Desc, "chain": a.Chain, "plan": a.Plan,
				})
			}
			return asJSON(map[string]interface{}{"count": len(out), "actions": out}), nil
		},
	}
}

func GameActionTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name: "Game-Action-Tool",
		Description: "Run a built-in game action in ONE call (WASD hold, camera look, fire, jump, sprint, attach stream, release all...). " +
			"Use Quick-Action-List-Tool to list ids. Set dry_run=true to preview the plan without touching the keyboard/mouse. " +
			"duration_ms controls hold time (default 400), value controls camera distance (default 60), repeat repeats the action.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"action":      map[string]interface{}{"type": "string", "description": "Action id from Quick-Action-List-Tool"},
				"duration_ms": map[string]interface{}{"type": "integer", "default": 400, "minimum": 0, "maximum": 60000},
				"value":       map[string]interface{}{"type": "integer", "default": 60, "description": "Camera look distance"},
				"repeat":      map[string]interface{}{"type": "integer", "default": 1, "minimum": 1, "maximum": 50},
				"dry_run":     map[string]interface{}{"type": "boolean", "default": false},
			},
			"required": []string{"action"},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			id := strings.ToLower(strings.TrimSpace(strArg(params, "action", "")))
			if id == "" {
				return nil, fmt.Errorf("action is required; call Quick-Action-List-Tool")
			}
			acts := quickActions()
			var found *quickAction
			for i := range acts {
				if acts[i].ID == id {
					found = &acts[i]
					break
				}
			}
			if found == nil {
				return nil, fmt.Errorf("unknown action %q; call Quick-Action-List-Tool", id)
			}

			d := intArgD(params, "duration_ms", 400)
			v := intArgD(params, "value", 60)
			repeat := intArgD(params, "repeat", 1)
			if repeat < 1 {
				repeat = 1
			}
			if repeat > 50 {
				repeat = 50
			}
			dry := boolArg(params, "dry_run", false)

			if dry {
				return asJSON(map[string]interface{}{
					"dry_run": true, "action": id, "chain": found.Chain,
					"plan": found.Plan, "duration_ms": d, "value": v, "repeat": repeat,
					"note": "No input was sent.",
				}), nil
			}

			results := make([]interface{}, 0, repeat)
			for i := 0; i < repeat; i++ {
				res, err := found.run(service, d, v)
				if err != nil {
					_, _ = service.ReleaseAll()
					return nil, fmt.Errorf("action %q step %d failed: %v (released all keys)", id, i+1, err)
				}
				results = append(results, res)
			}
			return asJSON(map[string]interface{}{
				"ok": true, "action": id, "repeat": repeat,
				"duration_ms": d, "value": v, "results": results,
			}), nil
		},
	}
}

// ---------- 7. 链路能力诊断（诚实说明边界） ----------

func ChainCapabilityTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name: "Chain-Capability-Tool",
		Description: "Report the HONEST input capability of this build for the three input chains " +
			"(A web DOM, B web pointer lock / cloud stream, C native Raw Input client). " +
			"Call this before trying to control a game, so you don't waste retries on a chain pure software cannot reach.",
		InputSchema: map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			return asJSON(map[string]interface{}{
				"service":        "windows-mcp-go-gfn",
				"backend":        "sendinput_user_mode",
				"is_real_hid":    false,
				"injected_flags": []string{"LLKHF_INJECTED", "LLMHF_INJECTED"},
				"chains": map[string]interface{}{
					"A_web_dom": map[string]interface{}{
						"pure_software_ok": true,
						"why":              "SendInput enters the Windows input queue; Chrome generates isTrusted=true DOM events. Web pages cannot read Raw Input / HID reports.",
						"tools":            []string{"Click-Tool", "Type-Tool", "Shortcut-Tool", "Move-Tool", "Scroll-Tool"},
					},
					"B_web_pointerlock": map[string]interface{}{
						"pure_software_ok": true,
						"why":              "Needs: foreground focus + a trusted click to requestPointerLock() + CONTINUOUS RELATIVE mouse deltas + scan-code keys. This build provides all of them and they were verified end-to-end on a real GFN web stream.",
						"tools":            []string{"Stream-Attach-Tool", "Mouse-Move-Relative-Tool", "Mouse-Move-Path-Tool", "Game-Key-Tool", "Game-Action-Tool", "Pointer-Mode-Tool(mode=trackpad)"},
						"verified_on":      "2026-11-15 real GeForce NOW WEB stream + Honkai: Star Rail: F opened the in-game event UI, Esc returned, W + Mouse-Move-Path moved character/camera (29.86% frame geometry change).",
						"caveat":           "Verified on the WEB (Chrome, logged-in profile) stream ONLY. Native GFN client / Raw Input filtering / injected-flag rejection remains chain C and is NOT solved by pure user-mode SendInput.",
					},
					"C_native_rawinput": map[string]interface{}{
						"pure_software_ok": false,
						"why":              "SendInput never enters the HID device stack, so no MOUSE_INPUT_DATA / RAWMOUSE packets reach mouhid.sys / kbdhid.sys. Clients that read Raw Input or filter injected flags ignore it.",
						"requires":         []string{"kernel virtual HID driver with a valid signature", "or a physical USB HID device", "or an already-signed driver such as Parsec parsecvusba / VHF attestation signing"},
					},
				},
				"gfn": map[string]interface{}{
					"web_stream":    "VERIFIED WORKING: Stream-Attach-Tool -> Mouse-Move-Path-Tool -> Game-Key-Tool (F/Esc/W) on real GFN web + Honkai: Star Rail. Chrome must use the logged-in profile (--profile-directory=Default).",
					"native_client": "Pure user-mode SendInput cannot drive it; do not retry with different flags.",
					"honest_note":   "网页版 GFN 已实测可用；但 SendInput 仍是 injected 用户态输入，不是物理 HID。原生客户端若读取 Raw Input 或过滤 injected 标记，纯软件依然无法保证。",
				},
				"recommended_next": []string{
					"Quick-Action-List-Tool -> 查看一键动作",
					"Game-Action-Tool(action='gfn_attach', dry_run=true) -> 预演",
					"Stream-Attach-Tool -> 建立 pointer lock",
					"Mouse-Move-Path-Tool / Game-Key-Tool -> 驱动游戏",
					"Release-All-Tool -> 收尾",
				},
			}), nil
		},
	}
}

// ---------- 8. 截图（真正的 image content，不再是截断的 base64 文本） ----------

func pngBase64(img image.Image) (string, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// drawCrosshair 在截图上画一个白底黑芯的十字，标出 Windows 系统光标的位置。
// 云串流的游戏内光标不在这个位置（它在远端视频帧里），因此 meta 里会同时
// 给出 last_attach_click 作为游戏光标的提示点，两者不能混用。
func drawCrosshair(img image.Image, mx, my int) image.Image {
	rgba, ok := img.(*image.RGBA)
	if !ok {
		rgba = image.NewRGBA(img.Bounds())
		draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	}
	b := rgba.Bounds()
	if mx < b.Min.X || mx >= b.Max.X || my < b.Min.Y || my >= b.Max.Y {
		return rgba
	}
	white := color.RGBA{255, 255, 255, 255}
	black := color.RGBA{20, 20, 20, 255}
	for _, c := range []color.RGBA{white, black} {
		r := 8
		if c == black {
			r = 5
		}
		solid := image.NewUniform(c)
		draw.Draw(rgba, image.Rect(mx-r, my, mx+r+1, my+1), solid, image.Point{}, draw.Src)
		draw.Draw(rgba, image.Rect(mx, my-r, mx+1, my+r+1), solid, image.Point{}, draw.Src)
	}
	rgba.Set(mx, my, color.RGBA{255, 60, 60, 255})
	return rgba
}

func ScreenshotTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name: "Screenshot-Tool",
		Description: "Capture the screen and return a REAL MCP image content block plus JSON meta. " +
			"Supports region cropping, downscaling (scale / max_width), and PNG or JPEG encoding. " +
			"preset gives named choices: sharp (png scale=1, pixel-exact UI), balanced (jpeg q80 scale=1, small text), " +
			"fast (jpeg q65 scale=0.75), token (jpeg q55 scale=0.5). Omitted parameters fall back to Settings-Tool defaults. " +
			"CRITICAL: when scale<1, map image pixel (ix,iy) to SCREEN coordinate with " +
			"screen_x = region_x + ix/scale, screen_y = region_y + iy/scale (region_x/y=0 for full screen). " +
			"The returned meta contains image_to_screen with these numbers, plus the Windows cursor position and " +
			"last_attach_click (best hint for the in-game cursor under cloud streams). " +
			"mark_cursor=true draws a crosshair at the WINDOWS cursor only. The remote game cursor lives inside the video frames and cannot be read via Win32.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"region": map[string]interface{}{
					"type":        "array",
					"description": "Optional [x, y, width, height] crop rectangle",
					"items":       map[string]interface{}{"type": "integer"},
					"minItems":    4, "maxItems": 4,
				},
				"scale": map[string]interface{}{
					"type":        "number",
					"description": "Downscale factor 0.1-1.0 (default 1.0), applied by GDI StretchBlt before encoding.",
					"minimum":     0.1, "maximum": 1.0,
				},
				"max_width": map[string]interface{}{
					"type":        "integer",
					"description": "Optional width cap in pixels; overrides scale when the capture is wider.",
					"minimum":     32,
				},
				"format": map[string]interface{}{
					"type":        "string",
					"enum":        []string{"png", "jpeg"},
					"description": "Image format (default png). jpeg is far smaller for photos and game frames.",
					"default":     "png",
				},
				"quality": map[string]interface{}{
					"type":        "integer",
					"description": "JPEG quality 1-100 (default 75). Ignored for png.",
					"minimum":     1, "maximum": 100, "default": 75,
				},
				"compression": map[string]interface{}{
					"type":        "string",
					"enum":        []string{"fast", "default", "best"},
					"description": "PNG compression level (default fast: ~3x quicker, ~15% larger). Ignored for jpeg.",
					"default":     "fast",
				},
				"preset": map[string]interface{}{
					"type":        "string",
					"enum":        []string{"sharp", "balanced", "fast", "token"},
					"description": "Named quality/latency preset. Explicit format/quality/scale/compression override the preset.",
				},
				"mark_cursor": map[string]interface{}{
					"type":        "boolean",
					"description": "Draw a crosshair at the WINDOWS cursor (default from Settings-Tool). Not the in-game cursor.",
				},
			},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			cfg := service.GetSettings().Screenshot
			x, y, w, h := 0, 0, 0, 0
			region := ""
			if raw, ok := params["region"].([]interface{}); ok && len(raw) == 4 {
				var ok1, ok2, ok3, ok4 bool
				x, ok1 = toInt(raw[0])
				y, ok2 = toInt(raw[1])
				w, ok3 = toInt(raw[2])
				h, ok4 = toInt(raw[3])
				if !ok1 || !ok2 || !ok3 || !ok4 || w <= 0 || h <= 0 {
					return nil, fmt.Errorf("region must be [x,y,width,height] with positive width/height")
				}
				region = fmt.Sprintf("%d,%d,%d,%d", x, y, w, h)
			} else {
				sw, sh, err := service.GetScreenSize()
				if err != nil {
					return nil, err
				}
				w, h = sw, sh
			}

			// 优先级：显式参数 > preset > Settings-Tool 默认值。
			format, quality, scale, compression := cfg.Format, cfg.Quality, cfg.Scale, cfg.Compression
			preset := strings.ToLower(strArg(params, "preset", ""))
			switch preset {
			case "sharp": // 像素级精确，适合读小字 / 点 UI
				format, quality, scale, compression = "png", 80, 1.0, "fast"
			case "balanced":
				format, quality, scale, compression = "jpeg", 80, 1.0, "fast"
			case "fast":
				format, quality, scale, compression = "jpeg", 65, 0.75, "fast"
			case "token":
				format, quality, scale, compression = "jpeg", 55, 0.5, "fast"
			case "":
			default:
				return nil, fmt.Errorf("preset must be sharp | balanced | fast | token (got %q)", preset)
			}
			if v, ok := toFloat(params["scale"]); ok && v > 0 && v <= 1 {
				scale = v
			}
			if mw, ok := toInt(params["max_width"]); ok && mw > 0 {
				if s2 := float64(mw) / float64(w); s2 < scale {
					scale = s2
				}
			}
			if scale < 0.1 {
				scale = 0.1
			}
			if v := strings.ToLower(strArg(params, "format", "")); v != "" {
				format = v
			}
			if format != "png" && format != "jpeg" {
				return nil, fmt.Errorf("format must be png or jpeg (got %q)", format)
			}
			if q, ok := toInt(params["quality"]); ok && q > 0 {
				quality = q
			}
			if quality < 1 {
				quality = 1
			}
			if quality > 100 {
				quality = 100
			}
			if v := strings.ToLower(strArg(params, "compression", "")); v != "" {
				compression = v
			}

			tCapture := time.Now()
			img, err := service.CaptureRegionScaled(x, y, w, h, scale)
			if err != nil {
				return nil, err
			}
			captureMs := time.Since(tCapture).Milliseconds()

			cx, cy, cerr := service.GetCursorPosition()
			markCursor := cfg.MarkCursor
			if v, ok := params["mark_cursor"].(bool); ok {
				markCursor = v
			}
			if markCursor && cerr == nil {
				img = drawCrosshair(img, int(float64(cx-x)*scale), int(float64(cy-y)*scale))
			}

			level := png.BestSpeed
			switch compression {
			case "default":
				level = png.DefaultCompression
			case "best":
				level = png.BestCompression
			}

			tEncode := time.Now()
			enc, err := desktop.EncodeImage(img, format, quality, level)
			if err != nil {
				return nil, err
			}
			encodeMs := time.Since(tEncode).Milliseconds()

			bounds := img.Bounds()
			warnings := []string{}
			if w*h < cfg.MinRegionPixels {
				warnings = append(warnings, fmt.Sprintf("region is only %dx%d=%d px (min %d); it may be too small to be useful", w, h, w*h, cfg.MinRegionPixels))
			}
			if variance := imageVariance(img); variance < 3.0 {
				warnings = append(warnings, fmt.Sprintf("luminance variance %.2f is very low: the crop may be blank / uniform", variance))
			}

			meta, _ := json.Marshal(map[string]interface{}{
				"ok":           true,
				"mime":         enc.Mime,
				"region":       region,
				"backend":      "gdi_bitblt",
				"width":        bounds.Dx(),
				"height":       bounds.Dy(),
				"scale":        scale,
				"preset":       preset,
				"format":       format,
				"quality":      quality,
				"bytes":        enc.Bytes,
				"base64_chars": len(enc.B64),
				"capture_ms":   captureMs,
				"encode_ms":    encodeMs,
				// 坐标换算：图片像素 → 真实屏幕坐标。region 为空时 offset 为 0。
				"image_to_screen": map[string]interface{}{
					"offset_x": x, "offset_y": y, "scale": scale,
					"formula": "screen_x = offset_x + image_x / scale; screen_y = offset_y + image_y / scale",
					"note":    "Use this instead of multiplying by 1.333 by hand.",
				},
				"cursor": map[string]interface{}{
					"x": cx, "y": cy, "available": cerr == nil,
					"note": "WINDOWS system cursor in screen coordinates. In a cloud stream the in-game cursor is a different, remote cursor inside the video frames.",
				},
				"mark_cursor": markCursor,
				"session":     service.SessionStatus(),
				"warnings":    warnings,
			})
			return []mcp.Content{
				mcp.ImageContent(enc.B64, enc.Mime),
				mcp.TextContent(string(meta)),
			}, nil
		},
	}
}

// toFloat 解析 JSON 数字参数（float64 / int / json.Number）。
func toFloat(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}

// ---------- 9. 窗口聚焦 ----------

func WindowFocusTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name:        "Window-Focus-Tool",
		Description: "Bring a window to the foreground and report its title/rect. hwnd=0 uses the current foreground window. Needed before sending input to a stream or game.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"hwnd": map[string]interface{}{"type": "integer", "default": 0},
			},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			h := uintptr(intArgD(params, "hwnd", 0))
			info, err := service.WindowInfo(h)
			if err != nil {
				return nil, err
			}
			hwnd := info["hwnd"].(uintptr)
			if err := service.FocusWindow(hwnd); err != nil {
				return nil, err
			}
			info["focused"] = true
			return asJSON(info), nil
		},
	}
}

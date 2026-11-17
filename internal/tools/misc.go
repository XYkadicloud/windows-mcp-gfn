package tools

import (
	"fmt"
	"strings"
	"time"

	"github.com/difyz9/windows-mcp-go/internal/desktop"
	"github.com/difyz9/windows-mcp-go/internal/mcp"
)

// MoveTool 创建鼠标移动工具
func MoveTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name:        "Move-Tool",
		Description: "Moves mouse cursor to coordinates [x, y] without clicking. Use for hovering to reveal tooltips/menus, positioning cursor before drag operations, or triggering hover-based UI changes.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"to_loc": map[string]interface{}{
					"type":        "array",
					"description": "Target coordinates [x, y]",
					"items": map[string]interface{}{
						"type": "integer",
					},
					"minItems": 2,
					"maxItems": 2,
				},
			},
			"required": []string{"to_loc"},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			locRaw, ok := params["to_loc"].([]interface{})
			if !ok || len(locRaw) != 2 {
				return nil, fmt.Errorf("to_loc must be an array of 2 integers [x, y]")
			}

			x, ok1 := toInt(locRaw[0])
			y, ok2 := toInt(locRaw[1])
			if !ok1 || !ok2 {
				return nil, fmt.Errorf("to_loc coordinates must be integers")
			}

			if err := service.MoveMouse(x, y); err != nil {
				return nil, fmt.Errorf("failed to move mouse: %v", err)
			}

			return fmt.Sprintf("Moved the mouse pointer to (%d,%d).", x, y), nil
		},
	}
}

// ScrollTool 创建滚动工具
func ScrollTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name:        "Scroll-Tool",
		Description: "Scrolls at coordinates [x, y] or current mouse position if loc=None. Type: vertical (default) or horizontal. Direction: up/down for vertical, left/right for horizontal. wheel_times controls amount (1 wheel ≈ 3-5 lines).",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"loc": map[string]interface{}{
					"type":        "array",
					"description": "Coordinates to scroll at (optional)",
					"items": map[string]interface{}{
						"type": "integer",
					},
					"minItems": 2,
					"maxItems": 2,
				},
				"type": map[string]interface{}{
					"type":        "string",
					"description": "Scroll type",
					"enum":        []string{"vertical", "horizontal"},
					"default":     "vertical",
				},
				"direction": map[string]interface{}{
					"type":        "string",
					"description": "Scroll direction",
					"enum":        []string{"up", "down", "left", "right"},
					"default":     "down",
				},
				"wheel_times": map[string]interface{}{
					"type":        "integer",
					"description": "Number of wheel scrolls",
					"default":     1,
					"minimum":     1,
				},
				"pre_move_delay_ms": map[string]interface{}{
					"type":        "integer",
					"description": "Settle delay after moving the cursor before scrolling (default 50, 0 = fastest)",
					"default":     50,
					"minimum":     0,
					"maximum":     500,
				},
			},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			x, y := -1, -1
			if locRaw, ok := params["loc"].([]interface{}); ok && len(locRaw) == 2 {
				if xVal, ok := toInt(locRaw[0]); ok {
					x = xVal
				}
				if yVal, ok := toInt(locRaw[1]); ok {
					y = yVal
				}
			}

			scrollType := "vertical"
			if t, ok := params["type"].(string); ok {
				scrollType = t
			}

			direction := "down"
			if d, ok := params["direction"].(string); ok {
				direction = d
			}

			wheelTimes := 1
			if w, ok := toInt(params["wheel_times"]); ok {
				wheelTimes = w
			}

			preDelay := service.GetSettings().Input.ScrollPreDelayMs
			if v, ok := toInt(params["pre_move_delay_ms"]); ok {
				preDelay = v
			}
			if err := service.Scroll(x, y, scrollType, direction, wheelTimes, preDelay); err != nil {
				return nil, fmt.Errorf("failed to scroll: %v", err)
			}

			return fmt.Sprintf("Scrolled %s %s at position (%d,%d).", direction, scrollType, x, y), nil
		},
	}
}

// WaitChangeTool 等「画面变了」或「窗口标题变了」，取代固定 sleep + 反复截图轮询。
// 用的是 16x16 灰度指纹（256 字节），只在本机比较，不发送图像、不发送输入。
func WaitChangeTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name: "Wait-Change-Tool",
		Description: "Wait until a pixel region changes and/or the foreground window title changes. " +
			"Use this instead of repeated screenshot polling for loading screens, queues and dialogs. " +
			"mode='pixels' (default), 'title' or 'either'. Optional title_contains makes the title condition 'wait until this text appears'. " +
			"Read-only: captures a tiny fingerprint and sends NO keyboard/mouse input.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"mode":           map[string]interface{}{"type": "string", "enum": []string{"pixels", "title", "either"}, "default": "pixels"},
				"region":         map[string]interface{}{"type": "array", "description": "Optional [x,y,w,h] watch region; default whole screen", "items": map[string]interface{}{"type": "integer"}, "minItems": 4, "maxItems": 4},
				"timeout_ms":     map[string]interface{}{"type": "integer", "default": 10000, "minimum": 100, "maximum": 300000},
				"interval_ms":    map[string]interface{}{"type": "integer", "default": 250, "minimum": 50, "maximum": 5000},
				"threshold":      map[string]interface{}{"type": "number", "default": 3, "description": "Mean absolute luminance diff (0-255) that counts as a change"},
				"title_contains": map[string]interface{}{"type": "string", "description": "With mode=title/either: wait until the foreground title CONTAINS this text"},
			},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			mode := strArg(params, "mode", "pixels")
			if mode != "pixels" && mode != "title" && mode != "either" {
				return nil, fmt.Errorf("mode must be pixels, title or either (got %q)", mode)
			}
			timeout := intArgD(params, "timeout_ms", 10000)
			interval := intArgD(params, "interval_ms", 250)
			if timeout < 100 {
				timeout = 100
			}
			if interval < 50 {
				interval = 50
			}
			threshold := 3.0
			if v, ok := toFloat(params["threshold"]); ok && v >= 0 {
				threshold = v
			}
			needle := strArg(params, "title_contains", "")

			x, y, w, h := 0, 0, 0, 0
			if raw, ok := params["region"].([]interface{}); ok && len(raw) == 4 {
				var ok1, ok2, ok3, ok4 bool
				x, ok1 = toInt(raw[0])
				y, ok2 = toInt(raw[1])
				w, ok3 = toInt(raw[2])
				h, ok4 = toInt(raw[3])
				if !ok1 || !ok2 || !ok3 || !ok4 || w <= 0 || h <= 0 {
					return nil, fmt.Errorf("region must be [x,y,w,h] with positive w/h")
				}
			} else {
				sw, sh, err := service.GetScreenSize()
				if err != nil {
					return nil, err
				}
				w, h = sw, sh
			}
			// 指纹固定 16x16，采样时降采样到 <=160px 宽，避免整屏截图开销。
			capScale := 1.0
			if w > 160 {
				capScale = 160.0 / float64(w)
			}

			snapshot := func() ([]byte, string) {
				var sig []byte
				if mode != "title" {
					if img, err := service.CaptureRegionScaled(x, y, w, h, capScale); err == nil {
						sig = imageSignature(img)
					}
				}
				title := ""
				if hwnd, err := service.GetForegroundWindow(); err == nil {
					title, _ = service.GetWindowText(hwnd)
				}
				return sig, title
			}

			start := time.Now()
			baseSig, baseTitle := snapshot()
			changed, reason, lastDiff := false, "timeout", 0.0
			polls := 0
			for time.Since(start) < time.Duration(timeout)*time.Millisecond {
				time.Sleep(time.Duration(interval) * time.Millisecond)
				polls++
				sig, title := snapshot()
				if mode != "title" && len(sig) > 0 {
					lastDiff = meanAbsDiff(baseSig, sig)
					if lastDiff >= threshold {
						changed, reason = true, "pixels_changed"
					}
				}
				if !changed && mode != "pixels" {
					if needle != "" {
						if strings.Contains(strings.ToLower(title), strings.ToLower(needle)) {
							changed, reason = true, "title_contains"
						}
					} else if title != baseTitle {
						changed, reason = true, "title_changed"
					}
				}
				if changed {
					break
				}
			}
			_, finalTitle := snapshot()
			return asJSON(map[string]interface{}{
				"ok": true, "changed": changed, "reason": reason,
				"elapsed_ms": time.Since(start).Milliseconds(), "polls": polls,
				"pixel_diff": lastDiff, "threshold": threshold,
				"title_before": baseTitle, "title_after": finalTitle,
				"watched_region": []int{x, y, w, h}, "mode": mode,
			}), nil
		},
	}
}

// WaitTool 创建等待工具
func WaitTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name:        "Wait-Tool",
		Description: "Pauses execution for specified duration in seconds. Use when waiting for applications to launch/load, UI animations to complete, page content to render, dialogs to appear.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"duration": map[string]interface{}{
					"type":        "integer",
					"description": "Duration to wait in seconds",
					"minimum":     1,
				},
			},
			"required": []string{"duration"},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			duration, ok := toInt(params["duration"])
			if !ok {
				return nil, fmt.Errorf("duration must be an integer")
			}

			time.Sleep(time.Duration(duration) * time.Second)
			return fmt.Sprintf("Waited for %d seconds.", duration), nil
		},
	}
}

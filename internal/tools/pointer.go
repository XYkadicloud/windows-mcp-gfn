package tools

import (
	"fmt"
	"strings"

	"github.com/difyz9/windows-mcp-go/internal/desktop"
	"github.com/difyz9/windows-mcp-go/internal/mcp"
)

func parsePoints(v interface{}) ([][2]int, error) {
	if v == nil {
		return nil, nil
	}
	list, ok := v.([]interface{})
	if !ok {
		return nil, fmt.Errorf("points must be an array of [x,y] pairs, e.g. [[100,200],[300,240]]")
	}
	out := make([][2]int, 0, len(list))
	for i, item := range list {
		pair, ok := item.([]interface{})
		if !ok || len(pair) != 2 {
			return nil, fmt.Errorf("points[%d] must be [x,y]", i)
		}
		x, ok1 := toInt(pair[0])
		y, ok2 := toInt(pair[1])
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("points[%d] must contain integers", i)
		}
		out = append(out, [2]int{x, y})
	}
	return out, nil
}

// PointerModeTool 把三种指针输入模式统一到一个工具里：
//
//	teleport —— 瞬移（SetCursorPos），保留现有 Move-Tool 行为；
//	trackpad —— 连续相对滑动 + 缓动 + 抖动，像触控板平移，适合 pointer lock / 云游戏；
//	touch    —— Windows 触控注入（PT_TOUCH），产生 pointerType=touch 的 trusted 事件。
func PointerModeTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name: "Pointer-Mode-Tool",
		Description: "Move/actuate the pointer in one of THREE modes, plus a read-only capability probe. " +
			"(1) mode='teleport': jump directly to absolute x,y with SetCursorPos (the classic Move-Tool behaviour; optionally click). " +
			"(2) mode='trackpad': glide like a finger on a trackpad -- many small CONTINUOUS RELATIVE mouse deltas with human easing, " +
			"optional spatial+timing jitter (jitter>0) to look less robotic, and an exact final landing. " +
			"Use dx/dy (relative) or to_x/to_y (absolute target converted to relative). Works under pointer lock / cloud game streams. " +
			"(3) mode='touch': real Windows touch injection via InitializeTouchInjection + InjectTouchInput (POINTER_TOUCH_INFO, PT_TOUCH); " +
			"generates WM_POINTER/WM_TOUCH so Chrome raises trusted pointerType='touch' events. " +
			"(4) mode='capability': report which of the three modes actually work on this host (no visible action). " +
			"IMPORTANT: some Windows installs reject InjectTouchInput system-wide. On such a host, mode='touch' AUTOMATICALLY performs " +
			"an equivalent mouse action (tap/hold -> teleport+click; swipe -> trackpad glide) and returns touch_supported=false, " +
			"effective_mode and fallback_reason; it never pretends touch events were delivered. Call mode='capability' first if you need to know. " +
			"ALL modes are injected user-mode input (LLKHF_INJECTED/LLMHF_INJECTED), NOT physical HID; jitter reduces but does NOT guarantee bypassing any bot check. " +
			"For ordinary single-frame screenshots use Screenshot-Tool; for video-like content use Capture-Frames-Tool.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"mode": map[string]interface{}{
					"type":        "string",
					"enum":        []string{"teleport", "trackpad", "touch", "capability"},
					"default":     "teleport",
					"description": "teleport = instant absolute jump; trackpad = smooth relative glide (+jitter); touch = Windows touch injection (auto-falls back to mouse if unsupported); capability = read-only host support report",
				},
				// --- teleport ---
				"x": map[string]interface{}{"type": "integer", "description": "teleport: absolute target X; touch: single contact X when points is omitted"},
				"y": map[string]interface{}{"type": "integer", "description": "teleport: absolute target Y; touch: single contact Y when points is omitted"},
				"click": map[string]interface{}{
					"type": "boolean", "default": false,
					"description": "teleport: also click at x,y after moving",
				},
				"button": map[string]interface{}{
					"type": "string", "enum": []string{"left", "right", "middle"}, "default": "left",
					"description": "teleport: button used when click=true",
				},
				// --- trackpad ---
				"dx":   map[string]interface{}{"type": "integer", "description": "trackpad: relative X delta in pixels (can be negative)"},
				"dy":   map[string]interface{}{"type": "integer", "description": "trackpad: relative Y delta in pixels (can be negative)"},
				"to_x": map[string]interface{}{"type": "integer", "description": "trackpad: absolute target X; if present (with to_y) it overrides dx/dy and is converted to a relative delta"},
				"to_y": map[string]interface{}{"type": "integer", "description": "trackpad: absolute target Y"},
				"steps": map[string]interface{}{
					"type": "integer", "default": 30, "minimum": 2, "maximum": 600,
					"description": "trackpad/touch: number of interpolation steps (trackpad default 30, touch default 24)",
				},
				"duration_ms": map[string]interface{}{
					"type": "integer", "default": 400, "minimum": 0, "maximum": 60000,
					"description": "trackpad/touch: total glide duration (trackpad default 400, touch multi-point default 500)",
				},
				"jitter": map[string]interface{}{
					"type": "integer", "default": 0, "minimum": 0, "maximum": 20,
					"description": "trackpad: spatial jitter amplitude in pixels. 0=off. >0 adds low-frequency drift + perpendicular wobble + randomized step timing, which reduces (but does NOT guarantee) behavioural bot-detection signatures",
				},
				"easing": map[string]interface{}{
					"type": "string", "enum": []string{"human", "smoothstep", "linear"}, "default": "human",
					"description": "trackpad: motion curve. human = slow-in/accelerate/decelerate cubic, closest to a real hand",
				},
				// --- touch ---
				"points": map[string]interface{}{
					"type":        "array",
					"description": "touch: absolute screen coordinates, e.g. [[100,200],[300,240]]. One point = tap/hold; multiple = swipe along the interpolated path",
					"items": map[string]interface{}{
						"type": "array", "items": map[string]interface{}{"type": "integer"},
						"minItems": 2, "maxItems": 2,
					},
				},
				"action": map[string]interface{}{
					"type": "string", "enum": []string{"tap", "swipe", "hold"}, "default": "tap",
					"description": "touch: tap=short press, hold=long press, swipe=move along points (auto-selected when points has >1 entry)",
				},
				"hold_ms": map[string]interface{}{
					"type": "integer", "default": 80, "minimum": 0, "maximum": 30000,
					"description": "touch: press duration (defaults: tap 80, hold 800, swipe 40)",
				},
				"contact": map[string]interface{}{
					"type": "integer", "default": 4, "minimum": 1, "maximum": 50,
					"description": "touch: contact-area radius in pixels",
				},
			},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			// 未显式给出的参数取自 Settings-Tool，图形面板调完立即生效。
			cfg := service.GetSettings().Pointer
			p := desktop.PointerParams{
				Mode:       strings.ToLower(strArg(params, "mode", cfg.Mode)),
				X:          intArgD(params, "x", 0),
				Y:          intArgD(params, "y", 0),
				DX:         intArgD(params, "dx", 0),
				DY:         intArgD(params, "dy", 0),
				Steps:      intArgD(params, "steps", cfg.Steps),
				DurationMs: intArgD(params, "duration_ms", cfg.DurationMs),
				Jitter:     intArgD(params, "jitter", cfg.JitterPx),
				Easing:     strArg(params, "easing", cfg.Easing),
				Action:     strArg(params, "action", ""),
				HoldMs:     intArgD(params, "hold_ms", 0),
				Contact:    intArgD(params, "contact", 0),
				Button:     strArg(params, "button", ""),
				Click:      boolArg(params, "click", false),
			}
			if _, ok := params["to_x"]; ok {
				p.HasTo = true
				p.ToX = intArgD(params, "to_x", 0)
				p.ToY = intArgD(params, "to_y", 0)
			}
			pts, err := parsePoints(params["points"])
			if err != nil {
				return nil, err
			}
			p.Points = pts
			res, err := service.PointerMove(p)
			if err != nil {
				return nil, err
			}
			return asJSON(res), nil
		},
	}
}

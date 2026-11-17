package tools

import (
	"fmt"
	"time"

	"github.com/difyz9/windows-mcp-go/internal/desktop"
	"github.com/difyz9/windows-mcp-go/internal/mcp"
)

// ClickTool 创建点击工具
func ClickTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name:        "Click-Tool",
		Description: "Performs mouse clicks at specified SCREEN coordinates [x, y]. Supports button types: left (default), right (context menu), middle. Supports clicks: 1 (single), 2 (double), 3 (triple). " +
			"If you got coordinates from a scaled screenshot, convert them with Screenshot-Tool meta image_to_screen first. " +
			"Set verify=true to capture a small fingerprint of the clicked area before/after and report whether the screen actually changed.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"loc": map[string]interface{}{
					"type":        "array",
					"description": "Coordinates [x, y] to click",
					"items": map[string]interface{}{
						"type": "integer",
					},
					"minItems": 2,
					"maxItems": 2,
				},
				"button": map[string]interface{}{
					"type":        "string",
					"description": "Mouse button to use",
					"enum":        []string{"left", "right", "middle"},
					"default":     "left",
				},
				"clicks": map[string]interface{}{
					"type":        "integer",
					"description": "Number of clicks",
					"default":     1,
					"minimum":     1,
					"maximum":     3,
				},
				"verify": map[string]interface{}{
					"type":        "boolean",
					"default":     false,
					"description": "Compare a 16x16 fingerprint of the clicked area before/after; returns visual_change and diff (no image is sent).",
				},
			},
			"required": []string{"loc"},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			// 解析参数（错误信息直接给出可复制的调用示例）
			locRaw, ok := params["loc"].([]interface{})
			if !ok || len(locRaw) != 2 {
				return nil, fmt.Errorf("loc is required: pass SCREEN coordinates as {\"loc\":[940,580]}. Get them from State-Tool, or from Screenshot-Tool meta image_to_screen if the image was scaled")
			}

			x, ok1 := toInt(locRaw[0])
			y, ok2 := toInt(locRaw[1])
			if !ok1 || !ok2 {
				return nil, fmt.Errorf("loc coordinates must be integers, e.g. {\"loc\":[940,580]}")
			}

			button := "left"
			if b, ok := params["button"].(string); ok {
				button = b
			}

			clicks := 1
			if c, ok := toInt(params["clicks"]); ok {
				clicks = c
			}

			verify := boolArg(params, "verify", false)
			var beforeSig, afterSig []byte
			var titleBefore, titleAfter string
			var vx, vy, vw, vh int
			if verify {
				sw, sh, err := service.GetScreenSize()
				if err == nil {
					vw, vh = 240, 180
					vx, vy = x-vw/2, y-vh/2
					if vx < 0 {
						vx = 0
					}
					if vy < 0 {
						vy = 0
					}
					if vx+vw > sw {
						vx = sw - vw
					}
					if vy+vh > sh {
						vy = sh - vh
					}
					if img, e := service.CaptureRegionScaled(vx, vy, vw, vh, 0.5); e == nil {
						beforeSig = imageSignature(img)
					}
				}
				if hwnd, err := service.GetForegroundWindow(); err == nil {
					titleBefore, _ = service.GetWindowText(hwnd)
				}
			}

			// 执行点击
			if err := service.Click(x, y, button, clicks); err != nil {
				return nil, fmt.Errorf("failed to click: %v", err)
			}

			res := map[string]interface{}{
				"ok": true, "clicked": true, "button": button, "clicks": clicks,
				"x": x, "y": y,
			}
			if verify {
				time.Sleep(140 * time.Millisecond)
				if img, e := service.CaptureRegionScaled(vx, vy, vw, vh, 0.5); e == nil {
					afterSig = imageSignature(img)
				}
				if hwnd, err := service.GetForegroundWindow(); err == nil {
					titleAfter, _ = service.GetWindowText(hwnd)
				}
				diff := meanAbsDiff(beforeSig, afterSig)
				res["visual_change"] = diff >= 2.0
				res["visual_diff"] = diff
				res["title_before"] = titleBefore
				res["title_after"] = titleAfter
				res["title_changed"] = titleBefore != titleAfter
				res["verify_region"] = []int{vx, vy, vw, vh}
				if diff < 2.0 && titleBefore == titleAfter {
					res["warning"] = "No visible change detected. The click may have missed, or the target UI redraws slower than 140 ms; take a Screenshot-Tool frame to confirm."
				}
			}
			return asJSON(res), nil
		},
	}
}

// toInt 辅助函数：将 interface{} 转换为 int
func toInt(v interface{}) (int, bool) {
	switch val := v.(type) {
	case int:
		return val, true
	case int32:
		return int(val), true
	case int64:
		return int(val), true
	case float64:
		return int(val), true
	case float32:
		return int(val), true
	default:
		return 0, false
	}
}

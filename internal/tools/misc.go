package tools

import (
	"fmt"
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

			preDelay := intArgD(params, "pre_move_delay_ms", 50)
			if err := service.Scroll(x, y, scrollType, direction, wheelTimes, preDelay); err != nil {
				return nil, fmt.Errorf("failed to scroll: %v", err)
			}

			return fmt.Sprintf("Scrolled %s %s at position (%d,%d).", direction, scrollType, x, y), nil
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

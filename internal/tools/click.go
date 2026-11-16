package tools

import (
	"fmt"

	"github.com/difyz9/windows-mcp-go/internal/desktop"
	"github.com/difyz9/windows-mcp-go/internal/mcp"
)

// ClickTool 创建点击工具
func ClickTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name:        "Click-Tool",
		Description: "Performs mouse clicks at specified coordinates [x, y]. Supports button types: left (default), right (context menu), middle. Supports clicks: 1 (single), 2 (double), 3 (triple). Always use coordinates from State-Tool output to ensure accuracy.",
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
			},
			"required": []string{"loc"},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			// 解析参数
			locRaw, ok := params["loc"].([]interface{})
			if !ok || len(locRaw) != 2 {
				return nil, fmt.Errorf("loc must be an array of 2 integers [x, y]")
			}

			x, ok1 := toInt(locRaw[0])
			y, ok2 := toInt(locRaw[1])
			if !ok1 || !ok2 {
				return nil, fmt.Errorf("loc coordinates must be integers")
			}

			button := "left"
			if b, ok := params["button"].(string); ok {
				button = b
			}

			clicks := 1
			if c, ok := toInt(params["clicks"]); ok {
				clicks = c
			}

			// 执行点击
			if err := service.Click(x, y, button, clicks); err != nil {
				return nil, fmt.Errorf("failed to click: %v", err)
			}

			clickType := map[int]string{1: "Single", 2: "Double", 3: "Triple"}
			return fmt.Sprintf("%s clicked %s button at (%d,%d).", 
				clickType[clicks], button, x, y), nil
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

package tools

import (
	"fmt"

	"github.com/difyz9/windows-mcp-go/internal/desktop"
	"github.com/difyz9/windows-mcp-go/internal/mcp"
)

// TypeTool 创建文本输入工具
func TypeTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name:        "Type-Tool",
		Description: "Types text at specified coordinates [x, y]. Set clear=True to clear existing text first (Ctrl+A then type), clear=False to append. Set press_enter=True to submit after typing. Always click on the target input field first to ensure focus.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"loc": map[string]interface{}{
					"type":        "array",
					"description": "Coordinates [x, y] to type at",
					"items": map[string]interface{}{
						"type": "integer",
					},
					"minItems": 2,
					"maxItems": 2,
				},
				"text": map[string]interface{}{
					"type":        "string",
					"description": "Text to type",
				},
				"clear": map[string]interface{}{
					"type":        "boolean",
					"description": "Clear existing text before typing",
					"default":     false,
				},
				"press_enter": map[string]interface{}{
					"type":        "boolean",
					"description": "Press Enter after typing",
					"default":     false,
				},
				"char_delay_ms": map[string]interface{}{
					"type":        "integer",
					"description": "Per-character delay in ms (default 10, 0 = fastest). Lower it for bulk text to cut latency; raise it if an app drops characters.",
					"minimum":     0,
					"maximum":     200,
					"default":     10,
				},
			},
			"required": []string{"text"},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			// loc 可选：省略时直接用当前光标位置，省掉一次前置点击。
			x, y, haveLoc := -1, -1, false
			if locRaw, ok := params["loc"].([]interface{}); ok && len(locRaw) == 2 {
				vx, ok1 := toInt(locRaw[0])
				vy, ok2 := toInt(locRaw[1])
				if !ok1 || !ok2 {
					return nil, fmt.Errorf("loc coordinates must be integers, e.g. {\"loc\":[500,300]}")
				}
				x, y, haveLoc = vx, vy, true
			} else if locRaw != nil {
				return nil, fmt.Errorf("loc must be [x,y] or omitted (omitted = type at the current cursor)")
			}
			if !haveLoc {
				var err error
				x, y, err = service.GetCursorPosition()
				if err != nil {
					return nil, fmt.Errorf("cannot read current cursor: %v (pass loc explicitly)", err)
				}
			}

			// 解析文本
			text, ok := params["text"].(string)
			if !ok || text == "" {
				return nil, fmt.Errorf("text is required: pass {\"text\":\"hello\"}; loc is optional and defaults to the current cursor")
			}

			// 解析选项
			clear := false
			if c, ok := params["clear"].(bool); ok {
				clear = c
			}

			pressEnter := false
			if p, ok := params["press_enter"].(bool); ok {
				pressEnter = p
			}

			// 显式给 loc 时先点击取焦点；省略 loc 时假定目标已经聚焦。
			if haveLoc {
				if err := service.Click(x, y, "left", 1); err != nil {
					return nil, fmt.Errorf("failed to click before typing: %v", err)
				}
			}

			// 输入文本（默认延迟来自 Settings-Tool）
			charDelay := service.GetSettings().Input.CharDelayMs
			if v, ok := toInt(params["char_delay_ms"]); ok {
				charDelay = v
			}
			if err := service.TypeText(text, clear, charDelay); err != nil {
				return nil, fmt.Errorf("failed to type text: %v", err)
			}

			// 如果需要按回车
			if pressEnter {
				if err := service.ExecuteShortcut("enter"); err != nil {
					return nil, fmt.Errorf("failed to press enter: %v", err)
				}
			}

			return fmt.Sprintf("Typed '%s' at (%d,%d).", text, x, y), nil
		},
	}
}

// DragTool 创建拖拽工具
func DragTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name:        "Drag-Tool",
		Description: "Performs drag-and-drop from current mouse position to destination coordinates [x, y]. Click or move to source position first, then call this tool with target coordinates. Use for moving files, reordering items, resizing windows, or any drag-drop UI interactions.",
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
				"delay_ms": map[string]interface{}{
					"type":        "integer",
					"description": "Per-step settle delay in ms (default 100, total 250ms). Lower to 20-40 for faster drags on responsive apps.",
					"minimum":     0,
					"maximum":     1000,
					"default":     100,
				},
			},
			"required": []string{"to_loc"},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			locRaw, ok := params["to_loc"].([]interface{})
			if !ok || len(locRaw) != 2 {
				return nil, fmt.Errorf("to_loc must be an array of 2 integers [x, y]")
			}

			toX, ok1 := toInt(locRaw[0])
			toY, ok2 := toInt(locRaw[1])
			if !ok1 || !ok2 {
				return nil, fmt.Errorf("to_loc coordinates must be integers")
			}

			// 获取当前鼠标位置作为起始点
			fromX, fromY, err := service.GetCursorPosition()
			if err != nil {
				return nil, fmt.Errorf("failed to get cursor position: %v", err)
			}

			// 执行拖拽（默认步延迟来自 Settings-Tool）
			delay := service.GetSettings().Input.DragDelayMs
			if v, ok := toInt(params["delay_ms"]); ok {
				delay = v
			}
			if err := service.DragMouse(fromX, fromY, toX, toY, delay); err != nil {
				return nil, fmt.Errorf("failed to drag: %v", err)
			}

			return fmt.Sprintf("Dragged from (%d,%d) to (%d,%d).", fromX, fromY, toX, toY), nil
		},
	}
}

// ShortcutTool 创建快捷键工具
func ShortcutTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name:        "Shortcut-Tool",
		Description: "Executes keyboard shortcuts using key combinations separated by +. Examples: \"ctrl+c\" (copy), \"ctrl+v\" (paste), \"alt+tab\" (switch apps), \"win+r\" (Run dialog), \"win\" (Start menu), \"ctrl+shift+esc\" (Task Manager). Use for quick actions and system commands.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"shortcut": map[string]interface{}{
					"type":        "string",
					"description": "Keyboard shortcut (e.g., 'ctrl+c', 'alt+tab')",
				},
				"hold_ms": map[string]interface{}{
					"type":        "integer",
					"description": "Main key hold duration in ms (default 50). Lower to 10-20 for faster shortcuts.",
					"minimum":     0,
					"maximum":     500,
					"default":     50,
				},
			},
			"required": []string{"shortcut"},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			shortcut, ok := params["shortcut"].(string)
			if !ok {
				return nil, fmt.Errorf("shortcut must be a string")
			}

			hold := service.GetSettings().Input.ShortcutHoldMs
			if v, ok := toInt(params["hold_ms"]); ok {
				hold = v
			}
			if err := service.ExecuteShortcut(shortcut, hold); err != nil {
				return nil, fmt.Errorf("failed to execute shortcut: %v", err)
			}

			return fmt.Sprintf("Pressed %s.", shortcut), nil
		},
	}
}

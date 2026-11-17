package tools

import (
	"fmt"
	"strings"
	"time"

	"github.com/difyz9/windows-mcp-go/internal/desktop"
	"github.com/difyz9/windows-mcp-go/internal/mcp"
)

// FormFillTool 把「点击输入框 → 输入 → 回车」合成一次 MCP 调用。
// 普通办公/浏览场景里这是最高频的三连，合并后往返从 3 次降到 1 次。
// method=paste 走剪贴板 + Ctrl+V，长文本比逐字符 SendInput 快一个数量级。
func FormFillTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name: "Form-Fill-Tool",
		Description: "ONE call to click a field, enter text and optionally press Enter. " +
			"method='auto' (default) uses type for short text and clipboard paste for long text; " +
			"'paste' sets the clipboard then sends Ctrl+V (fast, handles CJK text reliably); " +
			"'type' uses KEYEVENTF_UNICODE character by character. " +
			"loc omitted means 'use the currently focused field'. Returns the chosen method and elapsed time.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"loc":           map[string]interface{}{"type": "array", "description": "Optional [x,y] screen coordinate of the input field", "items": map[string]interface{}{"type": "integer"}, "minItems": 2, "maxItems": 2},
				"text":          map[string]interface{}{"type": "string", "description": "Text to enter"},
				"clear":         map[string]interface{}{"type": "boolean", "default": false, "description": "Ctrl+A before entering"},
				"press_enter":   map[string]interface{}{"type": "boolean", "default": false},
				"method":        map[string]interface{}{"type": "string", "enum": []string{"auto", "type", "paste"}, "default": "auto"},
				"char_delay_ms": map[string]interface{}{"type": "integer", "default": -1, "description": "Per-character delay for method=type; -1 uses the Settings-Tool default"},
			},
			"required": []string{"text"},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			text, ok := params["text"].(string)
			if !ok {
				return nil, fmt.Errorf("text is required: {\"text\":\"hello\"}")
			}
			x, y, haveLoc := -1, -1, false
			if locRaw, exists := params["loc"]; exists && locRaw != nil {
				arr, shapeOK := locRaw.([]interface{})
				if !shapeOK || len(arr) != 2 {
					return nil, fmt.Errorf("loc must be [x,y] integers, e.g. {\"loc\":[500,300]}")
				}
				vx, ok1 := toInt(arr[0])
				vy, ok2 := toInt(arr[1])
				if !ok1 || !ok2 {
					return nil, fmt.Errorf("loc must be [x,y] integers, e.g. {\"loc\":[500,300]}")
				}
				x, y, haveLoc = vx, vy, true
			}
			doClear := boolArg(params, "clear", false)
			pressEnter := boolArg(params, "press_enter", false)
			method := strings.ToLower(strArg(params, "method", "auto"))
			if method != "auto" && method != "type" && method != "paste" {
				return nil, fmt.Errorf("method must be auto, type or paste (got %q)", method)
			}
			if method == "auto" {
				method = "type"
				if len([]rune(text)) > 40 {
					method = "paste"
				}
			}
			started := time.Now()

			if haveLoc {
				if err := service.Click(x, y, "left", 1); err != nil {
					return nil, fmt.Errorf("cannot focus field at (%d,%d): %v", x, y, err)
				}
			}
			if doClear {
				if err := service.ExecuteShortcut("ctrl+a", 20); err != nil {
					return nil, err
				}
			}
			if method == "paste" {
				if err := service.SetClipboardText(text); err != nil {
					return nil, fmt.Errorf("clipboard paste failed: %v", err)
				}
				if err := service.ExecuteShortcut("ctrl+v", 30); err != nil {
					return nil, fmt.Errorf("Ctrl+V failed: %v", err)
				}
			} else {
				delay := service.GetSettings().Input.CharDelayMs
				if v, ok := toInt(params["char_delay_ms"]); ok && v >= 0 {
					delay = v
				}
				if err := service.TypeText(text, false, delay); err != nil {
					return nil, err
				}
			}
			if pressEnter {
				if err := service.ExecuteShortcut("enter", 30); err != nil {
					return nil, err
				}
			}
			return asJSON(map[string]interface{}{
				"ok": true, "method": method, "chars": len([]rune(text)),
				"clicked_loc": haveLoc, "x": x, "y": y,
				"cleared": doClear, "pressed_enter": pressEnter,
				"elapsed_ms": time.Since(started).Milliseconds(),
				"note":       "This tool sends real input to the focused window. Check the foreground window with Status-Tool first if unsure.",
			}), nil
		},
	}
}

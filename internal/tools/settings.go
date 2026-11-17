package tools

import (
	"fmt"
	"strings"

	"github.com/difyz9/windows-mcp-go/internal/desktop"
	"github.com/difyz9/windows-mcp-go/internal/mcp"
)

// SettingsTool 是图形面板的数据面：get / set / reset。
// set 使用局部 patch（例如 {"screenshot":{"format":"jpeg","quality":75}}），
// 未给的字段保持不变；范围在 desktop.Settings.normalize() 里收敛。
func SettingsTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name: "Settings-Tool",
		Description: "Read or update runtime settings persisted as JSON next to the service executable. " +
			"action='get' returns the full config; action='set' applies a PARTIAL patch (nested objects allowed); " +
			"action='reset' restores defaults. The graphical control panel uses this same tool, so settings are shared. " +
			"Settings are process-wide and take effect on the NEXT tool call (no restart needed).",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"action": map[string]interface{}{
					"type": "string", "enum": []string{"get", "set", "reset"}, "default": "get",
				},
				"patch": map[string]interface{}{
					"type":        "object",
					"description": "Partial settings object for action='set', e.g. {\"screenshot\":{\"format\":\"jpeg\",\"quality\":75},\"pointer\":{\"jitter_px\":2}}",
				},
			},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			action := strings.ToLower(strArg(params, "action", "get"))
			switch action {
			case "get", "":
				return asJSON(map[string]interface{}{
					"ok": true, "action": "get",
					"settings": service.GetSettings(),
					"file":     service.SettingsFilePath(),
				}), nil
			case "reset":
				cfg, err := service.ResetSettings()
				if err != nil {
					return nil, err
				}
				return asJSON(map[string]interface{}{"ok": true, "action": "reset", "settings": cfg, "file": service.SettingsFilePath()}), nil
			case "set":
				patch, ok := params["patch"].(map[string]interface{})
				if !ok || len(patch) == 0 {
					return nil, fmt.Errorf("action='set' needs a non-empty 'patch' object, e.g. {\"screenshot\":{\"format\":\"jpeg\"}}")
				}
				cfg, err := service.ApplySettingsPatch(patch)
				if err != nil {
					return nil, err
				}
				return asJSON(map[string]interface{}{"ok": true, "action": "set", "settings": cfg, "file": service.SettingsFilePath()}), nil
			default:
				return nil, fmt.Errorf("action must be get, set or reset (got %q)", action)
			}
		},
	}
}

// StatusTool 一次调用返回连接面板需要的状态，不用 AI 拼 3 个工具。
func StatusTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name: "Status-Tool",
		Description: "One-call dashboard: session mode, pointer-lock hint, foreground window title/rect, system cursor position/visibility, held key count and the active settings summary. " +
			"Read-only: sends no keyboard/mouse input. Note that the browser's real pointer-lock flag is not exposed to Win32; the hint reflects this service's mode, not a browser query.",
		InputSchema: map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			status := service.SessionStatus()
			cx, cy, cerr := service.GetCursorPosition()
			if cerr == nil {
				status["cursor"] = map[string]interface{}{"x": cx, "y": cy}
			}
			status["settings"] = service.GetSettings()
			return asJSON(status), nil
		},
	}
}

// SessionModeTool 解决「一次 Esc 既退锁定又关游戏菜单」的问题。
// ui：释放所有按键 → Ctrl+L 让浏览器地址栏拿焦点（失去焦点会释放 pointer lock）→ Esc 只清地址栏。
// game：切回相对位移模式，可选隐藏系统光标。
func SessionModeTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name: "Session-Mode-Tool",
		Description: "Switch between UI mode (click menus / read text) and game mode (pointer lock + relative mouse). " +
			"mode='ui' releases held keys and exits pointer lock WITHOUT sending Esc into the page content: it focuses the browser omnibox with Ctrl+L first, then presses Esc there. " +
			"mode='game' switches the pointer default to trackpad and optionally hides the Windows cursor (setting safety.hide_cursor_on_stream, default off). " +
			"mode='status' is read-only. The browser never exposes its real pointer-lock flag to Win32, so all results are explicitly labelled as hints; " +
			"confirm visually with Screenshot-Tool on the target game once before relying on it.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"mode": map[string]interface{}{
					"type": "string", "enum": []string{"ui", "game", "status"}, "default": "status",
					"description": "ui = exit pointer lock and use teleport clicks; game = relative input for the stream; status = report only",
				},
			},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			mode := strings.ToLower(strArg(params, "mode", "status"))
			if mode == "status" {
				return asJSON(service.SessionStatus()), nil
			}
			res, err := service.SetSessionMode(mode)
			if err != nil {
				return nil, err
			}
			return asJSON(res), nil
		},
	}
}

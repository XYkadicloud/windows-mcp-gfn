package tools

import (
	"fmt"
	"strings"

	"github.com/difyz9/windows-mcp-go/internal/desktop"
	"github.com/difyz9/windows-mcp-go/internal/mcp"
	"github.com/difyz9/windows-mcp-go/internal/uiautomation"
)

// WindowListTool 列出所有可见顶层窗口。普通桌面操控的第一步是「确认要点哪个窗口」，
// 这条工具一次给全标题/类/矩形/PID，避免误点到后面的 CMD。
func WindowListTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name: "Window-List-Tool",
		Description: "List visible top-level windows with title, class, PID and screen rectangle. " +
			"Use this before focusing/clicking to confirm you target the right window. " +
			"Optional filter matches title or class (case-insensitive substring). Read-only.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"filter": map[string]interface{}{"type": "string", "description": "Optional title/class substring filter"},
				"limit":  map[string]interface{}{"type": "integer", "default": 50, "minimum": 1, "maximum": 200},
			},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			ua, err := uiautomation.NewUIAutomation()
			if err != nil {
				return nil, err
			}
			defer ua.Close()
			root, err := ua.GetRootElement()
			if err != nil {
				return nil, err
			}
			defer root.Release()
			kids, err := root.GetChildren()
			if err != nil {
				return nil, err
			}
			filter := strings.ToLower(strArg(params, "filter", ""))
			limit := intArgD(params, "limit", 50)
			items := make([]map[string]interface{}, 0, len(kids))
			for _, e := range kids {
				info, err := e.GetInfo()
				e.Release()
				if err != nil || info == nil {
					continue
				}
				if filter != "" && !strings.Contains(strings.ToLower(info.Name), filter) &&
					!strings.Contains(strings.ToLower(info.ClassName), filter) {
					continue
				}
				r := info.BoundingRect
				if r.Width < 8 || r.Height < 8 {
					continue
				}
				items = append(items, map[string]interface{}{
					"hwnd": info.NativeHandle, "title": info.Name, "class": info.ClassName,
					"pid":  info.ProcessID,
					"rect": map[string]interface{}{"x": r.Left, "y": r.Top, "w": r.Width, "h": r.Height},
				})
				if len(items) >= limit {
					break
				}
			}
			return asJSON(map[string]interface{}{"ok": true, "count": len(items), "windows": items, "backend": uiautomation.Backend}), nil
		},
	}
}

// FindElementTool 在前台窗口的 Win32 控件树里按名称/class 查找元素，
// 返回可直接喂给 Click-Tool 的中心坐标。比「截图猜坐标」稳定得多。
func FindElementTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name: "Find-Element-Tool",
		Description: "Find window/control elements by name or class in the foreground window's Win32 tree. " +
			"Returns each match's center SCREEN coordinate, title, class, control type and rectangle, " +
			"so Click-Tool can be called without guessing from a screenshot. " +
			"Backend is a Win32 HWND tree (not browser DOM). Read-only: sends no click.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"text":  map[string]interface{}{"type": "string", "description": "Case-insensitive substring of element name/class"},
				"limit": map[string]interface{}{"type": "integer", "default": 20, "minimum": 1, "maximum": 100},
			},
			"required": []string{"text"},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			needle := strings.ToLower(strings.TrimSpace(strArg(params, "text", "")))
			if needle == "" {
				return nil, fmt.Errorf("text is required, e.g. {\"text\":\"保存\"} (matches name or class)")
			}
			ua, err := uiautomation.NewUIAutomation()
			if err != nil {
				return nil, err
			}
			defer ua.Close()
			hwnd, err := service.GetForegroundWindow()
			if err != nil {
				return nil, err
			}
			window, err := ua.ElementFromHandle(uintptr(hwnd))
			if err != nil {
				return nil, err
			}
			defer window.Release()
			elems := []*uiautomation.Element{window}
			if desc, err := window.GetDescendants(); err == nil {
				elems = append(elems, desc...)
			}
			limit := intArgD(params, "limit", 20)
			out := make([]map[string]interface{}, 0, limit)
			for _, e := range elems {
				info, err := e.GetInfo()
				if e != window {
					e.Release()
				}
				if err != nil || info == nil {
					continue
				}
				if !strings.Contains(strings.ToLower(info.Name), needle) &&
					!strings.Contains(strings.ToLower(info.ClassName), needle) {
					continue
				}
				r := info.BoundingRect
				if r.Width < 4 || r.Height < 4 || r.Left < -10000 || r.Top < -10000 {
					continue
				}
				out = append(out, map[string]interface{}{
					"name": info.Name, "class": info.ClassName, "type": info.ControlType,
					"hwnd":       info.NativeHandle,
					"rect":       map[string]interface{}{"x": r.Left, "y": r.Top, "w": r.Width, "h": r.Height},
					"center":     []int{r.Left + r.Width/2, r.Top + r.Height/2},
					"click_hint": "Click-Tool {\"loc\":[" + fmt.Sprintf("%d,%d", r.Left+r.Width/2, r.Top+r.Height/2) + "]}",
				})
				if len(out) >= limit {
					break
				}
			}
			return asJSON(map[string]interface{}{
				"ok": true, "query": needle, "count": len(out), "matches": out,
				"backend": uiautomation.Backend,
				"note":    "Win32 HWND tree only; Chrome page contents are not exposed here. Use OCR-Tool or Screenshot-Tool for web pages.",
			}), nil
		},
	}
}

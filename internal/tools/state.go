package tools

import (
	"fmt"
	"strings"

	"github.com/difyz9/windows-mcp-go/internal/desktop"
	"github.com/difyz9/windows-mcp-go/internal/mcp"
	"github.com/difyz9/windows-mcp-go/internal/uiautomation"
)

// StateTool 创建状态工具
func StateTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name:        "State-Tool",
		Description: "Captures complete desktop state: system info, screen size, active window, cursor position, and a Win32 window-tree listing of visible windows/controls with coordinates. Set use_vision=True to include a screenshot. Always call this first to understand the current desktop state before taking actions. Note: browser DOM text is NOT exposed by this service; use Screenshot-Tool for a single frame or Capture-Frames-Tool for video/animation/queue changes.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"use_vision": map[string]interface{}{
					"type":        "boolean",
					"description": "Include screenshot in the response",
					"default":     false,
				},
				"use_dom": map[string]interface{}{
					"type":        "boolean",
					"description": "Legacy flag. Browser DOM text is NOT available (win32-window-tree backend); setting true only prints guidance to use Screenshot-Tool / Capture-Frames-Tool. Prefer leaving it false.",
					"default":     false,
				},
			},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			useVision := false
			if v, ok := params["use_vision"].(bool); ok {
				useVision = v
			}

			useDom := false
			if d, ok := params["use_dom"].(bool); ok {
				useDom = d
			}

			// 获取桌面状态
			state, err := getDesktopState(service, useVision, useDom)
			if err != nil {
				return nil, fmt.Errorf("failed to get desktop state: %v", err)
			}

			return state, nil
		},
	}
}

// getDesktopState 获取桌面状态
func getDesktopState(service *desktop.Service, useVision, useDom bool) (string, error) {
	// 获取屏幕尺寸
	width, height, err := service.GetScreenSize()
	if err != nil {
		return "", err
	}

	// 获取系统信息
	sysInfo, err := service.GetSystemInfo()
	if err != nil {
		return "", err
	}

	// 获取前台窗口
	hwnd, err := service.GetForegroundWindow()
	var windowTitle string
	if err == nil {
		windowTitle, _ = service.GetWindowText(hwnd)
	}

	// 获取鼠标位置
	x, y, _ := service.GetCursorPosition()

	var stateBuilder strings.Builder
	stateBuilder.WriteString(fmt.Sprintf(`Desktop State:
System: %s %s
Computer Name: %s
Screen Size: %dx%d
Active Window: %s
Cursor Position: (%d, %d)

`, sysInfo.PlatformName, sysInfo.PlatformVersion, sysInfo.ComputerName, width, height, windowTitle, x, y))

	// 获取 UI 元素（Win32 窗口树后端，不依赖 COM / UI Automation）
	if !useDom {
		header := fmt.Sprintf("Interactive Elements (%s backend):\n", uiautomation.Backend)
		elements, err := getInteractiveElements(service)
		if err == nil && len(elements) > 0 {
			stateBuilder.WriteString(header)
			for i, elem := range elements {
				if i >= 50 { // 限制数量
					stateBuilder.WriteString(fmt.Sprintf("... and %d more elements\n", len(elements)-i))
					break
				}
				name := elem.Name
				if strings.TrimSpace(name) == "" {
					name = elem.ClassName
				}
				stateBuilder.WriteString(fmt.Sprintf("  [%d] %s (%s) at (%d,%d) size %dx%d\n",
					i+1, name, elem.ControlType,
					elem.BoundingRect.Left, elem.BoundingRect.Top,
					elem.BoundingRect.Width, elem.BoundingRect.Height))
			}
		} else {
			stateBuilder.WriteString(header)
			stateBuilder.WriteString("[No interactive elements enumerated on this desktop]\n")
		}
	} else {
		stateBuilder.WriteString("Browser DOM Mode:\n")
		stateBuilder.WriteString("[Browser DOM text is not exposed by the win32-window-tree backend.]\n")
		stateBuilder.WriteString("Use Screenshot-Tool for a single frame, or Capture-Frames-Tool for video / animation / queue changes.\n")
	}

	// 如果需要截图
	if useVision {
		screenshot, err := service.CaptureScreenBase64()
		if err == nil {
			stateBuilder.WriteString(fmt.Sprintf("\nScreenshot (Base64): %s\n", screenshot[:100]+"..."))
		}
	}

	return stateBuilder.String(), nil
}

// getInteractiveElements 获取可交互的 UI 元素（Win32 窗口树后端）
func getInteractiveElements(service *desktop.Service) ([]*uiautomation.ElementInfo, error) {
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

	interactiveTypes := map[string]bool{
		"Button": true, "Edit": true, "ComboBox": true, "List": true,
		"ListItem": true, "MenuItem": true, "Menu": true, "Hyperlink": true,
		"CheckBox": true, "RadioButton": true, "Tab": true,
		"TabItem": true, "TreeItem": true, "ToolBar": true,
		"Text": true, "Window": true, "Pane": true,
	}

	// Shell/helper windows carry no actionable information for an agent.
	skipClass := map[string]bool{
		"workerw":                  true,
		"progman":                  true,
		"thumbnaildevicehelperwnd": true,
		"chrome_legacy_window":     true,
		"shelldll_defview":         true,
		"folderview":               true,
		"tooltips_class32":         true,
	}
	skipName := map[string]bool{
		"program manager":                  true,
		"microsoft text input application": true,
		"chrome legacy window":             true, // Chrome's helper window title
	}

	seen := make(map[uintptr]bool)
	var out []*uiautomation.ElementInfo
	add := func(info *uiautomation.ElementInfo) {
		if info == nil || info.NativeHandle == 0 || seen[info.NativeHandle] {
			return
		}
		r := info.BoundingRect
		// Skip hidden, disabled, zero-sized, minimized (-32000,-32000) and
		// tiny helper windows (1x1 stubs).
		if !info.IsEnabled || info.IsOffscreen || r.Width < 8 || r.Height < 8 ||
			r.Left < -10000 || r.Top < -10000 {
			return
		}
		cls := strings.ToLower(strings.TrimSpace(info.ClassName))
		name := strings.ToLower(strings.TrimSpace(info.Name))
		if skipClass[cls] || skipName[name] {
			return
		}
		seen[info.NativeHandle] = true
		out = append(out, info)
	}

	// Foreground window itself + its child controls.
	if info, err := window.GetInfo(); err == nil {
		add(info)
	}
	if descendants, err := window.GetDescendants(); err == nil {
		for _, elem := range descendants {
			info, err := elem.GetInfo()
			elem.Release()
			if err == nil && interactiveTypes[info.ControlType] {
				add(info)
			}
		}
	}

	// All visible top-level windows, so the agent knows what is open.
	if root, err := ua.GetRootElement(); err == nil {
		if tops, err := root.GetChildren(); err == nil {
			for _, t := range tops {
				info, err := t.GetInfo()
				t.Release()
				if err == nil {
					add(info)
				}
			}
		}
		root.Release()
	}

	return out, nil
}

package tools

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"

	"github.com/difyz9/windows-mcp-go/internal/desktop"
	"github.com/difyz9/windows-mcp-go/internal/mcp"
	"github.com/difyz9/windows-mcp-go/internal/uiautomation"
)

// AppTool 创建应用管理工具
func AppTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name:        "App-Tool",
		Description: "Manages Windows applications with three modes: 'launch' (start app by name, optionally with args / url -- e.g. launch Chrome directly at a GeForce NOW URL), 'resize' (set window position/size using window_loc=[x,y] and window_size=[width,height]), 'switch' (activate app by name). If only 'url' is given in launch mode, the URL is opened in the DEFAULT browser. This is the one-call way to open a web game stream before attaching input.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"mode": map[string]interface{}{
					"type":        "string",
					"description": "Operation mode",
					"enum":        []string{"launch", "resize", "switch"},
				},
				"name": map[string]interface{}{
					"type":        "string",
					"description": "Executable path or application name for launch/switch mode",
				},
				"args": map[string]interface{}{
					"type":        "array",
					"description": "Optional command-line arguments for launch mode, e.g. [\"--new-window\", \"https://play.geforcenow.com/\"]. Each item is passed as ONE argument; no shell/cmd.exe interpretation.",
					"items":       map[string]interface{}{"type": "string"},
				},
				"url": map[string]interface{}{
					"type":        "string",
					"description": "Convenience for launch mode: appended as the last argument (when 'name' is given), or opened in the DEFAULT browser when 'name' is omitted.",
				},
				"window_loc": map[string]interface{}{
					"type":        "array",
					"description": "Window location [x, y] for resize mode",
					"items": map[string]interface{}{
						"type": "integer",
					},
					"minItems": 2,
					"maxItems": 2,
				},
				"window_size": map[string]interface{}{
					"type":        "array",
					"description": "Window size [width, height] for resize mode",
					"items": map[string]interface{}{
						"type": "integer",
					},
					"minItems": 2,
					"maxItems": 2,
				},
			},
			"required": []string{"mode"},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			mode, ok := params["mode"].(string)
			if !ok {
				return nil, fmt.Errorf("mode must be a string")
			}

			switch mode {
			case "launch":
				name, _ := params["name"].(string)
				args := parseStringArgs(params["args"])
				url := strArg(params, "url", "")
				if url != "" {
					args = append(args, url)
				}
				if strings.TrimSpace(name) == "" {
					if url == "" {
						return nil, fmt.Errorf("name or url is required for launch mode")
					}
					return launchDefaultBrowser(url)
				}
				return launchApp(name, args)

			case "resize":
				locRaw, hasLoc := params["window_loc"].([]interface{})
				sizeRaw, hasSize := params["window_size"].([]interface{})

				if !hasLoc && !hasSize {
					return nil, fmt.Errorf("window_loc or window_size is required for resize mode")
				}

				hwnd, err := service.GetForegroundWindow()
				if err != nil {
					return nil, fmt.Errorf("failed to get foreground window: %v", err)
				}

				return resizeWindow(service, hwnd, locRaw, sizeRaw)

			case "switch":
				name, ok := params["name"].(string)
				if !ok {
					return nil, fmt.Errorf("name is required for switch mode (e.g. {\"mode\":\"switch\",\"name\":\"Chrome\"})")
				}
				msg, err := switchToApp(service, name)
				if err != nil {
					return nil, err
				}
				// 切换后立刻回报真实聚焦窗口的标题和矩形，避免点到后面的窗口。
				focus, ferr := service.WindowInfo(0)
				if ferr != nil {
					return asJSON(map[string]interface{}{"ok": true, "message": msg,
						"focus": map[string]interface{}{"available": false, "error": ferr.Error()}}), nil
				}
				focus["available"] = true
				return asJSON(map[string]interface{}{"ok": true, "message": msg, "focus": focus}), nil

			default:
				return nil, fmt.Errorf("unsupported mode: %s", mode)
			}
		},
	}
}

// PowershellTool 创建 PowerShell 工具
func PowershellTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name:        "Powershell-Tool",
		Description: "Execute PowerShell commands directly on the Windows system and return output with status code. Supports all PowerShell cmdlets, scripts, and system commands. Use for file operations, system queries, and administrative tasks.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"command": map[string]interface{}{
					"type":        "string",
					"description": "PowerShell command to execute",
				},
			},
			"required": []string{"command"},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			command, ok := params["command"].(string)
			if !ok {
				return nil, fmt.Errorf("command must be a string")
			}

			output, exitCode, err := executePowerShell(command)
			if err != nil {
				return nil, fmt.Errorf("failed to execute command: %v", err)
			}

			return fmt.Sprintf("Response: %s\nStatus Code: %d", output, exitCode), nil
		},
	}
}

// ScrapeTool 创建窗口文本读取工具
func ScrapeTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name:        "Scrape-Tool",
		Description: "Reads the foreground window's title plus the text of its child windows/controls (win32-window-tree backend). It does NOT fetch a remote URL and does NOT read browser DOM text: Chrome/Edge render their own UI. For page or video content use Screenshot-Tool or Capture-Frames-Tool. The url argument is informational only and is echoed back.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"url": map[string]interface{}{
					"type":        "string",
					"description": "Optional informational label echoed back in the result. This tool does NOT fetch URLs; kept for compatibility with existing callers.",
				},
			},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			url, _ := params["url"].(string)
			if strings.TrimSpace(url) == "" {
				url = "(no URL supplied; reads the local foreground window only)"
			}

			content, err := scrapeWebContent(service)
			if err != nil {
				return nil, fmt.Errorf("failed to read foreground window text: %v", err)
			}

			return fmt.Sprintf("Requested URL (informational only, NOT fetched): %s\n%s", url, content), nil
		},
	}
}

// 辅助函数

// parseStringArgs 把 JSON 数组转成 []string（忽略非字符串 / 空项）。
func parseStringArgs(v interface{}) []string {
	raw, ok := v.([]interface{})
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

// launchApp 启动程序并可选携带参数。
// 首选直接 CreateProcess：不经 cmd.exe 元字符解析，也不会继承 powershell.exe
// 的 HideWindow 属性（否则 GUI 窗口可能被隐藏，这在串流场景是致命的）。
func launchApp(name string, args []string) (string, error) {
	cmd := exec.Command(name, args...)
	var firstErr error
	if err := cmd.Start(); err == nil {
		go func() { _ = cmd.Wait() }() // 后台回收，不阻塞 MCP 调用
		return fmt.Sprintf("Launched application: %s %s (direct CreateProcess, session inherited)",
			name, strings.Join(args, " ")), nil
	} else {
		firstErr = err
	}

	// 回退：PowerShell Start-Process（能处理 .lnk / 文件关联等 Shell 语义）。
	q := func(s string) string {
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	}
	psCmd := fmt.Sprintf("Start-Process -FilePath %s", q(name))
	if len(args) > 0 {
		list := make([]string, 0, len(args))
		for _, a := range args {
			list = append(list, q(a))
		}
		psCmd += " -ArgumentList @(" + strings.Join(list, ",") + ")"
	}
	_, _, err := executePowerShell(psCmd)
	if err != nil {
		return "", fmt.Errorf("failed to launch app: direct=%v powershell=%v", firstErr, err)
	}
	return fmt.Sprintf("Launched application: %s %s (PowerShell Start-Process fallback)",
		name, strings.Join(args, " ")), nil
}

// launchDefaultBrowser 用系统默认浏览器打开 URL（launch 模式省略 name 时的便捷路径）。
func launchDefaultBrowser(url string) (string, error) {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("failed to open URL in default browser: %v", err)
	}
	go func() { _ = cmd.Wait() }()
	return "Opened URL in default browser: " + url, nil
}

func resizeWindow(service *desktop.Service, hwnd syscall.Handle, locRaw, sizeRaw []interface{}) (string, error) {
	user32 := service.GetUser32DLL()
	moveWindow := user32.NewProc("MoveWindow")

	// 获取当前窗口位置和大小
	rect, err := service.GetWindowRect(hwnd)
	if err != nil {
		return "", err
	}

	x := int(rect.Left)
	y := int(rect.Top)
	width := int(rect.Right - rect.Left)
	height := int(rect.Bottom - rect.Top)

	// 更新位置
	if locRaw != nil && len(locRaw) == 2 {
		if newX, ok := toInt(locRaw[0]); ok {
			x = newX
		}
		if newY, ok := toInt(locRaw[1]); ok {
			y = newY
		}
	}

	// 更新大小
	if sizeRaw != nil && len(sizeRaw) == 2 {
		if newWidth, ok := toInt(sizeRaw[0]); ok {
			width = newWidth
		}
		if newHeight, ok := toInt(sizeRaw[1]); ok {
			height = newHeight
		}
	}

	// 移动和调整窗口大小
	ret, _, err := moveWindow.Call(
		uintptr(hwnd),
		uintptr(x),
		uintptr(y),
		uintptr(width),
		uintptr(height),
		1, // bRepaint
	)

	if ret == 0 {
		return "", fmt.Errorf("failed to move window: %v", err)
	}

	return fmt.Sprintf("Resized window to position (%d,%d) with size %dx%d", x, y, width, height), nil
}

func switchToApp(service *desktop.Service, name string) (string, error) {
	// 使用 UI Automation 查找窗口
	ua, err := uiautomation.NewUIAutomation()
	if err != nil {
		return "", err
	}
	defer ua.Close()

	// 获取所有顶级窗口
	root, err := ua.GetRootElement()
	if err != nil {
		return "", err
	}
	defer root.Release()

	windows, err := root.GetChildren()
	if err != nil {
		return "", err
	}

	// 查找匹配的窗口
	for _, window := range windows {
		info, err := window.GetInfo()
		if err != nil {
			window.Release()
			continue
		}

		if strings.Contains(strings.ToLower(info.Name), strings.ToLower(name)) {
			// 激活窗口
			if info.NativeHandle != 0 {
				user32 := service.GetUser32DLL()
				setForegroundWindow := user32.NewProc("SetForegroundWindow")
				setForegroundWindow.Call(uintptr(info.NativeHandle))
				window.Release()
				return fmt.Sprintf("Switched to application: %s", info.Name), nil
			}
		}
		window.Release()
	}

	return "", fmt.Errorf("application not found: %s", name)
}

func executePowerShell(command string) (string, int, error) {
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", command)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}

	output, err := cmd.CombinedOutput()
	exitCode := 0

	if err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			exitCode = exitError.ExitCode()
		} else {
			return "", -1, err
		}
	}

	return strings.TrimSpace(string(output)), exitCode, nil
}

func scrapeWebContent(service *desktop.Service) (string, error) {
	// Win32 window-tree backend: collect the foreground window's and its child
	// windows' text. Chrome/Edge render their own UI, so browser DOM text is NOT
	// available here; use Screenshot-Tool / Capture-Frames-Tool for page content.
	ua, err := uiautomation.NewUIAutomation()
	if err != nil {
		return "", err
	}
	defer ua.Close()

	focused, err := ua.GetFocusedElement()
	if err != nil {
		return "", err
	}
	defer focused.Release()

	var b strings.Builder
	b.WriteString("Backend: " + uiautomation.Backend + " (window/child text, not browser DOM)\n")

	seen := make(map[string]bool)
	appendText := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] || len(s) > 400 {
			return
		}
		seen[s] = true
		b.WriteString(s)
		b.WriteString("\n")
	}

	if info, err := focused.GetInfo(); err == nil {
		appendText(info.Name)
	}
	if descendants, err := focused.GetDescendants(); err == nil {
		for _, elem := range descendants {
			info, err := elem.GetInfo()
			elem.Release()
			if err == nil && info.Name != "" {
				appendText(info.Name)
			}
		}
	}

	if len(seen) == 0 {
		b.WriteString("No window text exposed by the foreground window.\n")
	}
	b.WriteString("Hint: for web page / video content use Screenshot-Tool or Capture-Frames-Tool.\n")
	return b.String(), nil
}

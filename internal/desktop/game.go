package desktop

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// ---------------------------------------------------------------------------
// 游戏 / 云游戏输入原语
//
// 上游版本只有：
//   - KEYEVENTF_UNICODE 打字（只产生 VK_PACKET + WM_CHAR，游戏按键收不到）
//   - SetCursorPos 绝对定位（pointer lock 下光标被钉住、屏幕边界会 clamp）
//   - 没有 key down/up 长按，做不了 WASD 移动
//
// 这里补齐云游戏串流真正需要的三件事：扫描码按键、连续相对位移、pointer
// lock 建立流程。仍然是用户态 SendInput（LLKHF_INJECTED / LLMHF_INJECTED），
// 不是真实 HID 设备 —— 原生 Raw Input 客户端的限制见 Chain-Capability-Tool。
// ---------------------------------------------------------------------------

// scanCodeMap: USB/PS2 Set 1 make code。游戏引擎与串流客户端通常读扫描码。
var scanCodeMap = map[string]uint16{
	"esc": 0x01, "1": 0x02, "2": 0x03, "3": 0x04, "4": 0x05, "5": 0x06,
	"6": 0x07, "7": 0x08, "8": 0x09, "9": 0x0A, "0": 0x0B,
	"-": 0x0C, "=": 0x0D, "backspace": 0x0E, "tab": 0x0F,
	"q": 0x10, "w": 0x11, "e": 0x12, "r": 0x13, "t": 0x14, "y": 0x15,
	"u": 0x16, "i": 0x17, "o": 0x18, "p": 0x19, "[": 0x1A, "]": 0x1B,
	"enter": 0x1C, "ctrl": 0x1D, "lctrl": 0x1D,
	"a": 0x1E, "s": 0x1F, "d": 0x20, "f": 0x21, "g": 0x22, "h": 0x23,
	"j": 0x24, "k": 0x25, "l": 0x26, ";": 0x27, "'": 0x28, "`": 0x29,
	"shift": 0x2A, "lshift": 0x2A, "\\": 0x2B,
	"z": 0x2C, "x": 0x2D, "c": 0x2E, "v": 0x2F, "b": 0x30, "n": 0x31,
	"m": 0x32, ",": 0x33, ".": 0x34, "/": 0x35,
	"rshift": 0x36, "alt": 0x38, "lalt": 0x38, "space": 0x39,
	"capslock": 0x3A,
	"f1":       0x3B, "f2": 0x3C, "f3": 0x3D, "f4": 0x3E, "f5": 0x3F,
	"f6": 0x40, "f7": 0x41, "f8": 0x42, "f9": 0x43, "f10": 0x44,
	"numlock": 0x45, "scrolllock": 0x46,
	"home": 0x47, "up": 0x48, "pageup": 0x49,
	"left": 0x4B, "right": 0x4D, "end": 0x4F, "down": 0x50,
	"pagedown": 0x51, "insert": 0x52, "delete": 0x53,
	"f11": 0x57, "f12": 0x58,
}

// 真实硬件上这些键带 0xE0 前缀，注入扫描码时必须带 KEYEVENTF_EXTENDEDKEY。
var extendedKeyNames = map[string]bool{
	"up": true, "down": true, "left": true, "right": true,
	"home": true, "end": true, "pageup": true, "pagedown": true,
	"insert": true, "delete": true,
	"rctrl": true, "ralt": true, "win": true,
	"numlock": true, "scrolllock": true,
}

// resolveScan 返回 (扫描码, key-down flags, error)。
// 先查常用游戏键静态表，其余用 MapVirtualKeyW(VK -> VSC) 按当前键盘布局换算。
func (s *Service) resolveScan(key string) (uint16, uint32, error) {
	k := strings.ToLower(strings.TrimSpace(key))
	flags := KEYEVENTF_SCANCODE
	if extendedKeyNames[k] {
		flags |= KEYEVENTF_EXTENDEDKEY
	}
	if scan, ok := scanCodeMap[k]; ok {
		return scan, flags, nil
	}
	if vk, ok := getVirtualKey(k); ok {
		mapVK := s.user32.NewProc("MapVirtualKeyW")
		scan, _, _ := mapVK.Call(uintptr(vk), 0) // MAPVK_VK_TO_VSC = 0
		if scan != 0 {
			return uint16(scan), flags, nil
		}
	}
	return 0, 0, fmt.Errorf("unknown key %q (use Game-Key-Tool with a name like w/a/s/d/space/esc)", key)
}

// KeyScancode 用硬件扫描码注入按键，支持 down / up / tap（tap 可长按 duration_ms）。
// 这是 WASD 移动、跳跃、开镜等游戏输入应走的路径。
func (s *Service) KeyScancode(key, action string, durationMs int) (map[string]interface{}, error) {
	scan, flags, err := s.resolveScan(key)
	if err != nil {
		return nil, err
	}
	if durationMs < 0 {
		durationMs = 0
	}
	if durationMs > 60000 {
		durationMs = 60000
	}
	heldKey := fmt.Sprintf("s:%d", scan)

	switch action {
	case "down":
		if err := s.sendInputs([]INPUT{keyInput(0, scan, flags)}); err != nil {
			return nil, err
		}
		s.mu.Lock()
		s.held[heldKey] = flags
		s.mu.Unlock()
	case "up":
		if err := s.sendInputs([]INPUT{keyInput(0, scan, flags|KEYEVENTF_KEYUP)}); err != nil {
			return nil, err
		}
		s.mu.Lock()
		delete(s.held, heldKey)
		s.mu.Unlock()
	case "tap", "":
		action = "tap"
		if err := s.sendInputs([]INPUT{keyInput(0, scan, flags)}); err != nil {
			return nil, err
		}
		if durationMs > 0 {
			time.Sleep(time.Duration(durationMs) * time.Millisecond)
		}
		if err := s.sendInputs([]INPUT{keyInput(0, scan, flags|KEYEVENTF_KEYUP)}); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("action must be 'down', 'up' or 'tap', got %q", action)
	}

	return map[string]interface{}{
		"key":         strings.ToLower(strings.TrimSpace(key)),
		"scan_code":   scan,
		"action":      action,
		"flags":       flags,
		"duration_ms": durationMs,
		"path":        "KEYEVENTF_SCANCODE via SendInput",
		"is_real_hid": false,
		"note":        "硬件扫描码，但仍是 injected 用户态输入（LLKHF_INJECTED）；读 Raw Input 的原生客户端可能过滤。",
	}, nil
}

// MouseButton 按下/松开/点击鼠标键（不开新窗口，不移动光标）。
func (s *Service) MouseButton(button, action string) (map[string]interface{}, error) {
	var down, up uint32
	switch strings.ToLower(button) {
	case "left", "":
		down, up = MOUSEEVENTF_LEFTDOWN, MOUSEEVENTF_LEFTUP
	case "right":
		down, up = MOUSEEVENTF_RIGHTDOWN, MOUSEEVENTF_RIGHTUP
	case "middle":
		down, up = MOUSEEVENTF_MIDDLEDOWN, MOUSEEVENTF_MIDDLEUP
	default:
		return nil, fmt.Errorf("button must be left/right/middle, got %q", button)
	}

	var inputs []INPUT
	switch strings.ToLower(action) {
	case "down":
		inputs = []INPUT{mouseInput(0, 0, 0, down)}
	case "up":
		inputs = []INPUT{mouseInput(0, 0, 0, up)}
	case "tap", "":
		inputs = []INPUT{mouseInput(0, 0, 0, down), mouseInput(0, 0, 0, up)}
	default:
		return nil, fmt.Errorf("action must be down/up/tap, got %q", action)
	}
	if err := s.sendInputs(inputs); err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"button": button, "action": action, "events": len(inputs),
		"is_real_hid": false,
	}, nil
}

// MouseMoveRelative 发送一次相对位移。pointer lock / FPS 视角必须用这个，
// 不能用 SetCursorPos 绝对定位（光标被锁定且会撞屏幕边界）。
func (s *Service) MouseMoveRelative(dx, dy int) (map[string]interface{}, error) {
	if err := s.sendInputs([]INPUT{mouseInput(int32(dx), int32(dy), 0, MOUSEEVENTF_MOVE)}); err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"dx": dx, "dy": dy, "mode": "relative",
		"path": "MOUSEEVENTF_MOVE via SendInput (no MOUSEEVENTF_ABSOLUTE)",
		"note": "连续调用可形成无限相对位移，适合 pointer lock 下的视角控制",
	}, nil
}

// MouseMovePath 把一串相对 waypoint 用 smoothstep 插值成多步连续相对位移，
// 避免完美直线/瞬间跳变被网页风控或游戏引擎识别为机器人。
func (s *Service) MouseMovePath(points [][2]int, durationMs, steps int) (map[string]interface{}, error) {
	if len(points) == 0 {
		return nil, fmt.Errorf("points must not be empty, e.g. [[10,0],[10,-3],[8,2]]")
	}
	if steps <= 0 {
		steps = 30
	}
	if steps > 600 {
		steps = 600
	}
	if durationMs < 0 {
		durationMs = 0
	}
	if durationMs > 60000 {
		durationMs = 60000
	}

	totalX, totalY := 0, 0
	for _, p := range points {
		totalX += p[0]
		totalY += p[1]
	}

	interval := time.Duration(0)
	if steps > 0 {
		interval = time.Duration(durationMs) * time.Millisecond / time.Duration(steps)
	}

	var prevX, prevY float64
	sent := 0
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		eased := t * t * (3 - 2*t) // smoothstep
		targetX := float64(totalX) * eased
		targetY := float64(totalY) * eased
		dx := int32(math.Round(targetX - prevX))
		dy := int32(math.Round(targetY - prevY))
		if dx != 0 || dy != 0 {
			if err := s.sendInputs([]INPUT{mouseInput(dx, dy, 0, MOUSEEVENTF_MOVE)}); err != nil {
				return nil, err
			}
			sent++
		}
		prevX, prevY = targetX, targetY
		if interval > 0 {
			time.Sleep(interval)
		}
	}

	return map[string]interface{}{
		"waypoints":   len(points),
		"steps":       steps,
		"moves_sent":  sent,
		"duration_ms": durationMs,
		"end_delta":   [2]int{totalX, totalY},
		"mode":        "relative_smooth",
		"easing":      "smoothstep",
	}, nil
}

// ReleaseAll 释放所有未松开的按键和鼠标键。中断/急停时必须调用。
// 扫描码按下的键必须用 KEYEVENTF_SCANCODE 释放，否则目标程序里会卡键。
func (s *Service) ReleaseAll() (map[string]interface{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var inputs []INPUT
	released := make([]string, 0, len(s.held))
	for k, flags := range s.held {
		parts := strings.SplitN(k, ":", 2)
		if len(parts) != 2 {
			continue
		}
		n, _ := strconv.ParseUint(parts[1], 10, 16)
		v := uint16(n)
		if parts[0] == "s" {
			inputs = append(inputs, keyInput(0, v, flags|KEYEVENTF_KEYUP))
		} else if parts[0] == "v" {
			inputs = append(inputs, keyInput(v, 0, KEYEVENTF_KEYUP))
		}
		released = append(released, k)
	}
	s.held = make(map[string]uint32)

	inputs = append(inputs,
		mouseInput(0, 0, 0, MOUSEEVENTF_LEFTUP),
		mouseInput(0, 0, 0, MOUSEEVENTF_RIGHTUP),
		mouseInput(0, 0, 0, MOUSEEVENTF_MIDDLEUP),
	)
	if err := s.sendInputs(inputs); err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"released_keys": released,
		"count":         len(released),
		"mouse_buttons": "left/right/middle up",
	}, nil
}

// FocusWindow 把窗口切到前台。SetForegroundWindow 有前台锁，失败时轻敲 Alt
// 再重试（Windows 允许在前台进程收到 Alt 后重新申请前台）。
func (s *Service) FocusWindow(hwnd uintptr) error {
	if hwnd == 0 {
		return fmt.Errorf("hwnd must not be 0")
	}
	showWindow := s.user32.NewProc("ShowWindow")
	bring := s.user32.NewProc("BringWindowToTop")
	setFg := s.user32.NewProc("SetForegroundWindow")

	showWindow.Call(hwnd, 9) // SW_RESTORE
	bring.Call(hwnd)
	ret, _, _ := setFg.Call(hwnd)
	if ret == 0 {
		_ = s.sendInputs([]INPUT{
			keyInput(virtualKeyMap["alt"], 0, 0),
			keyInput(virtualKeyMap["alt"], 0, KEYEVENTF_KEYUP),
		})
		time.Sleep(30 * time.Millisecond)
		ret, _, _ = setFg.Call(hwnd)
	}
	if ret == 0 {
		return fmt.Errorf("SetForegroundWindow failed (foreground lock); click the window manually")
	}
	return nil
}

// WindowInfo 返回窗口句柄、标题与矩形。hwnd=0 时取前台窗口。
func (s *Service) WindowInfo(hwnd uintptr) (map[string]interface{}, error) {
	if hwnd == 0 {
		h, err := s.GetForegroundWindow()
		if err != nil {
			return nil, err
		}
		hwnd = uintptr(h)
	}
	title, _ := s.GetWindowText(syscall.Handle(hwnd))
	rect, err := s.GetWindowRect(syscall.Handle(hwnd))
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"hwnd":  hwnd,
		"title": title,
		"rect": map[string]interface{}{
			"left": rect.Left, "top": rect.Top,
			"right": rect.Right, "bottom": rect.Bottom,
			"width":  rect.Right - rect.Left,
			"height": rect.Bottom - rect.Top,
		},
	}, nil
}

// StreamAttach 聚焦串流窗口并在指定点发一次 trusted click，用于触发网页的
// requestPointerLock()。pointer lock 建立后，视角必须用相对位移驱动。
//
// 实测记录：2026-11-15 在真实 GeForce NOW 网页版 + 崩坏：星穹铁道上验证通过
// （F 打开活动界面、Esc 返回、W + 相对鼠标移动使画面几何变化 29.86%）。
// 仅限网页版串流；原生客户端读 Raw Input 时纯用户态 SendInput 无效。
func (s *Service) StreamAttach(hwnd uintptr, clickX, clickY, settleMs int) (map[string]interface{}, error) {
	info, err := s.WindowInfo(hwnd)
	if err != nil {
		return nil, err
	}
	h := info["hwnd"].(uintptr)
	if err := s.FocusWindow(h); err != nil {
		return nil, err
	}

	rect, err := s.GetWindowRect(syscall.Handle(h))
	if err != nil {
		return nil, err
	}
	if clickX < 0 {
		clickX = int(rect.Left + (rect.Right-rect.Left)/2)
	}
	if clickY < 0 {
		clickY = int(rect.Top + (rect.Bottom-rect.Top)/2)
	}

	if err := s.MoveMouse(clickX, clickY); err != nil {
		return nil, err
	}
	time.Sleep(30 * time.Millisecond)
	if err := s.Click(clickX, clickY, "left", 1); err != nil {
		return nil, err
	}

	if settleMs < 0 {
		settleMs = 250
	}
	if settleMs > 5000 {
		settleMs = 5000
	}
	time.Sleep(time.Duration(settleMs) * time.Millisecond)

	// 记录 trusted click 落点：云串流的游戏内光标在视频帧里，Win32 读不到；
	// 这个点是「游戏光标最初所在位置」的最佳提示，随截图 meta 一起返回。
	s.NoteStreamAttach(h, clickX, clickY)

	return map[string]interface{}{
		"hwnd":         h,
		"title":        info["title"],
		"window_rect":  info["rect"],
		"click_at":     [2]int{clickX, clickY},
		"pointer_lock": "requested_by_trusted_click",
		"input_path":   "user_mode_sendinput",
		"is_real_hid":  false,
		"backend":      "sendinput",
		"next": []string{
			"用 Mouse-Move-Relative-Tool / Mouse-Move-Path-Tool 发相对位移（不要用 Move-Tool 绝对定位）",
			"用 Game-Key-Tool 发扫描码 down/up 做 WASD 长按",
			"用 Game-Action-Tool 一次调用完成常用组合",
			"按 esc 或调用 Release-All-Tool 退出/收尾",
		},
		"limitation": "仅适用于网页 pointer lock 串流。原生客户端读 Raw Input / WM_INPUT 时 SendInput 不进入 HID 设备栈，纯用户态无法驱动，需要内核虚拟 HID 驱动 + 有效签名。",
		"verified":   "已在真实 GeForce NOW 网页版 + 崩坏：星穹铁道实测（2026-11-15）：F/Esc/W 扫描码按键与相对鼠标视角均被远端游戏接收。仅限网页版串流，原生 Raw Input 客户端不适用。",
	}, nil
}

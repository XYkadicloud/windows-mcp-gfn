package desktop

import (
	"fmt"
	"time"
)

// 会话模式：UI 模式用于点按钮/读文字，游戏模式用于 pointer lock 下的相对输入。
// 这两个值不是浏览器的真实 pointer lock 状态，而是本服务的操作意图；真实状态
// 浏览器不向 Win32 暴露，因此所有返回都明确标注为 hint。
const (
	SessionModeDesktop = "desktop"
	SessionModeGame    = "game"
)

// NoteStreamAttach 由 StreamAttach 调用，记录 trusted click 的落点。
// 云串流里 Windows 光标与游戏内光标分离，这个点是「游戏光标最初所在位置」
// 的最佳可用提示（截图 meta 会带上它），不是读取到的游戏光标坐标。
func (s *Service) NoteStreamAttach(hwnd uintptr, x, y int) {
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()
	s.attachHwnd = hwnd
	s.lastAttachClick = [2]int{x, y}
}

// SetSystemCursorVisible 调整系统光标显示。ShowCursor 是引用计数（>=0 才显示），
// 因此这里先读出当前计数，再用最少次数切到目标状态，并记住步数以便精确恢复。
// 注意：如果进程在隐藏状态下崩溃，光标可能保持隐藏；故设置面板默认关闭此功能。
func (s *Service) SetSystemCursorVisible(visible bool) (map[string]interface{}, error) {
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()

	proc := s.user32.NewProc("ShowCursor")
	// 先 +1 再 -1，净效果为零，读回当前计数。
	_, _, _ = proc.Call(1)
	ret, _, _ := proc.Call(0)
	count := int(int32(ret))

	steps := 0
	if !visible {
		for count >= 0 && steps < 64 {
			ret, _, _ = proc.Call(0)
			count = int(int32(ret))
			steps++
		}
	} else {
		for count < 0 && steps < 64 {
			ret, _, _ = proc.Call(1)
			count = int(int32(ret))
			steps++
		}
	}
	s.cursorHidden = !visible
	s.cursorHideSteps += steps

	return map[string]interface{}{
		"visible":           visible,
		"show_cursor_count": count,
		"steps_sent":        steps,
		"warning":           "ShowCursor is process-wide reference counted; if this process dies while hidden, log off/on to restore the cursor.",
	}, nil
}

// exitPointerLockBrowserLevel 先让 Chrome 自己的浏览器 UI 拿到焦点（Ctrl+L），
// 文档失去焦点时 pointer lock 会被浏览器释放；随后 Esc 只作用于地址栏，
// 不会像直接把 Esc 发给网页那样顺手关掉游戏内菜单。
func (s *Service) exitPointerLockBrowserLevel() (map[string]interface{}, error) {
	if _, err := s.KeyScancode("ctrl", "down", 0); err != nil {
		return nil, err
	}
	_, tapErr := s.KeyScancode("l", "tap", 20)
	_, upErr := s.KeyScancode("ctrl", "up", 0)
	if tapErr != nil {
		return nil, tapErr
	}
	if upErr != nil {
		return nil, upErr
	}
	time.Sleep(40 * time.Millisecond)
	if _, err := s.KeyScancode("esc", "tap", 0); err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"method":                        "ctrl+l (browser omnibox focus, releases pointer lock via focus loss) then esc (clears omnibox only)",
		"esc_delivered_to_page_content": false,
		"verified_on_real_gfn":          false,
		"note":                          "请截一张图确认：如果游戏内菜单仍被关闭，说明该串流页面把 Ctrl+L 也转发给了游戏；此时改用窗口焦点切换来退出锁定。",
	}, nil
}

// SetSessionMode 切换 UI / 游戏模式。返回里始终标注这是本服务的操作模式，
// 不是从浏览器读到的真实 pointer lock 状态。
func (s *Service) SetSessionMode(mode string) (map[string]interface{}, error) {
	switch mode {
	case SessionModeDesktop, "ui":
		released := 0
		if s.GetSettings().Safety.ReleaseOnModeSwitch {
			res, err := s.ReleaseAll()
			if err != nil {
				return nil, err
			}
			if n, ok := res["count"].(int); ok {
				released = n
			}
		}
		exit, err := s.exitPointerLockBrowserLevel()
		if err != nil {
			return nil, err
		}
		s.sessionMu.Lock()
		s.sessionMode = SessionModeDesktop
		hidden := s.cursorHidden
		s.sessionMu.Unlock()
		if hidden {
			if _, err := s.SetSystemCursorVisible(true); err != nil {
				return nil, err
			}
		}
		return map[string]interface{}{
			"ok": true, "mode": SessionModeDesktop,
			"keys_released": released, "pointer_lock_exit": exit,
			"recommended_pointer_default": PointerModeTeleport,
			"warning":                     "本服务无法读取浏览器真实 pointer lock 标志；请用 Screenshot-Tool 目视确认。",
		}, nil

	case SessionModeGame:
		s.sessionMu.Lock()
		s.sessionMode = SessionModeGame
		s.sessionMu.Unlock()
		hide := map[string]interface{}{"skipped": true, "reason": "setting hide_cursor_on_stream=false"}
		if s.GetSettings().Safety.HideCursorOnStream {
			r, err := s.SetSystemCursorVisible(false)
			if err != nil {
				return nil, err
			}
			hide = r
		}
		return map[string]interface{}{
			"ok": true, "mode": SessionModeGame,
			"cursor":                      hide,
			"recommended_pointer_default": PointerModeTrackpad,
			"next":                        []string{"Stream-Attach-Tool 建立 pointer lock", "Mouse-Move-Path-Tool / Game-Key-Tool 操作", "结束时调用 Session-Mode-Tool(mode=ui)"},
		}, nil

	case "status", "":
		return s.SessionStatus(), nil
	default:
		return nil, fmt.Errorf("mode must be ui, game or status (got %q)", mode)
	}
}

// SessionStatus 汇总一次调用即可拿到的会话状态，图形面板的状态卡片也用它。
func (s *Service) SessionStatus() map[string]interface{} {
	s.sessionMu.Lock()
	mode := s.sessionMode
	attachClick := s.lastAttachClick
	hwnd := s.attachHwnd
	hidden := s.cursorHidden
	s.sessionMu.Unlock()

	s.mu.Lock()
	held := len(s.held)
	s.mu.Unlock()

	pointerLockHint := "unknown"
	if mode == SessionModeGame && hwnd != 0 {
		pointerLockHint = "likely (game mode after a stream attach; NOT read from the browser)"
	} else if mode == SessionModeDesktop {
		pointerLockHint = "likely_exited (ui mode sent browser-level Ctrl+L)"
	}

	fg := map[string]interface{}{"available": false}
	if info, err := s.WindowInfo(0); err == nil {
		fg = map[string]interface{}{"available": true, "title": info["title"], "rect": info["rect"], "hwnd": info["hwnd"]}
	}

	return map[string]interface{}{
		"mode":                 mode,
		"pointer_lock_hint":    pointerLockHint,
		"last_attach_click":    []int{attachClick[0], attachClick[1]},
		"attach_hwnd":          hwnd,
		"system_cursor_hidden": hidden,
		"held_keys":            held,
		"foreground_window":    fg,
		"settings_file":        s.SettingsFilePath(),
		"note":                 "pointer lock 的真实状态由浏览器掌握，Win32 无法读取；这里返回的是本服务操作模式的提示，不是浏览器状态查询。",
	}
}

package desktop

import (
	"fmt"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Service 提供桌面交互功能
type Service struct {
	user32 *windows.LazyDLL
	mu     sync.Mutex
	// held 记录每个按下未释放的键，使 ReleaseAll() 能发出精确匹配的 key-up。
	// 用 KEYEVENTF_SCANCODE 按下的键必须用同样的 flag 释放，否则目标程序里
	// 按键会一直保持按下状态。key 格式 "v:<vk>" 或 "s:<scan>"，value 是按下时的 flags。
	held map[string]uint32

	// 运行时设置与会话状态（图形面板通过 Settings-Tool 读写）。
	settingsMu      sync.RWMutex
	settings        *Settings
	settingsPath    string
	sessionMu       sync.Mutex
	sessionMode     string
	lastAttachClick [2]int
	attachHwnd      uintptr
	cursorHidden    bool
	cursorHideSteps int
}

// NewService 创建桌面服务实例
func NewService() *Service {
	s := &Service{
		user32:      windows.NewLazySystemDLL("user32.dll"),
		held:        make(map[string]uint32),
		sessionMode: "desktop",
	}
	s.initSettings()
	return s
}

// GetUser32DLL 获取 user32.dll 句柄
func (s *Service) GetUser32DLL() *windows.LazyDLL {
	return s.user32
}

// GetScreenSize 获取屏幕尺寸
func (s *Service) GetScreenSize() (width, height int, err error) {
	getSystemMetrics := s.user32.NewProc("GetSystemMetrics")

	const SM_CXSCREEN = 0
	const SM_CYSCREEN = 1

	w, _, _ := getSystemMetrics.Call(uintptr(SM_CXSCREEN))
	h, _, _ := getSystemMetrics.Call(uintptr(SM_CYSCREEN))

	return int(w), int(h), nil
}

// Click 在指定位置点击鼠标（统一走 SendInput，不再混用旧的 mouse_event）
func (s *Service) Click(x, y int, button string, clicks int) error {
	if err := s.MoveMouse(x, y); err != nil {
		return err
	}

	var downEvent, upEvent uint32
	switch button {
	case "left":
		downEvent, upEvent = MOUSEEVENTF_LEFTDOWN, MOUSEEVENTF_LEFTUP
	case "right":
		downEvent, upEvent = MOUSEEVENTF_RIGHTDOWN, MOUSEEVENTF_RIGHTUP
	case "middle":
		downEvent, upEvent = MOUSEEVENTF_MIDDLEDOWN, MOUSEEVENTF_MIDDLEUP
	default:
		return fmt.Errorf("unsupported button: %s", button)
	}
	if clicks < 1 {
		clicks = 1
	}
	if clicks > 3 {
		clicks = 3
	}

	inputs := make([]INPUT, 0, clicks*2)
	for i := 0; i < clicks; i++ {
		inputs = append(inputs,
			mouseInput(0, 0, 0, downEvent),
			mouseInput(0, 0, 0, upEvent),
		)
	}
	return s.sendInputs(inputs)
}

// MoveMouse 移动鼠标到指定位置（绝对坐标）
func (s *Service) MoveMouse(x, y int) error {
	setCursorPos := s.user32.NewProc("SetCursorPos")
	ret, _, err := setCursorPos.Call(
		uintptr(x),
		uintptr(y),
	)

	if ret == 0 {
		return fmt.Errorf("failed to move mouse: %v", err)
	}
	return nil
}

// TypeText / ExecuteShortcut 的实现在 keyboard.go。
// 上游版本在这里放了两个 "not implemented yet" 的同名桩，与 keyboard.go 的
// 真实实现构成 Go 方法重复定义，整个包无法编译。已删除，只保留唯一实现。

// GetCursorPosition 获取当前鼠标位置
func (s *Service) GetCursorPosition() (x, y int, err error) {
	getCursorPos := s.user32.NewProc("GetCursorPos")

	type POINT struct {
		X, Y int32
	}
	var point POINT

	ret, _, err := getCursorPos.Call(uintptr(unsafe.Pointer(&point)))
	if ret == 0 {
		return 0, 0, fmt.Errorf("failed to get cursor position: %v", err)
	}

	return int(point.X), int(point.Y), nil
}

// GetForegroundWindow 获取前台窗口句柄
func (s *Service) GetForegroundWindow() (syscall.Handle, error) {
	getForegroundWindow := s.user32.NewProc("GetForegroundWindow")
	hwnd, _, err := getForegroundWindow.Call()

	if hwnd == 0 {
		return 0, fmt.Errorf("failed to get foreground window: %v", err)
	}

	return syscall.Handle(hwnd), nil
}

// GetWindowText 获取窗口标题
func (s *Service) GetWindowText(hwnd syscall.Handle) (string, error) {
	getWindowText := s.user32.NewProc("GetWindowTextW")

	buf := make([]uint16, 256)
	ret, _, err := getWindowText.Call(
		uintptr(hwnd),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
	)

	if ret == 0 {
		return "", fmt.Errorf("failed to get window text: %v", err)
	}

	return syscall.UTF16ToString(buf), nil
}

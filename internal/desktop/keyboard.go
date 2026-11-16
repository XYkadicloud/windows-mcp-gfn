package desktop

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ---------------------------------------------------------------------------
// 正确的 Win32 INPUT 布局（windows/amd64）
//
//   typedef struct tagINPUT {
//     DWORD type;                                   // 4 bytes
//     union { MOUSEINPUT mi; KEYBDINPUT ki; HARDWAREINPUT hi; };
//   } INPUT;                                      // 40 bytes on x64, 28 on x86
//
// 上游把 INPUT 声明成 48 字节（type + 4 pad + KEYBDINPUT(24) + 16 pad），
// 于是传给 SendInput 的 cbSize 与系统期望的 40 不符，SendInput 直接返回 0
// (ERROR_INVALID_PARAMETER)。结果：这个版本的打字、快捷键、所有键盘注入
// 在 64 位 Windows 上全部静默失效。鼠标点击当时走的是旧 mouse_event（不带
// cbSize 参数）所以侥幸不受影响。
//
// inputUnion 里含 uintptr 字段，Go 会把它按 8 字节对齐，union 因此从
// offset 8 开始，sizeof(INPUT) 精确等于 40。sendInputs 里再做一次断言，
// 避免在 32 位或其他架构上静默出错。
// ---------------------------------------------------------------------------

type KEYBDINPUT struct {
	Vk        uint16
	Scan      uint16
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}

type MOUSEINPUT struct {
	X         int32
	Y         int32
	MouseData uint32
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}

// inputUnion 取 Win32 INPUT union 中最大的成员（MOUSEINPUT，x64 上 32 字节）。
type inputUnion struct {
	Mi MOUSEINPUT
}

type INPUT struct {
	Type uint32
	_    uint32 // 显式 4 字节填充，保证 union 从 offset 8 开始
	U    inputUnion
}

const (
	INPUT_MOUSE    uint32 = 0
	INPUT_KEYBOARD uint32 = 1

	KEYEVENTF_EXTENDEDKEY uint32 = 0x0001
	KEYEVENTF_KEYUP       uint32 = 0x0002
	KEYEVENTF_UNICODE     uint32 = 0x0004
	KEYEVENTF_SCANCODE    uint32 = 0x0008

	MOUSEEVENTF_MOVE       uint32 = 0x0001
	MOUSEEVENTF_LEFTDOWN   uint32 = 0x0002
	MOUSEEVENTF_LEFTUP     uint32 = 0x0004
	MOUSEEVENTF_RIGHTDOWN  uint32 = 0x0008
	MOUSEEVENTF_RIGHTUP    uint32 = 0x0010
	MOUSEEVENTF_MIDDLEDOWN uint32 = 0x0020
	MOUSEEVENTF_MIDDLEUP   uint32 = 0x0040
	MOUSEEVENTF_WHEEL      uint32 = 0x0800
	MOUSEEVENTF_HWHEEL     uint32 = 0x1000
	MOUSEEVENTF_ABSOLUTE   uint32 = 0x8000

	WHEEL_DELTA = 120
)

// sendInputs 是唯一发送输入的通道。任何失败都明确报错，绝不静默吞掉。
func (s *Service) sendInputs(inputs []INPUT) error {
	if len(inputs) == 0 {
		return nil
	}
	size := unsafe.Sizeof(INPUT{})
	if size != 40 {
		return fmt.Errorf("INPUT_SIZE_MISMATCH: sizeof(INPUT)=%d, expected 40 (windows/amd64 only)", size)
	}
	sendInput := s.user32.NewProc("SendInput")
	ret, _, callErr := sendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		uintptr(size),
	)
	if ret != uintptr(len(inputs)) {
		return fmt.Errorf("SendInput sent %d of %d events (lasterr=%v)", ret, len(inputs), callErr)
	}
	return nil
}

// keyInput 把 KEYBDINPUT 写入 union 的前 24 字节。
func keyInput(vk, scan uint16, flags uint32) INPUT {
	in := INPUT{Type: INPUT_KEYBOARD}
	ki := (*KEYBDINPUT)(unsafe.Pointer(&in.U))
	*ki = KEYBDINPUT{Vk: vk, Scan: scan, Flags: flags}
	return in
}

func mouseInput(dx, dy int32, data, flags uint32) INPUT {
	return INPUT{
		Type: INPUT_MOUSE,
		U: inputUnion{Mi: MOUSEINPUT{
			X: dx, Y: dy, MouseData: data, Flags: flags,
		}},
	}
}

// 虚拟键码映射
var virtualKeyMap = map[string]uint16{
	"backspace": 0x08,
	"tab":       0x09,
	"enter":     0x0D,
	"shift":     0x10,
	"ctrl":      0x11,
	"alt":       0x12,
	"pause":     0x13,
	"capslock":  0x14,
	"esc":       0x1B,
	"space":     0x20,
	"pageup":    0x21,
	"pagedown":  0x22,
	"end":       0x23,
	"home":      0x24,
	"left":      0x25,
	"up":        0x26,
	"right":     0x27,
	"down":      0x28,
	"insert":    0x2D,
	"delete":    0x2E,
	"win":       0x5B,
	"lshift":    0xA0,
	"rshift":    0xA1,
	"lctrl":     0xA2,
	"rctrl":     0xA3,
	"lalt":      0xA4,
	"ralt":      0xA5,
	"f1":        0x70,
	"f2":        0x71,
	"f3":        0x72,
	"f4":        0x73,
	"f5":        0x74,
	"f6":        0x75,
	"f7":        0x76,
	"f8":        0x77,
	"f9":        0x78,
	"f10":       0x79,
	"f11":       0x7A,
	"f12":       0x7B,
}

// TypeText 使用 KEYEVENTF_UNICODE 输入文本。
// 注意：这是给文本编辑器用的，不是游戏按键。游戏请改用 KeyScancode。
// 补充平面字符（emoji）会拆成 UTF-16 代理对分别发送。
func (s *Service) TypeText(text string, clear bool, charDelayMs ...int) error {
	charDelay := 10
	if len(charDelayMs) > 0 && charDelayMs[0] >= 0 {
		charDelay = charDelayMs[0]
	}
	if clear {
		if err := s.sendInputs([]INPUT{
			keyInput(virtualKeyMap["ctrl"], 0, 0),
			keyInput(0x41, 0, 0),
			keyInput(0x41, 0, KEYEVENTF_KEYUP),
			keyInput(virtualKeyMap["ctrl"], 0, KEYEVENTF_KEYUP),
		}); err != nil {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}

	for _, r := range text {
		for _, u := range utf16Units(r) {
			if err := s.sendInputs([]INPUT{
				keyInput(0, u, KEYEVENTF_UNICODE),
				keyInput(0, u, KEYEVENTF_UNICODE|KEYEVENTF_KEYUP),
			}); err != nil {
				return err
			}
		}
		if charDelay > 0 {
			time.Sleep(time.Duration(charDelay) * time.Millisecond)
		}
	}
	return nil
}

func utf16Units(r rune) []uint16 {
	if r <= 0xFFFF {
		return []uint16{uint16(r)}
	}
	r -= 0x10000
	return []uint16{
		uint16(0xD800 + (r >> 10)),
		uint16(0xDC00 + (r & 0x3FF)),
	}
}

// pressKey 按下或释放虚拟键
func (s *Service) pressKey(vk uint16, down bool) error {
	flags := uint32(0)
	if !down {
		flags = KEYEVENTF_KEYUP
	}
	return s.sendInputs([]INPUT{keyInput(vk, 0, flags)})
}

// Scroll 滚动鼠标滚轮。preMoveDelayMs 控制移动光标后的稳定等待（默认 50ms）。
func (s *Service) Scroll(x, y int, scrollType string, direction string, wheelTimes int, preMoveDelayMs ...int) error {
	pd := 50
	if len(preMoveDelayMs) > 0 && preMoveDelayMs[0] >= 0 {
		pd = preMoveDelayMs[0]
	}
	if x >= 0 && y >= 0 {
		if err := s.MoveMouse(x, y); err != nil {
			return err
		}
		if pd > 0 {
			time.Sleep(time.Duration(pd) * time.Millisecond)
		}
	}

	var flags uint32
	var delta int32

	if scrollType == "horizontal" {
		flags = MOUSEEVENTF_HWHEEL
		if direction == "right" {
			delta = int32(WHEEL_DELTA * wheelTimes)
		} else {
			delta = -int32(WHEEL_DELTA * wheelTimes)
		}
	} else {
		flags = MOUSEEVENTF_WHEEL
		if direction == "up" {
			delta = int32(WHEEL_DELTA * wheelTimes)
		} else {
			delta = -int32(WHEEL_DELTA * wheelTimes)
		}
	}

	return s.sendInputs([]INPUT{mouseInput(0, 0, uint32(delta), flags)})
}

// ExecuteShortcut 执行键盘快捷键，例如 "ctrl+c" / "alt+tab" / "win+r"。
// holdMs 控制主键按住时长（默认 50ms）。
func (s *Service) ExecuteShortcut(shortcut string, holdMs ...int) error {
	hold := 50
	if len(holdMs) > 0 && holdMs[0] >= 0 {
		hold = holdMs[0]
	}
	keys := parseShortcut(shortcut)
	if len(keys) == 0 {
		return fmt.Errorf("invalid shortcut: %s", shortcut)
	}

	for i := 0; i < len(keys)-1; i++ {
		vk, ok := getVirtualKey(keys[i])
		if !ok {
			return fmt.Errorf("unknown key: %s", keys[i])
		}
		if err := s.pressKey(vk, true); err != nil {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}

	lastKey := keys[len(keys)-1]
	vk, ok := getVirtualKey(lastKey)
	if !ok {
		return fmt.Errorf("unknown key: %s", lastKey)
	}
	if err := s.pressKey(vk, true); err != nil {
		return err
	}
	if hold > 0 {
		time.Sleep(time.Duration(hold) * time.Millisecond)
	}
	if err := s.pressKey(vk, false); err != nil {
		return err
	}

	for i := len(keys) - 2; i >= 0; i-- {
		vk, _ := getVirtualKey(keys[i])
		if err := s.pressKey(vk, false); err != nil {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil
}

func parseShortcut(shortcut string) []string {
	keys := []string{}
	current := ""
	for _, char := range shortcut {
		if char == '+' {
			if current != "" {
				keys = append(keys, strings.ToLower(current))
				current = ""
			}
		} else {
			current += string(char)
		}
	}
	if current != "" {
		keys = append(keys, strings.ToLower(current))
	}
	return keys
}

func getVirtualKey(key string) (uint16, bool) {
	k := strings.ToLower(strings.TrimSpace(key))
	if vk, ok := virtualKeyMap[k]; ok {
		return vk, true
	}
	if len(k) == 1 {
		char := k[0]
		if char >= 'a' && char <= 'z' {
			return uint16(char - 'a' + 0x41), true
		}
		if char >= 'A' && char <= 'Z' {
			return uint16(char - 'A' + 0x41), true
		}
		if char >= '0' && char <= '9' {
			return uint16(char - '0' + 0x30), true
		}
	}
	return 0, false
}

// DragMouse 拖拽鼠标。delayMs 控制每步稳定等待（默认 100ms，三步共 250ms）。
func (s *Service) DragMouse(fromX, fromY, toX, toY int, delayMs ...int) error {
	d := 100
	if len(delayMs) > 0 && delayMs[0] >= 0 {
		d = delayMs[0]
	}
	half := d / 2
	if err := s.MoveMouse(fromX, fromY); err != nil {
		return err
	}
	if d > 0 {
		time.Sleep(time.Duration(d) * time.Millisecond)
	}

	if err := s.sendInputs([]INPUT{mouseInput(0, 0, 0, MOUSEEVENTF_LEFTDOWN)}); err != nil {
		return err
	}
	if half > 0 {
		time.Sleep(time.Duration(half) * time.Millisecond)
	}

	if err := s.MoveMouse(toX, toY); err != nil {
		return err
	}
	if d > 0 {
		time.Sleep(time.Duration(d) * time.Millisecond)
	}

	return s.sendInputs([]INPUT{mouseInput(0, 0, 0, MOUSEEVENTF_LEFTUP)})
}

// GetSystemInfo 获取系统信息
func (s *Service) GetSystemInfo() (*SystemInfo, error) {
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")
	getComputerName := kernel32.NewProc("GetComputerNameW")

	buf := make([]uint16, 256)
	size := uint32(len(buf))

	ret, _, _ := getComputerName.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)

	computerName := ""
	if ret != 0 {
		computerName = syscall.UTF16ToString(buf)
	}

	width, height, _ := s.GetScreenSize()

	return &SystemInfo{
		ComputerName:    computerName,
		ScreenWidth:     width,
		ScreenHeight:    height,
		PlatformName:    "Windows",
		PlatformVersion: s.getWindowsVersion(),
	}, nil
}

func (s *Service) getWindowsVersion() string {
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")
	getVersion := kernel32.NewProc("GetVersion")

	ret, _, _ := getVersion.Call()
	major := byte(ret)
	minor := byte(ret >> 8)

	versionMap := map[string]string{
		"10.0": "Windows 10/11",
		"6.3":  "Windows 8.1",
		"6.2":  "Windows 8",
		"6.1":  "Windows 7",
	}

	key := fmt.Sprintf("%d.%d", major, minor)
	if version, ok := versionMap[key]; ok {
		return version
	}
	return fmt.Sprintf("Windows %d.%d", major, minor)
}

// SystemInfo 系统信息结构
type SystemInfo struct {
	ComputerName    string
	ScreenWidth     int
	ScreenHeight    int
	PlatformName    string
	PlatformVersion string
}

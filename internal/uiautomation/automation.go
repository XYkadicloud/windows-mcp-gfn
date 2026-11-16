// Package uiautomation provides the element-tree surface used by State-Tool,
// App-Tool(switch) and Scrape-Tool.
//
// Backend: plain Win32 window-tree enumeration (NO COM, NO go-ole, NO IDispatch).
//
// Why the original backend could never work on Windows 10/11:
//   - The upstream code called oleutil.CreateObject("UIAutomationCore.CUIAutomation"),
//     but that ProgID is NOT registered. The coclass exists only under CLSID
//     {ff48dba4-60ef-4201-aa87-54103eef594e} (uiautomationcore.dll).
//   - QueryInterface(IID_IDispatch) on that coclass returns E_NOINTERFACE
//     (0x80004002). IUIAutomation is an IUnknown-derived vtable interface, so
//     IDispatch late binding (oleutil.CallMethod / GetProperty) is impossible.
//   - go-ole@v1.3.0 additionally mis-treats CoInitializeEx's S_FALSE (1) as an
//     error, which produced the earlier misleading "函数不正确" message.
//
// Rather than guessing a large COM vtable (a wrong index faults the whole
// service process), this backend walks the real HWND tree with
// GetWindow(GW_CHILD / GW_HWNDNEXT). It is thread-safe, has zero COM state,
// cannot crash the process, and gives App-Tool(switch) real top-level windows
// to activate.
package uiautomation

import (
	"fmt"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32 = windows.NewLazySystemDLL("user32.dll")

	pGetDesktopWindow         = user32.NewProc("GetDesktopWindow")
	pGetWindow                = user32.NewProc("GetWindow")
	pGetWindowTextW           = user32.NewProc("GetWindowTextW")
	pGetClassNameW            = user32.NewProc("GetClassNameW")
	pGetWindowRect            = user32.NewProc("GetWindowRect")
	pIsWindowVisible          = user32.NewProc("IsWindowVisible")
	pIsWindowEnabled          = user32.NewProc("IsWindowEnabled")
	pGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	pGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
)

const (
	gwChild    = 5 // GW_CHILD
	gwHWNDNext = 2 // GW_HWNDNEXT
	maxEnum    = 512
	maxDepth   = 6
)

type winRect struct {
	Left, Top, Right, Bottom int32
}

// UIAutomation 封装窗口树（Win32 后端，无 COM 依赖）
type UIAutomation struct {
	root   *Element
	closed bool
}

// Element 代表一个窗口 / 控件（HWND）
type Element struct {
	hwnd syscall.Handle
	root bool // true for the desktop root element
}

// ElementInfo 元素信息
type ElementInfo struct {
	Name         string
	ClassName    string
	ControlType  string
	AutomationID string
	BoundingRect BoundingRect
	IsEnabled    bool
	IsOffscreen  bool
	ProcessID    int
	NativeHandle uintptr
}

// BoundingRect 边界矩形
type BoundingRect struct {
	Left   int
	Top    int
	Right  int
	Bottom int
	Width  int
	Height int
}

// Backend returns a short identifier so callers can label their output honestly.
const Backend = "win32-window-tree"

func callHandle(p *windows.LazyProc, args ...uintptr) syscall.Handle {
	r, _, _ := p.Call(args...)
	return syscall.Handle(r)
}

func utf16ToStr(buf []uint16) string {
	n := 0
	for n < len(buf) && buf[n] != 0 {
		n++
	}
	return string(utf16.Decode(buf[:n]))
}

func windowText(hwnd syscall.Handle) string {
	buf := make([]uint16, 1024)
	pGetWindowTextW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return utf16ToStr(buf)
}

func classText(hwnd syscall.Handle) string {
	buf := make([]uint16, 256)
	pGetClassNameW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return utf16ToStr(buf)
}

func isVisible(hwnd syscall.Handle) bool {
	r, _, _ := pIsWindowVisible.Call(uintptr(hwnd))
	return r != 0
}

func isEnabled(hwnd syscall.Handle) bool {
	r, _, _ := pIsWindowEnabled.Call(uintptr(hwnd))
	return r != 0
}

func windowPID(hwnd syscall.Handle) int {
	var pid uint32
	pGetWindowThreadProcessId.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&pid)))
	return int(pid)
}

// controlTypeOf maps common Win32 window classes onto the ControlType names
// the tools already use for filtering.
func controlTypeOf(class string) string {
	low := strings.ToLower(class)
	switch {
	case strings.Contains(low, "checkbox"):
		return "CheckBox"
	case strings.Contains(low, "radio"):
		return "RadioButton"
	case strings.Contains(low, "button"):
		return "Button"
	case strings.Contains(low, "combobox"):
		return "ComboBox"
	case strings.Contains(low, "edit") || strings.Contains(low, "textbox"):
		return "Edit"
	case strings.Contains(low, "listbox") || strings.Contains(low, "listview"):
		return "List"
	case strings.Contains(low, "tab"):
		return "Tab"
	case strings.Contains(low, "static"):
		return "Text"
	case strings.Contains(low, "toolbar"):
		return "ToolBar"
	case strings.Contains(low, "menu"):
		return "Menu"
	default:
		return "Window"
	}
}

func childrenOf(hwnd syscall.Handle) []syscall.Handle {
	out := make([]syscall.Handle, 0, 32)
	h := callHandle(pGetWindow, uintptr(hwnd), gwChild)
	for h != 0 && len(out) < maxEnum {
		out = append(out, h)
		h = callHandle(pGetWindow, uintptr(h), gwHWNDNext)
	}
	return out
}

func topLevelWindows() []syscall.Handle {
	return childrenOf(callHandle(pGetDesktopWindow))
}

func collectDescendants(hwnd syscall.Handle, depth int, out *[]syscall.Handle) {
	if depth > maxDepth || len(*out) >= maxEnum {
		return
	}
	for _, c := range childrenOf(hwnd) {
		if len(*out) >= maxEnum {
			return
		}
		*out = append(*out, c)
		collectDescendants(c, depth+1, out)
	}
}

// NewUIAutomation 创建窗口树实例（不再初始化 COM）
func NewUIAutomation() (*UIAutomation, error) {
	if err := pGetDesktopWindow.Find(); err != nil {
		return nil, fmt.Errorf("user32.dll unavailable: %v", err)
	}
	return &UIAutomation{
		root: &Element{hwnd: callHandle(pGetDesktopWindow), root: true},
	}, nil
}

// Close 释放资源（HWND 无需释放，仅做幂等标记）
func (ua *UIAutomation) Close() {
	if ua.closed {
		return
	}
	ua.closed = true
	ua.root = nil
}

// GetRootElement 获取桌面根元素
func (ua *UIAutomation) GetRootElement() (*Element, error) {
	return &Element{hwnd: callHandle(pGetDesktopWindow), root: true}, nil
}

// GetFocusedElement 获取前台窗口元素
func (ua *UIAutomation) GetFocusedElement() (*Element, error) {
	h := callHandle(pGetForegroundWindow)
	if h == 0 {
		return nil, fmt.Errorf("no foreground window")
	}
	return &Element{hwnd: h}, nil
}

// ElementFromHandle 从窗口句柄获取元素
func (ua *UIAutomation) ElementFromHandle(hwnd uintptr) (*Element, error) {
	if hwnd == 0 {
		return nil, fmt.Errorf("invalid window handle")
	}
	return &Element{hwnd: syscall.Handle(hwnd)}, nil
}

// GetInfo 获取元素信息
func (e *Element) GetInfo() (*ElementInfo, error) {
	if e.hwnd == 0 {
		return nil, fmt.Errorf("invalid window handle")
	}
	cls := classText(e.hwnd)
	info := &ElementInfo{
		Name:         windowText(e.hwnd),
		ClassName:    cls,
		ControlType:  controlTypeOf(cls),
		IsEnabled:    isEnabled(e.hwnd),
		IsOffscreen:  !isVisible(e.hwnd),
		ProcessID:    windowPID(e.hwnd),
		NativeHandle: uintptr(e.hwnd),
	}
	if r, err := e.GetBoundingRectangle(); err == nil {
		info.BoundingRect = *r
	}
	return info, nil
}

// GetBoundingRectangle 获取窗口矩形
func (e *Element) GetBoundingRectangle() (*BoundingRect, error) {
	var r winRect
	ret, _, _ := pGetWindowRect.Call(uintptr(e.hwnd), uintptr(unsafe.Pointer(&r)))
	if ret == 0 {
		return nil, fmt.Errorf("GetWindowRect failed for hwnd=%d", e.hwnd)
	}
	return &BoundingRect{
		Left:   int(r.Left),
		Top:    int(r.Top),
		Right:  int(r.Right),
		Bottom: int(r.Bottom),
		Width:  int(r.Right - r.Left),
		Height: int(r.Bottom - r.Top),
	}, nil
}

// GetChildren 获取直接子窗口；桌面根元素返回所有顶层窗口
func (e *Element) GetChildren() ([]*Element, error) {
	var hs []syscall.Handle
	if e.root {
		hs = topLevelWindows()
	} else {
		hs = childrenOf(e.hwnd)
	}
	out := make([]*Element, 0, len(hs))
	for _, h := range hs {
		out = append(out, &Element{hwnd: h})
	}
	return out, nil
}

// GetDescendants 获取所有后代窗口（有深度与数量上限）
func (e *Element) GetDescendants() ([]*Element, error) {
	var hs []syscall.Handle
	if e.root {
		for _, h := range topLevelWindows() {
			if len(hs) >= maxEnum {
				break
			}
			hs = append(hs, h)
			collectDescendants(h, 0, &hs)
		}
	} else {
		collectDescendants(e.hwnd, 0, &hs)
	}
	out := make([]*Element, 0, len(hs))
	for _, h := range hs {
		out = append(out, &Element{hwnd: h})
	}
	return out, nil
}

// FindAll 兼容旧调用约定：scope 2 = children，其余 = descendants
func (e *Element) FindAll(scope int, condition interface{}) ([]*Element, error) {
	if scope == 2 {
		return e.GetChildren()
	}
	return e.GetDescendants()
}

// Release 兼容旧调用约定：HWND 无引用计数，无需释放
func (e *Element) Release() {}

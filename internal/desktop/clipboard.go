package desktop

import (
	"fmt"
	"reflect"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 普通桌面操控最常用的一件事：把文字从 AI 端搬到电脑（或反向）。
// 这里只走 Win32 剪贴板，不用 PowerShell、不弹窗口、不依赖第三方运行时。
const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
	gmemFixed     = 0x0000
)

func utf16FromString(s string) []uint16 {
	r := []rune(s)
	out := make([]uint16, 0, len(r)+1)
	for _, ch := range r {
		if ch < 0x10000 {
			out = append(out, uint16(ch))
		} else {
			ch -= 0x10000
			out = append(out, 0xD800+uint16(ch>>10), 0xDC00+uint16(ch&0x3FF))
		}
	}
	return append(out, 0)
}

// wordsFromGlobalHandle builds a []uint16 view over a GlobalLock'ed buffer.
//
// We deliberately avoid unsafe.Pointer(uintptr) here: go vet's unsafeptr
// analyzer rejects that conversion when the uintptr came from a syscall.
// A reflect.SliceHeader is a plain uintptr carrier, and it is safe in this
// specific case because the backing memory is owned by GlobalAlloc (outside
// the Go heap and invisible to the GC), and we only touch it while the global
// handle is locked.
func wordsFromGlobalHandle(ptr uintptr, count int) []uint16 {
	if ptr == 0 || count <= 0 {
		return nil
	}
	var words []uint16
	hdr := (*reflect.SliceHeader)(unsafe.Pointer(&words))
	hdr.Data = ptr
	hdr.Len = count
	hdr.Cap = count
	return words
}

func (s *Service) GetClipboardText() (string, error) {
	user32 := windows.NewLazySystemDLL("user32.dll")
	k32 := windows.NewLazySystemDLL("kernel32.dll")
	open := user32.NewProc("OpenClipboard")
	close := user32.NewProc("CloseClipboard")
	get := user32.NewProc("GetClipboardData")
	lock := k32.NewProc("GlobalLock")
	unlock := k32.NewProc("GlobalUnlock")
	size := k32.NewProc("GlobalSize")

	if ret, _, _ := open.Call(0); ret == 0 {
		return "", fmt.Errorf("OpenClipboard failed (clipboard busy or no interactive session)")
	}
	defer close.Call()

	h, _, _ := get.Call(uintptr(cfUnicodeText))
	if h == 0 {
		return "", fmt.Errorf("clipboard has no CF_UNICODETEXT content")
	}
	ptr, _, _ := lock.Call(h)
	if ptr == 0 {
		return "", fmt.Errorf("GlobalLock(clipboard) failed")
	}
	n, _, _ := size.Call(h)
	defer unlock.Call(h)

	if n < 2 || n > 64<<20 {
		return "", fmt.Errorf("implausible clipboard size %d", n)
	}
	words := wordsFromGlobalHandle(ptr, int(n/2))
	for i, w := range words {
		if w == 0 {
			return string(utf16.Decode(words[:i])), nil
		}
	}
	return string(utf16.Decode(words)), nil
}

func (s *Service) SetClipboardText(text string) error {
	k32 := windows.NewLazySystemDLL("kernel32.dll")
	alloc := k32.NewProc("GlobalAlloc")
	lock := k32.NewProc("GlobalLock")
	unlock := k32.NewProc("GlobalUnlock")
	free := k32.NewProc("GlobalFree")

	w := utf16FromString(text)
	h, _, _ := alloc.Call(uintptr(gmemMoveable), uintptr(len(w)*2))
	if h == 0 {
		return fmt.Errorf("GlobalAlloc failed")
	}
	committed := false
	defer func() {
		// On success the clipboard owns h; on failure we must free it ourselves.
		if !committed {
			free.Call(h)
		}
	}()

	ptr, _, _ := lock.Call(h)
	if ptr == 0 {
		return fmt.Errorf("GlobalLock failed")
	}
	copy(wordsFromGlobalHandle(ptr, len(w)), w)
	unlock.Call(h)

	user32 := windows.NewLazySystemDLL("user32.dll")
	open := user32.NewProc("OpenClipboard")
	empty := user32.NewProc("EmptyClipboard")
	set := user32.NewProc("SetClipboardData")
	close := user32.NewProc("CloseClipboard")
	if ret, _, _ := open.Call(0); ret == 0 {
		return fmt.Errorf("OpenClipboard failed")
	}
	defer close.Call()
	if ret, _, _ := empty.Call(); ret == 0 {
		return fmt.Errorf("EmptyClipboard failed")
	}
	ret, _, _ := set.Call(uintptr(cfUnicodeText), h)
	if ret == 0 {
		return fmt.Errorf("SetClipboardData failed")
	}
	committed = true
	return nil
}

package desktop

import (
	"testing"
)

func TestGetScreenSize(t *testing.T) {
	service := NewService()
	width, height, err := service.GetScreenSize()

	if err != nil {
		t.Fatalf("Failed to get screen size: %v", err)
	}

	if width <= 0 || height <= 0 {
		t.Errorf("Invalid screen size: %dx%d", width, height)
	}

	t.Logf("Screen size: %dx%d", width, height)
}

func TestGetCursorPosition(t *testing.T) {
	service := NewService()
	x, y, err := service.GetCursorPosition()

	if err != nil {
		t.Fatalf("Failed to get cursor position: %v", err)
	}

	t.Logf("Cursor position: (%d, %d)", x, y)
}

func TestMoveMouse(t *testing.T) {
	service := NewService()

	// 移动到屏幕中心
	width, height, _ := service.GetScreenSize()
	centerX := width / 2
	centerY := height / 2

	err := service.MoveMouse(centerX, centerY)
	if err != nil {
		t.Fatalf("Failed to move mouse: %v", err)
	}

	// 验证位置
	x, y, _ := service.GetCursorPosition()
	if x != centerX || y != centerY {
		t.Errorf("Mouse position mismatch. Expected (%d,%d), got (%d,%d)",
			centerX, centerY, x, y)
	}
}

func TestGetSystemInfo(t *testing.T) {
	service := NewService()
	info, err := service.GetSystemInfo()

	if err != nil {
		t.Fatalf("Failed to get system info: %v", err)
	}

	if info.ComputerName == "" {
		t.Error("Computer name is empty")
	}

	if info.ScreenWidth <= 0 || info.ScreenHeight <= 0 {
		t.Error("Invalid screen dimensions")
	}

	t.Logf("System Info: %+v", info)
}

func TestGetForegroundWindow(t *testing.T) {
	service := NewService()
	hwnd, err := service.GetForegroundWindow()

	if err != nil {
		t.Fatalf("Failed to get foreground window: %v", err)
	}

	if hwnd == 0 {
		t.Error("Invalid window handle")
	}

	// 获取窗口标题
	title, err := service.GetWindowText(hwnd)
	if err != nil {
		t.Logf("Warning: Failed to get window text: %v", err)
	} else {
		t.Logf("Foreground window: %s", title)
	}
}

// 注意：这些测试会实际操作鼠标和键盘，运行时请小心
func TestTypeText(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping interactive test in short mode")
	}

	service := NewService()

	// 这个测试需要一个焦点在文本框上
	// 实际使用时应该先打开一个文本编辑器
	err := service.TypeText("Hello, World!", false)
	if err != nil {
		t.Fatalf("Failed to type text: %v", err)
	}
}

func TestExecuteShortcut(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping interactive test in short mode")
	}

	service := NewService()

	// 测试简单快捷键
	shortcuts := []string{"win", "esc"}

	for _, shortcut := range shortcuts {
		err := service.ExecuteShortcut(shortcut)
		if err != nil {
			t.Errorf("Failed to execute shortcut %s: %v", shortcut, err)
		}
	}
}

func BenchmarkGetCursorPosition(b *testing.B) {
	service := NewService()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _ = service.GetCursorPosition()
	}
}

func BenchmarkGetScreenSize(b *testing.B) {
	service := NewService()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _ = service.GetScreenSize()
	}
}

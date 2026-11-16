# 实现指南

## Go 迁移关键技术点

### 1. Windows API 调用

Go 中调用 Windows API 有三种方式：

#### 方式 1: golang.org/x/sys/windows (推荐)
```go
import "golang.org/x/sys/windows"

// 使用已封装的 API
hwnd := windows.GetForegroundWindow()
```

#### 方式 2: syscall.NewLazyDLL (灵活)
```go
user32 := syscall.NewLazyDLL("user32.dll")
getCursorPos := user32.NewProc("GetCursorPos")
ret, _, err := getCursorPos.Call(uintptr(unsafe.Pointer(&point)))
```

#### 方式 3: CGo (复杂但功能完整)
```go
/*
#include <windows.h>
*/
import "C"

func click() {
    C.mouse_event(C.MOUSEEVENTF_LEFTDOWN, 0, 0, 0, 0)
}
```

### 2. UI Automation 集成

Python 版本使用 `uiautomation` 库，Go 需要通过 COM 接口调用：

```go
import "github.com/go-ole/go-ole"

// 初始化 COM
ole.CoInitialize(0)
defer ole.CoUninitialize()

// 创建 IUIAutomation 实例
unknown, _ := oleutil.CreateObject("UIAutomationCore.CUIAutomation")
automation, _ := unknown.QueryInterface(ole.IID_IUnknown)
```

**需要实现的主要接口：**
- `IUIAutomation`: 核心自动化接口
- `IUIAutomationElement`: UI 元素
- `IUIAutomationTreeWalker`: 遍历 UI 树
- `IUIAutomationCondition`: 元素查找条件

### 3. 鼠标键盘模拟

#### 鼠标操作
```go
// 移动鼠标
SetCursorPos(x, y)

// 点击
mouse_event(MOUSEEVENTF_LEFTDOWN, 0, 0, 0, 0)
mouse_event(MOUSEEVENTF_LEFTUP, 0, 0, 0, 0)

// 滚动
mouse_event(MOUSEEVENTF_WHEEL, 0, 0, delta, 0)
```

#### 键盘操作
```go
// 按键
keybd_event(VK_RETURN, 0, 0, 0)
keybd_event(VK_RETURN, 0, KEYEVENTF_KEYUP, 0)

// 或使用 SendInput (更推荐)
SendInput(count, &inputs[0], unsafe.Sizeof(INPUT{}))
```

### 4. 截图功能

```go
// 获取屏幕 DC
hdcScreen := GetDC(0)
hdcMem := CreateCompatibleDC(hdcScreen)

// 创建位图
hBitmap := CreateCompatibleBitmap(hdcScreen, width, height)
SelectObject(hdcMem, hBitmap)

// 复制屏幕内容
BitBlt(hdcMem, 0, 0, width, height, hdcScreen, 0, 0, SRCCOPY)

// 转换为 image.Image
img := bitmapToImage(hBitmap)
```

### 5. MCP 协议实现

核心消息格式：

```go
type MCPRequest struct {
    Jsonrpc string      `json:"jsonrpc"`
    ID      interface{} `json:"id"`
    Method  string      `json:"method"`
    Params  interface{} `json:"params"`
}
```

关键方法：
- `initialize`: 初始化连接
- `tools/list`: 列出可用工具
- `tools/call`: 调用工具
- `resources/list`: 列出资源 (可选)
- `prompts/list`: 列出提示 (可选)

### 6. 性能优化建议

1. **使用协程处理并发**
```go
go func() {
    // 异步处理任务
}()
```

2. **缓存常用 API 句柄**
```go
type APICache struct {
    user32 *windows.LazyDLL
    procs  map[string]*windows.LazyProc
}
```

3. **使用对象池减少 GC 压力**
```go
var bufferPool = sync.Pool{
    New: func() interface{} {
        return new(bytes.Buffer)
    },
}
```

### 7. 错误处理

Go 的错误处理更加显式：

```go
func Click(x, y int) error {
    if err := MoveMouse(x, y); err != nil {
        return fmt.Errorf("failed to move mouse: %w", err)
    }
    
    if err := pressMouseButton(); err != nil {
        return fmt.Errorf("failed to press button: %w", err)
    }
    
    return nil
}
```

### 8. 测试

```go
func TestClick(t *testing.T) {
    service := NewService()
    
    err := service.Click(100, 100, "left", 1)
    if err != nil {
        t.Errorf("Click failed: %v", err)
    }
}
```

### 9. 依赖库建议

```go
require (
    golang.org/x/sys v0.16.0          // Windows API
    github.com/go-ole/go-ole v1.3.0   // COM/OLE
    github.com/lxn/win v0.0.0-20210218163916-a377121e959e  // Windows 常量
)
```

### 10. 构建优化

```bash
# 减小可执行文件大小
go build -ldflags="-s -w" -o windows-mcp.exe

# 使用 UPX 进一步压缩
upx --best windows-mcp.exe
```

## 与 Python 版本的差异

| 方面 | Python 版本 | Go 版本 |
|------|------------|---------|
| **运行时** | 需要 Python 3.13+ | 单一可执行文件 |
| **性能** | 解释执行 | 编译执行，更快 |
| **并发** | GIL 限制 | 原生协程支持 |
| **内存** | 较高 | 较低 |
| **部署** | 需要依赖 | 无需依赖 |
| **开发速度** | 快速原型 | 需要更多类型声明 |

## 下一步实现优先级

1. ✅ 基础框架和 MCP 协议
2. 🔄 Windows API 封装（鼠标、键盘）
3. ⏳ UI Automation 集成
4. ⏳ 截图功能
5. ⏳ 所有工具实现
6. ⏳ 完整测试覆盖
7. ⏳ 性能优化
8. ⏳ 文档完善

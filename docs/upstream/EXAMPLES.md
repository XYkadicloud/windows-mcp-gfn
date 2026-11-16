# 使用示例

本文档包含 Windows MCP Go 的各种使用示例。

## 基础使用

### 启动服务器

```bash
# stdio 模式（用于 Claude Desktop）
windows-mcp.exe

# SSE 模式（用于 Web 客户端）
windows-mcp.exe -transport sse -host localhost -port 8000
```

## 工具使用示例

以下示例展示如何从 MCP 客户端调用各个工具。

### 1. State-Tool - 获取桌面状态

获取当前桌面状态，包括活动窗口、UI 元素等。

**请求**:
```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/call",
  "params": {
    "name": "State-Tool",
    "arguments": {
      "use_vision": false,
      "use_dom": false
    }
  }
}
```

**响应**:
```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "result": {
    "content": [
      {
        "type": "text",
        "text": "Desktop State:\nScreen Size: 1920x1080\nActive Window: Chrome - Google\n..."
      }
    ]
  }
}
```

### 2. Click-Tool - 点击

点击屏幕上的特定位置。

**单击**:
```json
{
  "name": "Click-Tool",
  "arguments": {
    "loc": [500, 300],
    "button": "left",
    "clicks": 1
  }
}
```

**双击**:
```json
{
  "name": "Click-Tool",
  "arguments": {
    "loc": [500, 300],
    "button": "left",
    "clicks": 2
  }
}
```

**右键点击**:
```json
{
  "name": "Click-Tool",
  "arguments": {
    "loc": [500, 300],
    "button": "right",
    "clicks": 1
  }
}
```

### 3. Type-Tool - 输入文本

在指定位置输入文本。

**基础输入**:
```json
{
  "name": "Type-Tool",
  "arguments": {
    "loc": [500, 300],
    "text": "Hello, World!",
    "clear": false,
    "press_enter": false
  }
}
```

**清空并输入**:
```json
{
  "name": "Type-Tool",
  "arguments": {
    "loc": [500, 300],
    "text": "New text",
    "clear": true,
    "press_enter": false
  }
}
```

**输入后按回车**:
```json
{
  "name": "Type-Tool",
  "arguments": {
    "loc": [500, 300],
    "text": "Search query",
    "clear": false,
    "press_enter": true
  }
}
```

### 4. Scroll-Tool - 滚动

滚动窗口内容。

**向下滚动**:
```json
{
  "name": "Scroll-Tool",
  "arguments": {
    "loc": [500, 300],
    "type": "vertical",
    "direction": "down",
    "wheel_times": 3
  }
}
```

**向上滚动**:
```json
{
  "name": "Scroll-Tool",
  "arguments": {
    "type": "vertical",
    "direction": "up",
    "wheel_times": 5
  }
}
```

**水平滚动**:
```json
{
  "name": "Scroll-Tool",
  "arguments": {
    "loc": [500, 300],
    "type": "horizontal",
    "direction": "right",
    "wheel_times": 2
  }
}
```

### 5. Move-Tool - 移动鼠标

移动鼠标到指定位置。

```json
{
  "name": "Move-Tool",
  "arguments": {
    "to_loc": [960, 540]
  }
}
```

### 6. Drag-Tool - 拖拽

从当前位置拖拽到目标位置。

```json
{
  "name": "Drag-Tool",
  "arguments": {
    "to_loc": [800, 600]
  }
}
```

**完整拖拽示例**:
```json
// 1. 移动到起始位置
{"name": "Move-Tool", "arguments": {"to_loc": [100, 100]}}

// 2. 拖拽到目标位置
{"name": "Drag-Tool", "arguments": {"to_loc": [500, 500]}}
```

### 7. Shortcut-Tool - 快捷键

执行键盘快捷键。

**常用快捷键**:
```json
// 复制
{"name": "Shortcut-Tool", "arguments": {"shortcut": "ctrl+c"}}

// 粘贴
{"name": "Shortcut-Tool", "arguments": {"shortcut": "ctrl+v"}}

// 全选
{"name": "Shortcut-Tool", "arguments": {"shortcut": "ctrl+a"}}

// 保存
{"name": "Shortcut-Tool", "arguments": {"shortcut": "ctrl+s"}}

// 打开开始菜单
{"name": "Shortcut-Tool", "arguments": {"shortcut": "win"}}

// 运行对话框
{"name": "Shortcut-Tool", "arguments": {"shortcut": "win+r"}}

// 任务管理器
{"name": "Shortcut-Tool", "arguments": {"shortcut": "ctrl+shift+esc"}}

// 切换窗口
{"name": "Shortcut-Tool", "arguments": {"shortcut": "alt+tab"}}
```

### 8. Wait-Tool - 等待

暂停执行指定时间。

```json
{
  "name": "Wait-Tool",
  "arguments": {
    "duration": 3
  }
}
```

### 9. App-Tool - 应用管理

**启动应用**:
```json
{
  "name": "App-Tool",
  "arguments": {
    "mode": "launch",
    "name": "notepad"
  }
}
```

**切换到应用**:
```json
{
  "name": "App-Tool",
  "arguments": {
    "mode": "switch",
    "name": "Chrome"
  }
}
```

**调整窗口大小和位置**:
```json
{
  "name": "App-Tool",
  "arguments": {
    "mode": "resize",
    "window_loc": [100, 100],
    "window_size": [800, 600]
  }
}
```

### 10. Powershell-Tool - 执行命令

执行 PowerShell 命令。

**列出文件**:
```json
{
  "name": "Powershell-Tool",
  "arguments": {
    "command": "Get-ChildItem -Path C:\\ | Select-Object -First 10"
  }
}
```

**获取系统信息**:
```json
{
  "name": "Powershell-Tool",
  "arguments": {
    "command": "Get-ComputerInfo | Select-Object WindowsVersion, OsArchitecture"
  }
}
```

**创建文件**:
```json
{
  "name": "Powershell-Tool",
  "arguments": {
    "command": "New-Item -Path 'C:\\temp\\test.txt' -ItemType File -Force"
  }
}
```

### 11. Scrape-Tool - 抓取网页

从浏览器中抓取内容。

```json
{
  "name": "Scrape-Tool",
  "arguments": {
    "url": "https://example.com"
  }
}
```

## 完整工作流示例

### 示例 1: 打开记事本并输入文本

```json
// 1. 获取当前状态
{"name": "State-Tool", "arguments": {"use_vision": false}}

// 2. 打开记事本
{"name": "App-Tool", "arguments": {"mode": "launch", "name": "notepad"}}

// 3. 等待应用启动
{"name": "Wait-Tool", "arguments": {"duration": 2}}

// 4. 点击文本区域（坐标需要根据实际调整）
{"name": "Click-Tool", "arguments": {"loc": [400, 300], "button": "left", "clicks": 1}}

// 5. 输入文本
{"name": "Type-Tool", "arguments": {"loc": [400, 300], "text": "Hello from Windows MCP!", "clear": false}}

// 6. 保存
{"name": "Shortcut-Tool", "arguments": {"shortcut": "ctrl+s"}}
```

### 示例 2: 在浏览器中搜索

```json
// 1. 打开浏览器（如果未打开）
{"name": "App-Tool", "arguments": {"mode": "launch", "name": "chrome"}}

// 2. 等待启动
{"name": "Wait-Tool", "arguments": {"duration": 3}}

// 3. 聚焦地址栏
{"name": "Shortcut-Tool", "arguments": {"shortcut": "ctrl+l"}}

// 4. 输入搜索内容
{"name": "Type-Tool", "arguments": {"loc": [500, 50], "text": "Windows automation", "clear": true, "press_enter": true}}

// 5. 等待页面加载
{"name": "Wait-Tool", "arguments": {"duration": 2}}

// 6. 向下滚动查看结果
{"name": "Scroll-Tool", "arguments": {"type": "vertical", "direction": "down", "wheel_times": 5}}
```

### 示例 3: 文件管理

```json
// 1. 打开运行对话框
{"name": "Shortcut-Tool", "arguments": {"shortcut": "win+r"}}

// 2. 等待对话框出现
{"name": "Wait-Tool", "arguments": {"duration": 1}}

// 3. 输入路径
{"name": "Type-Tool", "arguments": {"loc": [500, 400], "text": "C:\\Users", "clear": false, "press_enter": true}}

// 4. 等待文件资源管理器打开
{"name": "Wait-Tool", "arguments": {"duration": 2}}

// 5. 使用 PowerShell 获取文件列表
{"name": "Powershell-Tool", "arguments": {"command": "Get-ChildItem -Path C:\\Users | Select-Object Name, Length"}}
```

## 使用 Go 代码直接调用

如果您想在自己的 Go 程序中使用这些功能：

```go
package main

import (
    "log"
    "github.com/difyz9/windows-mcp-go/internal/desktop"
)

func main() {
    // 创建桌面服务
    service := desktop.NewService()
    
    // 获取屏幕尺寸
    width, height, err := service.GetScreenSize()
    if err != nil {
        log.Fatal(err)
    }
    log.Printf("Screen size: %dx%d", width, height)
    
    // 移动鼠标到屏幕中心
    centerX := width / 2
    centerY := height / 2
    if err := service.MoveMouse(centerX, centerY); err != nil {
        log.Fatal(err)
    }
    
    // 点击
    if err := service.Click(centerX, centerY, "left", 1); err != nil {
        log.Fatal(err)
    }
    
    // 输入文本
    if err := service.TypeText("Hello, World!", false); err != nil {
        log.Fatal(err)
    }
    
    // 截图
    img, err := service.CaptureScreen()
    if err != nil {
        log.Fatal(err)
    }
    log.Printf("Screenshot captured: %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
}
```

## 调试技巧

### 1. 启用详细日志

设置环境变量：
```bash
$env:DEBUG="true"
windows-mcp.exe
```

### 2. 使用 State-Tool 调试

在操作前后调用 State-Tool 查看状态变化：
```json
{"name": "State-Tool", "arguments": {"use_vision": true}}
```

### 3. 增加等待时间

如果操作失败，尝试增加等待时间：
```json
{"name": "Wait-Tool", "arguments": {"duration": 5}}
```

## 注意事项

1. **坐标可能因屏幕分辨率而异**
   - 使用 State-Tool 获取准确的元素坐标
   - 考虑使用相对坐标

2. **某些操作需要管理员权限**
   - 以管理员身份运行服务器

3. **交互式测试时请小心**
   - 自动化操作可能会影响您的工作
   - 建议在虚拟机中测试

4. **性能考虑**
   - 避免过于频繁的操作
   - 适当添加等待时间

5. **安全性**
   - 谨慎执行 PowerShell 命令
   - 验证所有输入

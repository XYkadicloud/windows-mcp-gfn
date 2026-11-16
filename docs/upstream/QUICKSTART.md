# 🚀 快速开始指南

本指南将帮助你在 5 分钟内开始使用 Windows MCP Go。

## 📋 前置要求

- Windows 7 或更高版本
- Go 1.21 或更高版本（[下载 Go](https://golang.org/dl/)）
- 可选：Claude Desktop（[下载 Claude](https://claude.ai/desktop)）

## 🎯 方式 1: 自动安装（推荐）

### 运行快速开始脚本

```powershell
# 在项目目录中运行
.\quickstart.ps1
```

脚本会自动完成：
- ✅ 检查 Go 安装
- ✅ 下载依赖
- ✅ 编译程序
- ✅ 运行测试
- ✅ 显示下一步操作

### 预期输出

```
🚀 Windows MCP Go - Quick Start Script

📦 Checking Go installation...
✅ go version go1.21.0 windows/amd64

📥 Downloading dependencies...
✅ Dependencies downloaded

🔨 Building Windows MCP...
✅ Build successful: windows-mcp.exe
📦 Binary size: 12.34 MB

🧪 Running basic tests...
✅ All tests passed

✅ Quick start completed!
```

## 🎯 方式 2: 手动安装

### 步骤 1: 下载依赖

```bash
go mod download
```

### 步骤 2: 编译程序

```bash
# 基本编译
go build -o windows-mcp.exe ./cmd/windows-mcp

# 优化编译（推荐）
go build -ldflags="-s -w" -o windows-mcp.exe ./cmd/windows-mcp
```

### 步骤 3: 验证安装

```bash
.\windows-mcp.exe -version
```

应该看到版本信息输出。

## 🔧 配置 Claude Desktop

### 步骤 1: 找到配置文件

配置文件位置：
```
%APPDATA%\Claude\claude_desktop_config.json
```

在资源管理器中打开：
```
Win + R → %APPDATA%\Claude
```

### 步骤 2: 编辑配置

打开 `claude_desktop_config.json`，添加：

```json
{
  "mcpServers": {
    "windows-mcp": {
      "command": "C:\\path\\to\\windows-mcp.exe",
      "args": []
    }
  }
}
```

**注意**：将 `C:\\path\\to\\windows-mcp.exe` 替换为实际路径，使用双反斜杠。

### 步骤 3: 重启 Claude Desktop

关闭并重新打开 Claude Desktop，应该能看到 Windows MCP 工具。

## 🎮 测试工具

在 Claude Desktop 中尝试：

### 1. 获取桌面状态
```
请帮我查看当前桌面状态
```

### 2. 打开记事本
```
请帮我打开记事本
```

### 3. 输入文本
```
在记事本中输入 "Hello, Windows MCP!"
```

### 4. 截图
```
请帮我截取当前屏幕
```

## 🔌 独立模式（无需 Claude Desktop）

可以在 SSE 模式下运行，用于其他 AI 应用：

```bash
# 启动服务器
.\windows-mcp.exe -transport sse -host localhost -port 8000

# 在另一个终端测试
curl http://localhost:8000/sse
```

## 📚 下一步

### 学习更多
1. **README.md** - 完整的功能列表和架构说明
2. **EXAMPLES.md** - 详细的使用示例和工作流
3. **BUILD.md** - 高级构建和部署选项

### 开发
1. **CONTRIBUTING.md** - 贡献指南
2. **IMPLEMENTATION.md** - 技术实现细节

### 测试

```bash
# 运行所有测试
go test ./...

# 运行短测试（跳过交互式）
go test -short ./...

# 运行特定包的测试
go test ./internal/desktop/

# 运行基准测试
go test -bench=. ./internal/desktop/
```

## ❓ 常见问题

### Q: 编译失败，提示找不到包

**A**: 运行 `go mod download` 下载依赖。

### Q: Claude Desktop 找不到工具

**A**: 检查：
1. 配置文件路径是否正确
2. 可执行文件路径是否使用双反斜杠
3. 是否重启了 Claude Desktop

### Q: 提示权限错误

**A**: 以管理员身份运行 Claude Desktop 或 windows-mcp.exe。

### Q: 鼠标/键盘操作不工作

**A**: 某些应用程序（如管理员模式下的应用）可能阻止输入模拟。尝试：
1. 以管理员身份运行
2. 检查防病毒软件设置

### Q: 截图功能不工作

**A**: 确保：
1. 有足够的内存
2. 显示器驱动正常
3. 没有其他程序独占屏幕

### Q: UI Automation 找不到元素

**A**: 
1. 确保目标应用支持 UI Automation
2. 检查元素是否可见
3. 尝试使用更具体的筛选条件

## 🐛 报告问题

遇到问题？请：
1. 查看 [常见问题](#常见问题)
2. 检查 [GitHub Issues](https://github.com/difyz9/windows-mcp-go/issues)
3. 提交新的 Issue，包含：
   - Windows 版本
   - Go 版本
   - 完整错误信息
   - 复现步骤

## 🎉 成功！

现在你已经完成了 Windows MCP Go 的设置！试着让 Claude 帮你自动化一些 Windows 任务吧。

---

**需要帮助？** 查看 [完整文档](README.md) 或 [使用示例](EXAMPLES.md)

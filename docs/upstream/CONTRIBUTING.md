# 贡献指南

感谢您考虑为 Windows MCP Go 做出贡献！

## 行为准则

本项目遵循开源社区的基本准则，请保持友好和尊重。

## 如何贡献

### 报告 Bug

如果您发现了 bug，请创建一个 Issue，包含：

1. **清晰的标题**：简短描述问题
2. **详细的描述**：包括
   - Windows 版本
   - Go 版本
   - 重现步骤
   - 预期行为
   - 实际行为
3. **错误日志**：如果有的话
4. **截图**：如果适用

### 提出新功能

1. 先创建一个 Issue 讨论功能
2. 说明功能的用途和价值
3. 如果可能，提供实现思路

### 提交代码

#### 1. Fork 并克隆仓库

```bash
git clone https://github.com/your-username/windows-mcp-go.git
cd windows-mcp-go
```

#### 2. 创建分支

```bash
git checkout -b feature/your-feature-name
# 或
git checkout -b fix/your-bug-fix
```

分支命名约定：
- `feature/` - 新功能
- `fix/` - Bug 修复
- `docs/` - 文档更新
- `refactor/` - 代码重构
- `test/` - 测试改进

#### 3. 进行更改

遵循以下指南：

**代码风格**
- 使用 `go fmt` 格式化代码
- 遵循 [Effective Go](https://golang.org/doc/effective_go.html)
- 保持函数简短，单一职责
- 添加有意义的注释

**命名约定**
- 包名：小写，单个单词
- 导出函数/类型：PascalCase
- 未导出：camelCase
- 常量：UPPER_SNAKE_CASE

**文档**
- 为所有导出的函数、类型添加文档注释
- 文档注释以类型/函数名开头
- 提供使用示例（如适用）

示例：
```go
// GetScreenSize 返回屏幕的宽度和高度（像素）。
// 如果获取失败，返回错误。
func (s *Service) GetScreenSize() (width, height int, err error) {
    // 实现...
}
```

#### 4. 编写测试

- 为新功能添加测试
- 确保测试覆盖率不降低
- 运行 `go test ./...` 确保所有测试通过

测试命名：
```go
func TestFunctionName(t *testing.T) { /* ... */ }
func TestFunctionName_EdgeCase(t *testing.T) { /* ... */ }
func BenchmarkFunctionName(b *testing.B) { /* ... */ }
```

#### 5. 提交更改

**提交信息格式**：

```
type(scope): subject

body (optional)

footer (optional)
```

类型：
- `feat`: 新功能
- `fix`: Bug 修复
- `docs`: 文档更新
- `style`: 代码格式（不影响功能）
- `refactor`: 重构
- `test`: 测试相关
- `chore`: 构建/工具更改

示例：
```
feat(desktop): add support for multi-monitor screenshot

- Implement GetMonitorInfo API wrapper
- Add CaptureMonitor function
- Update tests

Closes #123
```

#### 6. Push 并创建 PR

```bash
git push origin feature/your-feature-name
```

在 GitHub 上创建 Pull Request，包含：
- 清晰的标题
- 详细的描述
- 相关的 Issue 编号
- 测试结果截图（如适用）

### 代码审查

- 保持 PR 小而专注
- 及时响应审查意见
- 礼貌讨论不同观点
- 在合并前解决所有评论

## 开发环境设置

### 1. 安装依赖

```bash
# 安装 Go 1.21+
# 从 https://golang.org/dl/ 下载

# 克隆仓库
git clone https://github.com/difyz9/windows-mcp-go.git
cd windows-mcp-go

# 安装 Go 依赖
go mod download
```

### 2. 安装开发工具

```bash
# golangci-lint（代码检查）
go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest

# delve（调试器）
go install github.com/go-delve/delve/cmd/dlv@latest

# gopls（Language Server）
go install golang.org/x/tools/gopls@latest
```

### 3. IDE 设置

**VSCode** (推荐)

安装扩展：
- Go (by Go Team at Google)
- Go Test Explorer

设置 (`.vscode/settings.json`):
```json
{
  "go.useLanguageServer": true,
  "go.lintTool": "golangci-lint",
  "go.lintOnSave": "package",
  "go.formatTool": "gofmt",
  "editor.formatOnSave": true,
  "go.testFlags": ["-v", "-short"]
}
```

## 项目结构

```
windows-mcp-go/
├── cmd/
│   └── windows-mcp/      # 主程序入口
├── internal/
│   ├── desktop/          # 桌面服务实现
│   ├── mcp/              # MCP 协议实现
│   ├── tools/            # MCP 工具
│   └── uiautomation/     # UI 自动化
├── pkg/                  # 可导出的包（如有）
├── BUILD.md              # 构建指南
├── CONTRIBUTING.md       # 本文件
└── README.md             # 项目说明
```

### 添加新工具

1. 在 `internal/tools/` 创建新文件
2. 实现工具函数：
```go
func NewYourTool(service *desktop.Service) mcp.Tool {
    return mcp.Tool{
        Name:        "Your-Tool",
        Description: "Tool description",
        InputSchema: map[string]interface{}{
            // JSON Schema
        },
        Handler: func(params map[string]interface{}) (interface{}, error) {
            // 实现逻辑
        },
    }
}
```
3. 在 `cmd/windows-mcp/main.go` 注册工具
4. 添加测试
5. 更新 README

## 测试指南

### 单元测试

```bash
# 运行所有测试
go test ./...

# 运行特定包
go test ./internal/desktop

# 详细输出
go test -v ./...

# 跳过交互式测试
go test -short ./...
```

### 基准测试

```bash
go test -bench=. ./internal/desktop
```

### 覆盖率

```bash
go test -cover ./...
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out
```

## 发布流程

1. 更新版本号
2. 更新 CHANGELOG.md
3. 创建 Git tag
4. 推送 tag 触发 CI/CD
5. 检查发布构件

## 常见问题

### 如何调试 Windows API 调用？

使用 [API Monitor](http://www.rohitab.com/apimonitor) 监控 API 调用。

### 如何测试 UI Automation？

使用 Windows SDK 的 Inspect.exe 工具查看 UI 元素。

### 代码检查失败怎么办？

```bash
# 查看具体问题
golangci-lint run

# 自动修复（小心使用）
golangci-lint run --fix
```

## 获取帮助

- 创建 Issue
- 加入 Discord（如有）
- 查看现有 Issue 和 PR

## 许可证

通过贡献代码，您同意您的贡献将在 MIT 许可证下发布。

---

再次感谢您的贡献！ 🎉

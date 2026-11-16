# 构建指南

## 环境要求

- Go 1.21 或更高版本
- Windows 7 或更高版本
- Git

## 快速开始

### 1. 克隆项目

```bash
git clone https://github.com/difyz9/windows-mcp-go.git
cd windows-mcp-go
```

### 2. 安装依赖

```bash
go mod download
```

### 3. 构建

**开发构建**（包含调试信息）:
```bash
go build -o windows-mcp.exe ./cmd/windows-mcp
```

**生产构建**（优化大小）:
```bash
go build -ldflags="-s -w" -o windows-mcp.exe ./cmd/windows-mcp
```

**带版本信息的构建**:
```bash
VERSION=0.1.0
go build -ldflags="-s -w -X main.version=${VERSION}" -o windows-mcp.exe ./cmd/windows-mcp
```

### 4. 运行

```bash
# 使用 stdio 传输（默认）
./windows-mcp.exe

# 使用 SSE 传输
./windows-mcp.exe -transport sse -host localhost -port 8000

# 查看版本
./windows-mcp.exe -version
```

## 测试

### 运行所有测试

```bash
go test ./...
```

### 运行特定包的测试

```bash
# 测试桌面服务
go test ./internal/desktop

# 测试 MCP 服务器
go test ./internal/mcp

# 测试工具
go test ./internal/tools
```

### 跳过交互式测试

某些测试会实际操作鼠标和键盘，使用 `-short` 标志跳过：

```bash
go test -short ./...
```

### 带覆盖率的测试

```bash
go test -cover ./...

# 生成详细覆盖率报告
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out
```

### 运行基准测试

```bash
go test -bench=. ./internal/desktop
```

## 交叉编译

虽然此项目只能在 Windows 上运行，但可以在其他平台上交叉编译：

```bash
# 在 Linux/macOS 上编译 Windows 版本
GOOS=windows GOARCH=amd64 go build -o windows-mcp.exe ./cmd/windows-mcp

# 32位版本
GOOS=windows GOARCH=386 go build -o windows-mcp-x86.exe ./cmd/windows-mcp

# ARM64版本（Windows 11 ARM）
GOOS=windows GOARCH=arm64 go build -o windows-mcp-arm64.exe ./cmd/windows-mcp
```

## 优化

### 减小可执行文件大小

1. **使用 ldflags**
```bash
go build -ldflags="-s -w" -o windows-mcp.exe ./cmd/windows-mcp
```
- `-s`: 去除符号表
- `-w`: 去除 DWARF 调试信息

2. **使用 UPX 压缩**
```bash
# 下载 UPX: https://upx.github.io/
upx --best windows-mcp.exe
```

可以将文件大小减少 50-70%。

### 性能优化

1. **启用 PGO（Profile-Guided Optimization）**
```bash
# 收集性能数据
go build -o windows-mcp-prof.exe ./cmd/windows-mcp
./windows-mcp-prof.exe # 运行一段时间
# 会生成 default.pgo 文件

# 使用 PGO 重新编译
go build -pgo=default.pgo -o windows-mcp.exe ./cmd/windows-mcp
```

2. **禁用 CGO**（如果不需要）
```bash
CGO_ENABLED=0 go build -o windows-mcp.exe ./cmd/windows-mcp
```

## 调试

### 使用 Delve 调试器

```bash
# 安装 delve
go install github.com/go-delve/delve/cmd/dlv@latest

# 启动调试
dlv debug ./cmd/windows-mcp

# 或附加到正在运行的进程
dlv attach <pid>
```

### 启用详细日志

修改代码中的日志级别或使用环境变量：

```bash
$env:DEBUG="true"
./windows-mcp.exe
```

## 打包发布

### 创建 ZIP 发布包

```bash
# Windows
$version = "0.1.0"
go build -ldflags="-s -w" -o windows-mcp.exe ./cmd/windows-mcp
7z a windows-mcp-${version}-windows-amd64.zip windows-mcp.exe README.md LICENSE
```

### 创建安装程序

可以使用 [Inno Setup](https://jrsoftware.org/isinfo.php) 或 [NSIS](https://nsis.sourceforge.io/) 创建 Windows 安装程序。

## 配置 Claude Desktop

构建完成后，在 Claude Desktop 配置文件中添加：

```json
{
  "mcpServers": {
    "windows-mcp": {
      "command": "C:/path/to/windows-mcp.exe",
      "args": []
    }
  }
}
```

配置文件位置：
- `%APPDATA%\Claude\claude_desktop_config.json`

## CI/CD

### GitHub Actions 示例

创建 `.github/workflows/build.yml`:

```yaml
name: Build

on: [push, pull_request]

jobs:
  build:
    runs-on: windows-latest
    steps:
      - uses: actions/checkout@v3
      
      - name: Set up Go
        uses: actions/setup-go@v4
        with:
          go-version: '1.21'
      
      - name: Build
        run: go build -v ./...
      
      - name: Test
        run: go test -short -v ./...
      
      - name: Build Release
        run: go build -ldflags="-s -w" -o windows-mcp.exe ./cmd/windows-mcp
      
      - name: Upload Artifact
        uses: actions/upload-artifact@v3
        with:
          name: windows-mcp
          path: windows-mcp.exe
```

## 常见问题

### 1. 构建错误：missing go.sum entry

```bash
go mod tidy
```

### 2. CGO 相关错误

确保安装了 GCC（如果使用 CGO）：
- 下载 [TDM-GCC](https://jmeubank.github.io/tdm-gcc/)
- 或使用 [MSYS2](https://www.msys2.org/)

### 3. 权限错误

某些操作可能需要管理员权限，使用管理员身份运行：
```bash
# PowerShell
Start-Process windows-mcp.exe -Verb RunAs
```

## 性能基准

在标准硬件上的参考性能：

- GetScreenSize: ~5-10 μs
- GetCursorPosition: ~10-20 μs
- MoveMouse: ~1-2 ms
- CaptureScreen (1920x1080): ~50-100 ms
- Click: ~50-100 ms

## 开发工具推荐

- **IDE**: VSCode with Go extension
- **调试**: Delve
- **性能分析**: pprof
- **代码质量**: golangci-lint

```bash
# 安装 golangci-lint
go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest

# 运行检查
golangci-lint run
```

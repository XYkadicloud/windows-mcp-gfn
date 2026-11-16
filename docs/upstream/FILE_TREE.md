# Windows MCP Go - 完整文件树

本文档展示项目的完整文件结构。

## 📂 项目结构

```
windows-mcp-go/
│
├── 📁 .github/                         # GitHub 配置
│   └── 📁 workflows/                   # CI/CD 工作流
│       ├── build.yml                  # 构建和测试工作流
│       └── lint.yml                   # 代码检查工作流
│
├── 📁 cmd/                             # 命令行程序
│   └── 📁 windows-mcp/                 # 主程序
│       └── main.go                    # 程序入口 (~100 行)
│
├── 📁 internal/                        # 内部包
│   ├── 📁 desktop/                     # 桌面服务 (~800 行)
│   │   ├── service.go                 # Windows API 封装
│   │   ├── keyboard.go                # 键盘和鼠标输入 (SendInput)
│   │   ├── screenshot.go              # 屏幕截图 (GDI32)
│   │   ├── service_test.go            # 服务测试
│   │   └── screenshot_test.go         # 截图测试
│   │
│   ├── 📁 mcp/                         # MCP 协议 (~300 行)
│   │   ├── server.go                  # MCP 服务器实现
│   │   ├── types.go                   # MCP 类型定义
│   │   └── server_test.go             # 服务器测试
│   │
│   ├── 📁 tools/                       # MCP 工具 (~700 行)
│   │   ├── state.go                   # State-Tool
│   │   ├── click.go                   # Click-Tool
│   │   ├── type.go                    # Type-Tool
│   │   ├── misc.go                    # Scroll/Move/Drag/Shortcut/Wait
│   │   ├── app.go                     # App/Powershell/Scrape
│   │   └── tools_test.go              # 工具测试
│   │
│   └── 📁 uiautomation/                # UI 自动化 (~500 行)
│       └── automation.go              # UI Automation COM 接口
│
├── 📁 docs/                            # 文档 (可选)
│
├── 📄 配置文件
│   ├── .gitignore                     # Git 忽略规则
│   ├── .golangci.yml                  # golangci-lint 配置
│   ├── go.mod                         # Go 模块配置
│   ├── go.sum                         # 依赖校验和
│   └── Makefile                       # 构建配置 (Windows)
│
├── 📜 脚本文件
│   ├── quickstart.ps1                 # 快速开始脚本
│   ├── deploy.ps1                     # 部署脚本
│   └── verify.ps1                     # 项目验证脚本
│
├── 📚 文档文件 (英文)
│   ├── README.md                      # 项目概览
│   ├── QUICKSTART.md                  # 快速开始指南
│   ├── BUILD.md                       # 构建指南
│   ├── EXAMPLES.md                    # 使用示例
│   ├── CONTRIBUTING.md                # 贡献指南
│   ├── ARCHITECTURE.md                # 架构设计
│   ├── IMPLEMENTATION.md              # 实现细节
│   ├── DEPLOYMENT.md                  # 部署指南
│   ├── SECURITY.md                    # 安全策略
│   ├── CHANGELOG.md                   # 变更日志
│   ├── CHECKLIST.md                   # 完整检查清单
│   ├── PROJECT_SUMMARY.md             # 项目总结
│   └── COMPLETION_REPORT.md           # 完成报告
│
├── 📚 文档文件 (中文)
│   └── README_zh-CN.md                # 项目概览 (简体中文)
│
└── 📄 LICENSE                          # MIT 许可证
```

## 📊 文件统计

### 按类型分类

| 类型 | 数量 | 说明 |
|------|------|------|
| **Go 源码** | 14 | 核心实现 |
| **Go 测试** | 4 | 单元测试 |
| **Markdown** | 15 | 项目文档 |
| **PowerShell** | 3 | 自动化脚本 |
| **YAML** | 2 | CI/CD 配置 |
| **配置文件** | 5 | 项目配置 |
| **总计** | **43** | 所有文件 |

### 按目录分类

| 目录 | 文件数 | 代码行数 | 说明 |
|------|--------|---------|------|
| `cmd/` | 1 | ~100 | 主程序入口 |
| `internal/mcp/` | 3 | ~300 | MCP 协议实现 |
| `internal/desktop/` | 5 | ~800 | Windows API 封装 |
| `internal/tools/` | 6 | ~700 | MCP 工具实现 |
| `internal/uiautomation/` | 1 | ~500 | UI Automation |
| `.github/workflows/` | 2 | ~200 | CI/CD 配置 |
| `根目录 (文档)` | 15 | N/A | 项目文档 |
| `根目录 (脚本)` | 3 | ~400 | 自动化脚本 |
| `根目录 (配置)` | 5 | ~100 | 配置文件 |
| **总计** | **43** | **~3000** | 完整项目 |

## 📝 详细文件说明

### 核心代码 (internal/)

#### MCP 协议层
- **server.go** (200 行)
  - MCP 服务器实现
  - JSON-RPC 2.0 处理
  - stdio/SSE 传输
  - 工具注册和路由

- **types.go** (100 行)
  - MCP 协议类型定义
  - 请求/响应结构
  - 错误码定义

#### 桌面服务层
- **service.go** (300 行)
  - Windows API 基础封装
  - 鼠标操作 (Click, Move, GetPosition)
  - 窗口操作 (Get, Set, Find)
  - 系统信息查询

- **keyboard.go** (300 行)
  - SendInput API 封装
  - Unicode 文本输入
  - 键盘快捷键
  - 鼠标拖拽
  - 鼠标滚轮

- **screenshot.go** (200 行)
  - GDI32 屏幕截图
  - BitBlt 位图复制
  - BGRA → RGBA 转换
  - PNG 编码
  - Base64 输出

#### UI Automation 层
- **automation.go** (500 行)
  - COM 接口初始化
  - IUIAutomation 包装
  - 元素树遍历
  - 元素查询和筛选
  - 属性获取
  - 元素操作

#### 工具层
- **state.go** (200 行)
  - State-Tool 实现
  - UI 元素树获取
  - 屏幕截图集成

- **click.go** (50 行)
  - Click-Tool 实现
  - 坐标点击

- **type.go** (50 行)
  - Type-Tool 实现
  - 文本输入

- **misc.go** (250 行)
  - Scroll-Tool (滚动)
  - Move-Tool (移动)
  - Drag-Tool (拖拽)
  - Shortcut-Tool (快捷键)
  - Wait-Tool (等待)

- **app.go** (150 行)
  - App-Tool (应用管理)
  - Powershell-Tool (命令执行)
  - Scrape-Tool (内容提取)

### 测试文件 (*_test.go)

- **service_test.go** (200 行)
  - 桌面服务测试
  - 基准测试

- **screenshot_test.go** (100 行)
  - 截图功能测试

- **tools_test.go** (200 行)
  - 工具功能测试

- **server_test.go** (100 行)
  - MCP 服务器测试

### 文档文件 (*.md)

#### 用户文档
- **README.md** - 项目主页，功能介绍
- **README_zh-CN.md** - 中文版 README
- **QUICKSTART.md** - 5 分钟快速开始
- **EXAMPLES.md** - 详细使用示例和工作流
- **BUILD.md** - 编译、构建、优化指南

#### 开发文档
- **ARCHITECTURE.md** - 架构设计和模块说明
- **IMPLEMENTATION.md** - Windows API 技术细节
- **CONTRIBUTING.md** - 代码规范和贡献流程
- **CHANGELOG.md** - 版本历史和变更记录

#### 运维文档
- **DEPLOYMENT.md** - 多种部署方案
- **SECURITY.md** - 安全策略和最佳实践

#### 项目管理
- **PROJECT_SUMMARY.md** - 项目总结
- **CHECKLIST.md** - 完整检查清单
- **COMPLETION_REPORT.md** - 项目完成报告
- **LICENSE** - MIT 许可证

### 脚本文件 (*.ps1)

- **quickstart.ps1** (150 行)
  - 自动检查 Go 环境
  - 下载依赖
  - 编译程序
  - 运行测试
  - 显示下一步

- **deploy.ps1** (250 行)
  - 本地安装
  - Windows 服务安装
  - 便携版打包
  - 卸载功能

- **verify.ps1** (300 行)
  - 项目完整性验证
  - 文件检查
  - Go 环境检查
  - 编译测试
  - 统计报告

### 配置文件

- **.gitignore** - Git 忽略规则
- **.golangci.yml** - 代码检查配置
- **go.mod** - Go 模块定义
- **go.sum** - 依赖校验和
- **Makefile** - Windows 构建脚本

### CI/CD 配置

- **build.yml** (150 行)
  - 自动化测试
  - 多架构构建
  - 发布打包
  - 代码覆盖率

- **lint.yml** (50 行)
  - golangci-lint 检查
  - 代码质量保证

## 🎯 核心文件路径速查

### 常用文件

```bash
# 主程序
cmd/windows-mcp/main.go

# 核心服务
internal/desktop/service.go
internal/desktop/keyboard.go
internal/desktop/screenshot.go

# MCP 实现
internal/mcp/server.go
internal/mcp/types.go

# UI Automation
internal/uiautomation/automation.go

# 工具实现
internal/tools/state.go
internal/tools/click.go
internal/tools/type.go
internal/tools/misc.go
internal/tools/app.go

# 测试文件
internal/desktop/service_test.go
internal/desktop/screenshot_test.go
internal/tools/tools_test.go
internal/mcp/server_test.go
```

### 文档文件

```bash
# 用户文档
README.md               # 从这里开始
QUICKSTART.md           # 快速上手
EXAMPLES.md             # 使用示例

# 开发文档
ARCHITECTURE.md         # 了解架构
CONTRIBUTING.md         # 参与开发
BUILD.md                # 构建项目

# 部署文档
DEPLOYMENT.md           # 生产部署
SECURITY.md             # 安全配置
```

### 脚本文件

```bash
# 快速开始
quickstart.ps1          # 一键开始

# 部署安装
deploy.ps1              # 安装部署

# 项目验证
verify.ps1              # 检查项目
```

## 📈 代码量分布

```
总代码行数: ~3000 行

Desktop 服务:    800 行 (27%)  ██████████████
UI Automation:   500 行 (17%)  ████████
Tools 实现:      700 行 (23%)  ███████████
MCP 协议:        300 行 (10%)  █████
主程序:          100 行 (3%)   ██
测试代码:        600 行 (20%)  ██████████
```

## 🔍 查找文件

### 按功能查找

```bash
# Windows API 相关
internal/desktop/*.go

# MCP 协议相关
internal/mcp/*.go

# UI Automation 相关
internal/uiautomation/*.go

# 工具实现相关
internal/tools/*.go

# 测试文件
**/*_test.go
```

### 按类型查找

```bash
# 所有 Go 源码
find . -name "*.go" -not -name "*_test.go"

# 所有测试文件
find . -name "*_test.go"

# 所有文档
find . -name "*.md"

# 所有脚本
find . -name "*.ps1"

# 所有配置
find . -name "*.yml" -o -name "*.yaml" -o -name "go.*"
```

## 💡 导航提示

1. **新用户**: 先看 `README.md` → `QUICKSTART.md` → `EXAMPLES.md`
2. **开发者**: 先看 `ARCHITECTURE.md` → `IMPLEMENTATION.md` → `CONTRIBUTING.md`
3. **运维人员**: 先看 `BUILD.md` → `DEPLOYMENT.md` → `SECURITY.md`
4. **贡献者**: 先看 `CONTRIBUTING.md` → `CHECKLIST.md` → 源码

## ✨ 项目特点

- ✅ **结构清晰**: 分层明确，职责单一
- ✅ **文档完善**: 15 个文档文件，全面覆盖
- ✅ **测试充分**: 单元测试 + 基准测试
- ✅ **工具齐全**: 3 个自动化脚本
- ✅ **配置完整**: CI/CD + 代码检查

---

**更新日期**: 2024-01-XX  
**文件总数**: 43 个  
**代码行数**: ~3000 行  
**文档页数**: 15 个  

**项目状态**: ✅ 完成，可投入使用

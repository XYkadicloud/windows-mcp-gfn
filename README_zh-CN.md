# Windows MCP Go（GFN 补丁版）

[English](README.md) | **简体中文**

用 Go 实现的 Windows 桌面自动化 MCP 服务器，允许 Claude Desktop 及其他 AI Agent 通过标准协议控制 Windows 桌面、获取截图，并针对**网页串流 / 云游戏（GeForce NOW 等）**补齐了输入链路。

当前版本：`0.6.2-gfn`。基于网上已有的 Go 版 `windows-mcp-go` 修改，不是从零重写。全部改动见 [PATCH_NOTES.md](PATCH_NOTES.md)，云游戏接入见 [GFN_GUIDE.md](GFN_GUIDE.md)，面向 AI 的连接教程见 [AI_MCP_GFN_GUIDE.md](../AI_MCP_GFN_GUIDE.md)。

> **已在真实 GeForce NOW 网页版 + 《崩坏：星穹铁道》实测通过**：网页文本输入、点击排队进入游戏、扫描码 `F` / `Esc` / `W` 按键与相对鼠标视角均被远端游戏接收（画面几何变化 29.86%）。**仅限网页版串流**；原生客户端 / Raw Input / injected filtering 仍属 C 类硬限制，纯用户态 `SendInput` 不可用。先调用 `Chain-Capability-Tool` 判断链路。

---

## 特性

- 单一可执行文件，无需 Go / Python 运行时（目标机已彻底卸载 Python，服务仍正常运行）
- 双传输：`stdio`（本机 MCP 客户端）与 **MCP Streamable HTTP**（`POST /mcp` + `/health`，可远程 / 多客户端，非 loopback 强制 Bearer token）
- **33 个工具**（9 个只读感知 + 13 个输入，`Powershell-Tool` 默认不注册）
- 原生调用 User32 / GDI32；截图用 `CreateDIBSection` 重写，返回真正的 MCP `image/png` 内容块
- 修正上游 `SendInput` 结构体尺寸错误（x64 48 → 40 字节），键盘与鼠标注入才真正生效
- 游戏 / 云游戏输入原语：硬件扫描码按键（支持长按）、连续相对鼠标位移、smoothstep 平滑轨迹、释放所有按键、窗口聚焦、pointer lock 接入
- **三种指针模式**：`teleport` 瞬移 / `trackpad` 平滑滑动（可加 `jitter` 抖动）/ `touch` 触控注入（不支持时自动等价鼠标降级）+ `capability` 能力探测
- **多帧时间戳拼图** `Capture-Frames-Tool`：一次抓多帧拼成带时间帧戳的 PNG，供 AI 观察视频 / 动画 / 排队变化；普通游戏与静态画面仍用 `Screenshot-Tool`
- **截图分辨率 / 编码 / token 可调**：`Screenshot-Tool` 支持 `region` / `scale` / `max_width` / `format(png|jpeg)` / `quality` / `compression`；全屏 JPEG q60 + scale 0.5 由 617 ms / 1.02 MB 降到 146 ms / 59 KB，Claude 读图 token 由 ≈1398 降到 ≈350
- **输入延迟参数化**：`Type-Tool.char_delay_ms` / `Drag-Tool.delay_ms` / `Shortcut-Tool.hold_ms` / `Scroll-Tool.pre_move_delay_ms`，可按应用响应速度调优
- **0.6.2 普通桌面操控**：`Clipboard-Tool` 纯文本剪贴板读写；`File-Tool` 只读文件/目录（拒绝密钥与二进制）；`Window-List-Tool` 列出窗口标题/类/PID/矩形；`Find-Element-Tool` 按名称/类名在 Win32 控件树里找控件并给出可点击中心点；`Form-Fill-Tool` 一次完成「点击 → 输入 → 回车」（长文本自动走剪贴板）；`App-Tool(switch)` 回报切换后的真实焦点窗口。图形控制台新增「普通操控」页
- **0.6.1 OCR 文字识别**：`OCR-Tool` 调目标机 Windows.Media.Ocr 离线识别，返回带彩色框+编号的标注截图和每个词的真实屏幕坐标 JSON（目标机实测全屏 330 词 / 12.2 秒，小区域带图返回通过）
- **0.6.0 可观测性与可视化**：截图 meta 带 `image_to_screen` 换算公式 / 光标坐标 / 会话提示 / 小区域告警；`preset=sharp|balanced|fast|token`；`Session-Mode-Tool` 用 Ctrl+L 退 pointer lock；`Wait-Change-Tool` 等画面/标题变化；`Click-Tool(verify=true)` 回报点击后变化；`Template-Match-Tool` 模板匹配 + 画框标注；`Settings-Tool` + 单文件图形面板 `tools/console.html`
- `App-Tool` 支持 `args` / `url`，可直接用指定 Chrome profile 打开 GFN 登录态页面，不经 `cmd.exe`
- 18 个一键动作（`Quick-Action-List-Tool` / `Game-Action-Tool`），支持 `dry_run` 预演
- 安全默认值：任意命令执行默认关闭，可整体关闭输入工具，`-selfcheck` 零副作用自检

---

## 可用工具（33 个）

### Tier 1 只读感知（9 个，始终注册）

| 工具 | 功能 |
|---|---|
| `State-Tool` | 桌面状态与 UI 元素树 |
| `Screenshot-Tool` | 截图，返回真正 `image/png` 内容块，支持 `region=[x,y,w,h]` |
| `Capture-Frames-Tool` | 多帧时间戳拼图（视频 / 动画 / 过场观察） |
| `Quick-Action-List-Tool` | 列出全部一键游戏动作 |
| `Chain-Capability-Tool` | 诚实报告 A/B/C 三条输入链路能力边界 |
| `Window-Focus-Tool` | 窗口置前并回报标题/矩形 |
| `App-Tool` | 启动（`args` / `url`）、调整、切换应用 |
| `Scrape-Tool` | 提取窗口内容 |
| `Wait-Tool` | 等待 |

### Tier 1b 可观测性与普通操控（11 个，默认开启）

| 工具 | 功能 |
|---|---|
| `Wait-Change-Tool` | 等画面/窗口标题变化，取代固定 sleep + 轮询截图 |
| `Template-Match-Tool` | 模板匹配固定图标/按钮，返回屏幕坐标与标注图 |
| `OCR-Tool` | Windows.Media.Ocr 离线识别，返回文字 + 词框屏幕坐标 + 标注图 |
| `Window-List-Tool` | 列出可见窗口的标题 / 类 / PID / 矩形 |
| `Find-Element-Tool` | 在前台窗口 Win32 控件树按名称/类名查找，返回可点击中心点 |
| `Clipboard-Tool` | 纯文本剪贴板读 / 写（配合 `Shortcut-Tool(ctrl+v)` 粘贴） |
| `File-Tool` | **只读**文件 / 目录，拒绝凭证类与二进制文件 |
| `Form-Fill-Tool` | 一次完成点击输入框 → 输入 → 回车；长文本自动走剪贴板 |
| `Settings-Tool` | 运行时设置 get / set / reset，立即生效 |
| `Status-Tool` | 状态看板：光标、前台窗口、held keys、设置文件路径 |
| `Session-Mode-Tool` | UI / 游戏模式切换与状态查询 |

### Tier 2 输入工具（13 个，默认开启，`-no-input` 全部关闭）

| 工具 | 功能 |
|---|---|
| `Click-Tool` | 指定坐标点击 |
| `Type-Tool` | Unicode 文本输入（文本框用，不适合游戏按键） |
| `Move-Tool` | 绝对定位移动鼠标 |
| `Scroll-Tool` | 滚轮 |
| `Drag-Tool` | 拖拽 |
| `Shortcut-Tool` | 键盘快捷键 |
| `Pointer-Mode-Tool` | 四模式指针：`teleport` / `trackpad` / `touch` / `capability` |
| `Game-Key-Tool` | 硬件扫描码按键，`down`/`up`/`tap` |
| `Mouse-Move-Relative-Tool` | 单次相对位移（pointer lock 必需） |
| `Mouse-Move-Path-Tool` | 平滑相对轨迹 |
| `Stream-Attach-Tool` | 网页串流 pointer lock 接入 |
| `Release-All-Tool` | 释放所有按键与鼠标键 |
| `Game-Action-Tool` | 一次调用执行组合动作 |

### Tier 3 可选

| 工具 | 条件 |
|---|---|
| `Powershell-Tool` | 仅当显式传 `-enable-shell` 时注册；默认关闭 |

---

## 系统要求

- Windows 7 或更高版本（本构建为 `windows/amd64`）
- 运行时：无依赖，单一 exe
- 编译：Go 1.21 或更高（本轮用 `go1.27.3 windows/amd64` 编译验证）
- 若要以 HTTP 暴露到局域网 / Tailscale：需交互登录会话（计划任务 `WindowsMCP-GFN`）、Bearer token、防火墙放行

---

## 快速开始

### 方式 1：使用已构建产物

产物位于 `dist/windows-mcp-gfn.exe`（CLI）与 `dist/windows-mcp-gfn-svc.exe`（无窗口服务版）。

先做零副作用自检：

```powershell
.\windows-mcp-gfn.exe -selfcheck
```

应看到 `tool_count : 22`、`shell_tool : disabled (default)`、`transports : stdio | http`。该命令不发键鼠、不开窗口、不启动服务。

### 方式 2：从源码编译

```powershell
git clone --depth 1 https://github.com/XYkadicloud/windows-mcp-gfn.git
cd windows-mcp-gfn
go mod download
go build -trimpath -ldflags "-s -w" -o dist\windows-mcp-gfn.exe .\cmd\windows-mcp
go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist\windows-mcp-gfn-svc.exe .\cmd\windows-mcp
```

> 关于仓库地址：源码 `go.mod` 的 module path 仍是 `github.com/difyz9/windows-mcp-go`（该仓库在 GitHub API 上已返回 404，属历史路径），因此未改动 import。本仓库（`XYkadicloud/windows-mcp-gfn`）是可克隆的发布仓库，基于 `itsharex/windows-mcp-go` 的 fork `ilibx/windows-mcp-go` 修改而来。上游 `README.md` 里指向 `difyz9/.../releases` 的下载链接已失效，请直接使用本仓库的 `dist/` 或自行编译。

### 配置 Claude Desktop（stdio）

```json
{
  "mcpServers": {
    "windows-mcp-gfn": {
      "command": "C:\\Tools\\windows-mcp-gfn\\windows-mcp-gfn.exe",
      "args": ["-transport", "stdio"]
    }
  }
}
```

路径分隔符使用双反斜杠 `\\`。只读巡检模式在 `args` 中加 `"-no-input"`。

### 以 HTTP 服务运行（可远程）

```powershell
.\windows-mcp-gfn-svc.exe -transport http -host 0.0.0.0 -port 8090 -token <SECRET> -log-file "C:\ProgramData\WindowsMCP\server.log"
```

- `POST /mcp`、`GET /health`；通知返回 202；支持 `application/json` 与 SSE。
- token 读取：`Authorization: Bearer <token>` / `X-MCP-Token` / `?token=`。
- **非 loopback 绑定必须传 `-token`**，否则程序拒绝启动。
- 服务必须运行在用户可见的交互会话（`Console Session# 1`），否则 GUI 与输入进不去桌面；用 `Register-ScheduledTask -LogonType Interactive` 部署，详见 `GFN_GUIDE.md` 与 `AI_MCP_GFN_GUIDE.md`。

当前实装：`http://192.168.1.100:8090/mcp`（Tailscale fallback `100.64.0.1`），token 存于本机 `deploy_token.txt`。

---

## 命令行选项

```
用法: windows-mcp-gfn.exe [options]

  -transport string   传输模式：stdio | http（别名 streamable-http / sse），默认 "stdio"
  -host string        HTTP 绑定地址，默认 "127.0.0.1"；0.0.0.0 / Tailscale IP 需 -token
  -port int           HTTP 监听端口，默认 8090
  -token string       HTTP Bearer token；非 loopback 时必填
  -log-file string    追加诊断日志到文件（计划任务无控制台时有用）
  -version            显示版本
  -selfcheck          静态自检：只列工具与配置，不发输入、不开窗口
  -no-input           关闭全部输入工具（纯只读模式）
  -enable-shell       启用 Powershell-Tool（任意命令执行，默认关闭）
```

---

## GeForce NOW / 云游戏

完整流程见 [GFN_GUIDE.md](GFN_GUIDE.md)。最小顺序：

```
Chain-Capability-Tool
App-Tool(launch, args=["--profile-directory=Default","--new-window"], url="https://play.geforcenow.com/")
Type-Tool / Click-Tool                 → 搜索、开始游戏、排队、进入
Stream-Attach-Tool                     → 建立 pointer lock
Pointer-Mode-Tool(mode=trackpad) / Mouse-Move-Path-Tool
Game-Key-Tool / Game-Action-Tool       → F / Esc / WASD
Screenshot-Tool / Capture-Frames-Tool  → 观察
Release-All-Tool
```

三条输入链路（由 `Chain-Capability-Tool` 返回）：

| 链路 | 场景 | 纯软件 |
|---|---|---|
| A 网页 DOM | 普通网页、表单 | 可用 |
| B 网页 pointer lock / 串流 | GFN 网页版、WebRTC 串流 | **可用（真实 GFN 网页版已实测）** |
| C 原生 Raw Input 客户端 | 读 `WM_INPUT` / `RAWMOUSE` 的游戏 | 不可用，纯用户态 `SendInput` 无法进入 HID 设备栈 |

关键点：pointer lock 下不要用 `Move-Tool`（绝对定位会被屏幕边界 clamp），游戏按键不要用 `Type-Tool`（`KEYEVENTF_UNICODE` 只产生 `VK_PACKET` + `WM_CHAR`）。中断或退出时务必调用 `Release-All-Tool`。GFN 登录态在 Chrome 第一个 `Default` profile，开错会落到注册墙。

---

## 详细文档

- [AI_MCP_GFN_GUIDE.md](../AI_MCP_GFN_GUIDE.md) — **面向 AI 的连接方式 / 工具地图 / 完整教程（最终交付）**
- [GFN_GUIDE.md](GFN_GUIDE.md) — 云游戏接入、工具参数、18 个快捷动作、故障排查
- [PATCH_NOTES.md](PATCH_NOTES.md) — 逐项代码改动与验证结果
- 用户文档：[QUICKSTART.md](QUICKSTART.md) · [EXAMPLES.md](EXAMPLES.md) · [BUILD.md](BUILD.md)
- 开发者文档：[ARCHITECTURE.md](ARCHITECTURE.md) · [IMPLEMENTATION.md](IMPLEMENTATION.md) · [CONTRIBUTING.md](CONTRIBUTING.md)
- 运维文档：[DEPLOYMENT.md](DEPLOYMENT.md) · [SECURITY.md](SECURITY.md) · [CHANGELOG.md](CHANGELOG.md) · [COMPLETION_REPORT.md](COMPLETION_REPORT.md)

> 上述上游文档写于补丁之前，其中关于「11 个工具」「SSE/HTTP 双传输」「性能基准」「`difyz9` Releases」等表述已过时，以本文件、`PATCH_NOTES.md`、`GFN_GUIDE.md`、`AI_MCP_GFN_GUIDE.md` 为准。

---

## 测试

```powershell
go vet .\...
.\dist\windows-mcp-gfn.exe -selfcheck
```

**不要运行 `go test ./...`**：上游 `service_test.go` / `tools_test.go` 含 `TestMoveMouse` 等会真实移动鼠标的交互式测试。

---

## 故障排查

**编译失败，提示找不到包或 missing go.sum entry**

```powershell
GOSUMDB=off GONOSUMDB='*' go mod tidy
```

不要改全局 Go 配置。

**Claude Desktop 找不到工具**：检查配置路径、双反斜杠、重启客户端；用 `-selfcheck` 确认 exe 能列出 33 个工具。

**HTTP `/health` 连不上**：确认服务在 `Console Session# 1`；Windows Defender 可能生成自动 Inbound **Block** 规则（优先级高于 Allow），删除并补程序级 Allow；确认 8090 放行与 token 正确。

**鼠标 / 键盘操作不工作**：先 `Chain-Capability-Tool` 判断 A/B/C；游戏或串流改用 `Game-Key-Tool` + `Mouse-Move-Relative-Tool` / `Mouse-Move-Path-Tool` / `Pointer-Mode-Tool(mode=trackpad)`；确认窗口在前台，必要时 `Window-Focus-Tool` / `Stream-Attach-Tool`；C 类换任何 flag 都无效。上游 48 字节 `INPUT` 问题已修复。

**截图报错 `failed to get DIB bits`**：确认部署的是 `0.6.2-gfn`（已用 `CreateDIBSection` 重写）。

**截图返回一大段文本而不是图片**：用 `Screenshot-Tool` / `Capture-Frames-Tool`，不要用 `State-Tool` 里被截断的 base64。

**`touch` 返回 `fallback=true`**：该主机系统级拒绝 `InjectTouchInput`（2688 组参数实测），已自动降级为等价鼠标动作，属预期行为；换支持触控注入的 Windows 主机时保留完整实现。

---

## 安全

- 程序以当前用户权限运行，不自动提升权限；提权可绕过 UIPI，但不会把注入输入变成真实 HID。
- `Powershell-Tool` 可执行任意命令，默认不注册；只有显式 `-enable-shell` 才启用。
- HTTP 非 loopback 绑定强制 Bearer token；建议配合防火墙白名单（仅局域网 / Tailscale 网段）。
- `-no-input` 可关闭全部输入工具，`-selfcheck` 无任何副作用。
- 所有键鼠输入均为用户态 `SendInput`，带 `LLKHF_INJECTED` / `LLMHF_INJECTED` 标记，`is_real_hid=false`。过滤合成输入的软件、读取 Raw Input 的客户端、反作弊系统可能丢弃或标记它；在受反作弊保护的游戏中使用存在封号风险，本项目不承诺规避检测。
- `jitter` 只降低行为风控特征，不保证绕过任何人机验证。
- 建议在受信任环境中使用。

---

## 已知限制

1. **真实 GFN 网页版已验证通过，但结论不能外扩**。原生客户端 / Raw Input / injected filtering 仍未解决。
2. **C 类链路纯软件不可用**：`SendInput` 不经过 HID 设备栈，不产生 `MOUSE_INPUT_DATA` / `RAWMOUSE` 包。需内核虚拟 HID 驱动 + 有效签名（VHF / KMDF、attestation signing、已签名的 Parsec `parsecvusba`），或物理 USB HID 设备。
3. **触控注入在目标机系统级不可用**：`mode=touch` 自动降级为等价鼠标动作并明确 `touch_supported=false`，不产生 `WM_POINTER` / `WM_TOUCH`。
4. **Ollama 未检测到运行实例**：`Capture-Frames-Tool` 不依赖它，可把拼图交给任意本地视觉模型。
5. 上游其余文档（`README.md`、`DEPLOYMENT.md`、`SECURITY.md`、性能基准等）尚未逐一复核。

---

## 许可证与致谢

MIT 许可证。

- 原始 Python 实现：[CursorTouch/Windows-MCP](https://github.com/CursorTouch/Windows-MCP)
- Go 版上游：[itsharex/windows-mcp-go](https://github.com/itsharex/windows-mcp-go)，本仓库基于其 fork [ilibx/windows-mcp-go](https://github.com/ilibx/windows-mcp-go)
- MCP 协议规范：[modelcontextprotocol.io](https://modelcontextprotocol.io/)

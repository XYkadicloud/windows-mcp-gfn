# GFN Patch Notes — windows-mcp-go v0.4.4-gfn

本文件记录对**网上已有 Go 语言版本**所做的全部修改、原因、验证结果与已知边界。

- 补丁版本：`0.4.4-gfn`（最终交付版本）
- 修改日期：2026-11-15
- 修改基线：`upstream/windows-mcp-go`（本地克隆目录）
- 构建产物：`dist/windows-mcp-gfn.exe`（CLI，7,656,448 字节）、`dist/windows-mcp-gfn-svc.exe`（`-H=windowsgui` 无窗口服务版，同尺寸）
- 服务实装：`http://192.168.1.100:8090/mcp`，`version 0.4.4-gfn`，`tools 22`，`transport streamable-http`
- 编译工具链：`C:\Users\HP\AppData\Local\Temp\goroot\go\bin\go.exe`，`go1.27.3 windows/amd64`
- 运行时依赖：仅 `golang.org/x/sys v0.16.0`；`go-ole` 已随 COM 后端一并移除

> **关于「静默」口径**：`0.2.0-gfn` 阶段用户要求静默（不动键鼠、不开窗口），当时全部为静态验证。后续用户明确授权连接目标机 `DESKTOP-TARGET`、打开 Chrome、排队、进入游戏实测，并说明「那台电脑我没有在用，所以你随便去弄」「你不需要静默操控」。因此 `0.3.x` 之后的部署与真实 GFN 验证均为**实机操作**，不再适用静默约束。

---

## 版本演进

| 版本 | 主要内容 |
|---|---|
| `0.2.0-gfn` | 修复上游编译阻断、`INPUT` x64 尺寸错误、MCP 协议层；新增扫描码 / 相对鼠标 / 10 个工具 / 18 个快捷动作；仅 `stdio` |
| `0.3.x-gfn` | 新增 **MCP Streamable HTTP** 传输；console + `windowsgui` 双产物；部署到目标机 Session 1；修复防火墙与截图 |
| `0.4.0-gfn` | 新增 `Pointer-Mode-Tool`（teleport / trackpad / touch + jitter）与 `Capture-Frames-Tool`（多帧时间戳拼图） |
| `0.4.1-gfn` | 新增 `mode=capability` 能力探测；`touch` 在不支持触控注入的主机上**自动等价鼠标降级**并诚实标注 |
| `0.4.2-gfn` | 修复 `go-ole` 把 `CoInitializeEx` 的 `S_FALSE` 误判为错误（中间版本，随后被 `0.4.3-gfn` 取代） |
| `0.4.3-gfn` | **重写 UI Automation 层为 Win32 窗口树后端**；`State-Tool` / `App-Tool(switch)` / `Scrape-Tool` 恢复可用；普通桌面控制回归 `22/22` + `8/8` |
| `0.4.4-gfn` | 收尾优化：移除 `go-ole` 依赖、过滤壳窗口、补齐 `use_dom` / `Scrape-Tool` 诚实文案；只读回归 `13/13` |
| `0.5.0-gfn` | **性能与 token 优化**：截图新增 `scale` / `max_width` / `format` / `quality` / `compression`；像素转换改 32 位字批量交换；多帧拼图支持 JPEG；输入工具延迟参数化；`StreamAttach` 前置等待 80→30ms |
| `0.6.2-gfn` | **普通桌面操控**：剪贴板读写、只读文件/目录、窗口列表、控件查找、一次填入表单、切换应用回报焦点；控制台新增「普通操控」页；33 工具 |
| `0.6.1-gfn` | **OCR 文字识别与标注**：Windows.Media.Ocr 离线识别 + 词框屏幕坐标 + 标注截图；28 工具 |
| `0.6.0-gfn` | **可观测性 / 可视化面板**：截图坐标映射与光标标记、UI/游戏模式切换、等待变化、点击校验、模板匹配标注、设置持久化、Material 风格单文件控制台；22 → 27 工具 |

---

## 0. 上游身份核实

用户要求「基于网上已有的 Go 版本修改」，而不是另起炉灶。核实结果：

| 项 | 结论 |
|---|---|
| `dddabtc/winremote-mcp` | GitHub API `language: Python`，是 FastMCP 实现，**不是** Go 版 |
| `ilibx/windows-mcp-go` | 存在，`fork: true`，`default_branch: main`，MIT；source/parent 为 `itsharex/windows-mcp-go` |
| `itsharex/windows-mcp-go` | fork 的上游；自述为 `CursorTouch/Windows-MCP` 的 Go 实现 |
| `difyz9/windows-mcp-go` | GitHub API 返回 **404**（仓库已不存在或改名） |
| 源码 `go.mod` module path | 仍写 `github.com/difyz9/windows-mcp-go`（历史路径，未改，避免大规模改 import） |

克隆命令：

```bash
git clone --depth 1 https://github.com/ilibx/windows-mcp-go.git upstream/windows-mcp-go
```

> 此前误建的并列骨架 `go/` 属于方向错误产物，已加废弃声明，不再作为主线。

---

## 1. `0.2.0-gfn`：编译阻断修复与输入层重建

### 1.1 同包内方法重复定义

`internal/desktop/service.go` 中的两个 TODO 桩（`TypeText` / `ExecuteShortcut`）与 `keyboard.go` 中真实实现重复，是硬编译错误。**修复**：重写 `service.go`，删除桩，加 `held map[string]uint32` 跟踪按键状态。

### 1.2 `INPUT` 结构体在 x64 上尺寸错误（最严重）

上游定义为 48 字节，并把 `unsafe.Sizeof(input)` 当作 `SendInput` 的 `cbSize` 传入。x64 上 Win32 `INPUT` 实际是 **40 字节**，`cbSize` 错误让 `SendInput` 返回 0 / `ERROR_INVALID_PARAMETER`，**键鼠注入全部静默失效**——这正是「服务看起来在跑但控制不了」的根因。

**修复**（`internal/desktop/keyboard.go`）：

```go
type inputUnion struct{ Mi MOUSEINPUT }

type INPUT struct {
    Type uint32
    _    uint32        // 显式 padding：union 从 offset 8 开始
    U    inputUnion
}

func (s *Service) sendInputs(inputs []INPUT) error {
    size := unsafe.Sizeof(INPUT{})
    if size != 40 {
        return fmt.Errorf("INPUT_SIZE_MISMATCH: sizeof(INPUT)=%d, expected 40 (windows/amd64 only)", size)
    }
    ret, _, callErr := s.user32.NewProc("SendInput").Call(
        uintptr(len(inputs)),
        uintptr(unsafe.Pointer(&inputs[0])),
        uintptr(size),
    )
    if ret != uintptr(len(inputs)) {
        return fmt.Errorf("SendInput sent %d of %d events (lasterr=%v)", ret, len(inputs), callErr)
    }
    return nil
}
```

### 1.3 输入层重建

上游缺口正好对应 GFN 控制失效原因：① 只有 `KEYEVENTF_UNICODE` 打字（只产生 `VK_PACKET` + `WM_CHAR`，游戏引擎读不到）；② 只有 `SetCursorPos` 绝对定位（pointer lock 下光标被钉住、边界 clamp，无法提供连续相对位移）；③ 没有 key down/up 长按（做不了 WASD / Shift / 右键）。

新增 `internal/desktop/game.go`：

| 函数 | 作用 |
|---|---|
| `resolveScan` | 静态扫描码表 + `MapVirtualKeyW(VK→VSC)` 回退；扩展键自动加 `KEYEVENTF_EXTENDEDKEY` |
| `KeyScancode` | `KEYEVENTF_SCANCODE` 注入，支持 `down` / `up` / `tap` 与 `duration_ms` 长按 |
| `MouseButton` | 左/右/中键 down/up |
| `MouseMoveRelative` | 单次 `MOUSEEVENTF_MOVE`（无 ABSOLUTE），pointer lock 下的正确方式 |
| `MouseMovePath` | smoothstep 缓动的连续相对轨迹 `eased := t*t*(3-2*t)` |
| `ReleaseAll` | 按原 flags 补发所有 key-up + 三个鼠标键 up |
| `FocusWindow` / `WindowInfo` | 前台焦点与窗口标题/矩形 |
| `StreamAttach` | 聚焦窗口 + trusted click（建立 `requestPointerLock()`）+ settle 等待 |

### 1.4 MCP 协议层修复

重写 `internal/mcp/server.go`：`log.SetOutput(os.Stderr)`；对 `notifications/*` 与无 `id` 请求不回响应；新增 `ping` / `resources` / `prompts` / `logging`；`initialize` 回显客户端 `protocolVersion`（默认 `2025-06-18`）；`tools/list` 排序。新增 `internal/mcp/types.go` 的 `Content` / `TextContent()` / `ImageContent()`，支持真正的 `image/png` 内容块。新增 `Screenshot-Tool`（上游 `State-Tool` 只返回 base64 前 100 字符，完全无用）。

### 1.5 新增 10 个工具与 18 个快捷动作

`Game-Key-Tool`、`Mouse-Move-Relative-Tool`、`Mouse-Move-Path-Tool`、`Stream-Attach-Tool`、`Release-All-Tool`、`Quick-Action-List-Tool`、`Game-Action-Tool`、`Chain-Capability-Tool`、`Screenshot-Tool`、`Window-Focus-Tool`。18 个动作：`gfn_attach`、`look_left/right/up/down`、`move_forward/back/left/right`、`jump`、`fire`、`aim`、`reload`、`crouch`、`sprint`、`interact`、`esc`、`release_all`。`Game-Action-Tool` 支持 `dry_run` / `repeat` / `duration_ms` / `value`，失败时自动 `ReleaseAll()` 兜底。

### 1.6 安全默认值

`Powershell-Tool`（任意命令执行）默认关闭，需显式 `-enable-shell`；`-no-input` 整体关闭输入工具；`-selfcheck` 只打印静态信息，不发输入、不开窗口。

---

## 2. `0.3.x-gfn`：MCP Streamable HTTP 传输层

原始服务只能 `stdio` 被动拉起，无法通过网络让 AI 直接连接。新增 `RunHTTP(addr, token)`：

- 单端点 `POST /mcp` + `GET /health`；
- 无状态服务，支持单条 / 批量 JSON-RPC；
- 按 `Accept` 返回 `application/json` 或 `text/event-stream`（SSE）；
- 通知（`notifications/*` 或无 `id`）返回 **202 Accepted** 且无响应体；
- 支持 CORS；`GET` 返回 405，`DELETE` 返回 204；
- 三处 token 读取：`Authorization: Bearer <token>`、`X-MCP-Token`、`?token=`；
- **非 loopback 绑定必须提供 `-token`**，否则 `main.go` 主动 `log.Fatalf("REFUSING to bind ... without -token")`；
- `sync.Mutex` 串行化工具调用（桌面输入状态是有状态的，不能并发）。

`/health` 当前返回：

```json
{
  "ok": true,
  "name": "windows-mcp-go-gfn",
  "version": "0.4.4-gfn",
  "tools": 22,
  "transport": "streamable-http",
  "protocolVersion": "2025-06-18",
  "endpoint": "/mcp"
}
```

构建两个产物：

```bash
go build -trimpath -ldflags "-s -w" -o dist/windows-mcp-gfn.exe ./cmd/windows-mcp
go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist/windows-mcp-gfn-svc.exe ./cmd/windows-mcp
```

`-H=windowsgui` 版本无控制台窗口，供计划任务静默常驻。

---

## 3. 目标机部署（SSH / Session 0 隔离 / 防火墙 / 截图）

### 3.1 身份与会话

- 目标机 `DESKTOP-TARGET` / `User` / LAN `192.168.1.100` / Tailscale `100.64.0.1`；本机 `DESKTOP-CONTROL` / `192.168.1.101`。
- `nbtstat -A 192.168.1.100` 确认 NetBIOS 名与 MAC `<MAC>`，没连错机器。
- SSH key：用户提供的**容器 root 私钥**（`<root-key>`）写入 `<SSH_KEY_PATH>` 后可登录；手机侧 `<phone-key>` 私钥被目标机拒绝。
- `query user` 显示 `user console ID 1`（活动桌面），而 SSH 启动的进程 `SessionId=0`。**Session 0 隔离**导致 SSH 直接启动的 GUI 与 `SendInput` 进不去用户桌面。
- `remote_control.py diag` 决定性验证：`schtasks /it` 与 `Register-ScheduledTask -LogonType Interactive` 都能把进程放进 `SessionId=1`；`SYSTEM` 任务与 SSH 直跑留在 `SessionId=0`。

### 3.2 安装方式

`remote_control.py install` 通过 SFTP 上传 exe 到 `C:\Program Files\WindowsMCP`，用纯 ASCII PowerShell 注册交互登录任务：

```powershell
$exe = 'C:\Program Files\WindowsMCP\windows-mcp-gfn.exe'
$argLine = '-transport http -host 0.0.0.0 -port 8090 -token <TOKEN> -log-file "C:\ProgramData\WindowsMCP\server.log"'
$action    = New-ScheduledTaskAction -Execute $exe -Argument $argLine -WorkingDirectory 'C:\Program Files\WindowsMCP'
$principal = New-ScheduledTaskPrincipal -UserId '<WINDOWS_USER>' -LogonType Interactive -RunLevel Highest
$trigger   = New-ScheduledTaskTrigger -AtLogOn -User '<WINDOWS_USER>'
Register-ScheduledTask -TaskName 'WindowsMCP-GFN' -InputObject $task -Force
Start-ScheduledTask -TaskName 'WindowsMCP-GFN'
```

防火墙仅放行 `192.168.0.0/24` 与 Tailscale `100.64.0.0/10` 的 TCP 8090，服务本身另有 Bearer token。Bearer token 保存在本机 `deploy_token.txt`，`mcp_client.py` 默认读取。

### 3.3 Windows Defender 自动 Block 规则

服务首次静默启动时，Defender 自动生成了针对 `windows-mcp-gfn.exe` 的 **Inbound Block** 规则；Block 优先级高于 Allow，导致本机连接 8090 超时。**修复**：`remote_control.py fixfw` 删除两条自动 Block 规则，补程序级 Allow；目标机 loopback / LAN-IP `/health` 均恢复。

### 3.4 截图修复：`GetDIBits` → `CreateDIBSection`

上游 `screenshot.go` 用 `CreateCompatibleBitmap` + `GetDIBits`，在交互会话里报 `failed to get DIB bits: The operation completed successfully.`。**修复**：改用 `CreateDIBSection` 由系统给出 32bpp 像素内存指针，`BitBlt` 后直接 `unsafe.Slice` 读取，并强制 `alpha=255`：

```go
hBitmap, _, _ := createDIBSection.Call(hdcMem, uintptr(unsafe.Pointer(&bi)),
    DIB_RGB_COLORS, uintptr(unsafe.Pointer(&bits)), 0, 0)
buffer := unsafe.Slice((*byte)(bits), width*height*4)
img.Pix[idx+3] = 255
```

修复后 `Screenshot-Tool`、`Capture-Frames-Tool`、GFN 截图均成功。

### 3.5 `App-Tool` 启动参数

原 `App-Tool launch` 不支持 URL / arguments，是打开 GFN 的硬阻塞。新增 `args`（字符串数组，每项作为独立参数传给 `CreateProcess`，不经 `cmd.exe`）与 `url`（有 `name` 时追加为最后一个参数；无 `name` 时用默认浏览器打开）：

```json
{"mode":"launch","name":"C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe",
 "args":["--profile-directory=Default","--new-window"],
 "url":"https://play.geforcenow.com/"}
```

---

## 4. 真实 GeForce NOW 网页版验证（决定性）

用户核心目标「优化让 GeForce Now 能正常游戏控制串流」。此前自建 `web/pointerlock_test.html` 的 `STREAM_POINTERLOCK_OK` 只证明本地页面收到 `SendInput`，**不能**当作 GFN 可用证据。本轮在真实网页版 GFN 上完成闭环：

1. **Chrome profile 修正**：只读扫描 profiles 后确认第一个 `Default`（账号 `<EMAIL>`，含 GFN / NVIDIA / CloudGaming cookie）才是登录态；`Profile 1` 未登录。此前误开 `Profile 1` 导致条款页 / 注册墙。用 `--profile-directory=Default --new-window https://play.geforcenow.com/` 进入已登录 GFN 主界面。
2. 用 `Type-Tool` 在真实 GFN 搜索框输入 `Honkai: Star Rail`，验证真实网页文本输入。
3. 点击详情 → 绿色「开始游戏」→ 排队 `您前面有 名玩家: 43` → `gfn_wait.py` 每 30 秒只读截图轮询 → 「您的游戏装备准备就绪！」→ 点击「开始」→ 进入《崩坏：星穹铁道》。
4. `Click-Tool` / `Stream-Attach-Tool` 建立 pointer lock 并「点击进入」，进入游戏内场景（点星船 / 终末视界，UID `<UID>`，延迟 240ms）。
5. **扫描码 `F`**：远端游戏弹出「剧场版绒绒号：欢闹厨房」活动界面 —— 决定性证据，`KEYEVENTF_SCANCODE` 被真实 GFN 串流接收。
6. **扫描码 `Esc`**：关闭 / 返回活动界面，出现「开店准备中...」过渡，回到可操控场景。
7. **`W` 长按 1500ms + `Mouse-Move-Path-Tool` 相对视角**（`moves_sent 38` / `end_delta [132,-4]`）：用 PIL / `ImageChops` 对比前后截图：

```text
CHANGED_PIXELS 29.86% (313239/1049088)
```

差异图 `gfn_move_diff.png` 显示整幅场景几何变化，不是零星动画。

**结论**：B 链路（网页版 GFN + HSR）已实测打通 —— 网页文本输入、鼠标点击 / 启动 / 排队 / 进入游戏、扫描码 `F` 交互、`Esc` 返回、`W` 移动 + 相对鼠标视角全部生效。`Chain-Capability-Tool` 的 `B_web_pointerlock.pure_software_ok` 已从 `conditional` 改为 `true` 并写入 `verified_on`。

### 4.1 证伪外部 AI 的 `PostMessage` 猜测

源码级核查目标机 `winremote_mcp-0.4.24`（`C:\Program Files\Python312\Lib\site-packages\winremote`）：**没有** `PostMessage` / `SendMessage` / `SendInput` / `pydirectinput` / `KEYEVENTF` 直接调用，全部依赖 `pyautogui` 高级封装。真实差异是 `pyautogui` 虚拟键码链路不带硬件扫描码，而 Go 版使用 `KEYEVENTF_SCANCODE`。`Ctrl + K` 是 GFN 官方**文字输入**通道，不是游戏控制通道；`SendInput` 是 OS 层注入，不是物理真实 HID。

---

## 5. `0.4.0-gfn`：三种指针模式与多帧时间戳拼图

### 5.1 `Pointer-Mode-Tool`

按用户要求做三种模式，统一到一个工具：

| 模式 | 实现 |
|---|---|
| `teleport` | `SetCursorPos` 瞬时绝对定位（保留原 `Move-Tool` 行为），可选 `click` / `button` |
| `trackpad` | 连续 `MOUSEEVENTF_MOVE` 相对位移 + `human` / `smoothstep` / `linear` 缓动 + `jitter` 法向/低频/步间隔抖动；支持 `dx/dy` 与 `to_x/to_y` |
| `touch` | `InitializeTouchInjection` + `InjectTouchInput` + `POINTER_TOUCH_INFO`（PT_TOUCH），目标产生 `WM_POINTER` / `WM_TOUCH` |

`to_x/to_y` 落点偏差修复：Windows `Enhance Pointer Precision` 指针加速让首轮目标 `(900,520)` 实际落在 `(1016,565)`。增加 `clampGain()` / `absInt()`，记录 `startX/startY`，按实测增益做最多 4 轮闭环补偿。修复后 `landing [900,521]`（仅 1px Y 偏差）。

**行为风控口径**：用户原话「添加抖动，这样能防止人机验证不会过」；实现中明确定位为「降低被行为风控识别为机器人的概率」，返回 note 明确「不保证绕过任何检测」。

### 5.2 `Capture-Frames-Tool`

按用户要求做「AI 自己调用即可」的多帧观察工具：一次捕获 `count` 帧，缩略图按 `cols` 拼成一张 contact sheet，每格下方绘制 `#NN HH:MM:SS.mmm +NNNms` 时间帧戳，返回真正 MCP `image/png` 内容块 + JSON 元数据（每帧 `full_time` / `timestamp` / `offset_ms`）。支持 `region=[x,y,w,h]`、`interval_ms`、`thumb_width`、`show_timestamp`。用内置 5x7 点阵字模绘制时间戳，避免引入 `x/image/font` 新依赖。**普通静态画面与普通游戏仍用 `Screenshot-Tool`**，拼图只用于视频 / 动画 / 过场 / 队列变化。

Ollama 只读探测：本机与目标机 `11434` 均无响应，目标机 `where ollama` 找不到。因此工具**不硬依赖 Ollama**，只在 meta hint 中说明可把拼图交给本地视觉模型（如 Ollama `llava` / `qwen2-vl`）。

### 5.3 首个实测结果

- `teleport` ✅ `(400,300)`；
- `trackpad dx/dy + jitter` ✅ `moves_sent=30`；
- `trackpad to_x/to_y` ✅ `landing [900,521]`；
- `Capture-Frames-Tool` ✅ 4 帧时间戳拼图 `new_frames_sheet.png`（296,839 bytes）；
- `touch` ❌ `The parameter is incorrect.`

---

## 6. `0.4.1-gfn`：触控注入定案与自动降级

### 6.1 触控注入失败排查

初版 `pointerTouch()` 报 `InjectTouchInput failed, lasterr=The parameter is incorrect.`。按官方文档核对 `POINTER_TOUCH_INFO`（`POINTER_INFO` 96B + `TOUCH_FLAGS` / `TOUCH_MASK` / `rcContact` / `rcContactRaw` / `orientation` / `pressure`，共 144B）、官方状态机 `INRANGE|INCONTACT|DOWN → UPDATE* → INRANGE|UP`（`UP` 坐标必须等于最后 `UPDATE`）、`dwTime` 与 `PerformanceCount` 不能同时指定等规则，重写 6 个 `touchVariant` 自动尝试，仍全部失败。

为区分结构 / flags / 会话 / 权限，做了三轮穷举探针：

| 探针 | 环境 | 组合数 | 结果 |
|---|---|---|---|
| `touch_probe_remote.py` | SSH Session 0 | 1536 | `INIT=True`，`INJECT=False(5)` `ERROR_ACCESS_DENIED` |
| `touch_probe_s1.py` | MCP Session 1（`WinSta0\Default`，`OPEN_INPUT_DESKTOP=OK`） | 卡在环境确认 | 排除 Session 0 影响 |
| `touch_probe_s1_v2.py` | MCP Session 1 | 1152 | `INJECT=False(87)` `ERROR_INVALID_PARAMETER` 全部 |

合计 **2688 组参数全部失败**；`SIZEOF PI=96 PTI=144` 布局正确；`InitializeTouchInjection` 全部成功。**定案**：该 Windows 主机存在系统级 `InjectTouchInput` 拒绝，不是 Go 结构体、单一 flag、指针加速、会话、权限、桌面输入上下文或坐标边界问题；纯用户态无法在这台机器上产生真实 `WM_POINTER` / `WM_TOUCH`。

### 6.2 能力探测 + 自动等价降级

保留完整真实触控实现（换支持 `InjectTouchInput` 的主机仍可用），但新增：

- `mode=capability`：只读报告 `teleport` / `trackpad` / `touch` 支持情况；`touchCapability()` 用 `sync.Once` 缓存探测结果；
- `pointerTouch()` 首行 `if ok, reason := s.touchCapability(); !ok { return s.touchFallback(p, reason) }`；
- `touchFallback()`：`tap` / `hold` → `MoveMouse` + 左键 down/up；`swipe` → `MoveMouse` + 左键按下 + `pointerTrackpad()` 平滑拖拽 + 抬起；
- 返回 `effective_mode`、`fallback=true`、`touch_supported=false`、`path="SendInput mouse fallback (NO WM_POINTER/WM_TOUCH was generated)"`，**绝不伪装成真实触控事件**。

`capability` 当前实测：

```json
{
  "teleport": {"supported": true},
  "trackpad": {"supported": true},
  "touch": {"supported": false},
  "touch_supported": false,
  "touch_probe_error": "InjectTouchInput failed, lasterr=The parameter is incorrect.",
  "diagnosis_note": "Verified with 2688 parameter combinations across Session 0 (ERROR_ACCESS_DENIED/5) and Session 1 (ERROR_INVALID_PARAMETER/87); InitializeTouchInjection succeeded in all cases, PI=96B / PTI=144B layouts confirmed."
}
```

`touch tap` 自动降级落点 `(640,600)`；`touch swipe` 自动降级 `landing [560,429]`；`teleport` / `trackpad` 回归均正常。

---

## 7. 目标机清理（Python / Windows Remote MCP）

按用户要求删除目标机上的 Python 与 WinRemote MCP。清理前只读扫描确认：`C:\Program Files\Python312\python.exe`（3.12.9）、`C:\Windows\py.exe`、WindowsApps 别名、`\WinRemoteMCP` 任务（`python -m winremote --host 127.0.0.1 --port 8090`）、`site-packages\winremote`、`winremote_mcp-0.4.24.dist-info`、`Scripts\winremote*.exe`、`C:\Users\<USER>\.winremote`。

`vimcp_cleanup.ps1`（纯 ASCII，避免 Windows PowerShell 5.1 UTF-8 无 BOM 解析坑）+ `cleanup_target.py --apply`：

- `TASK_DELETE` 删除 `\WinRemoteMCP`；
- 删除 5 处 winremote 文件 / 目录；
- `PYTHON_UNINSTALL_ENTRIES: 8`，8 个 unique MSI GUID 全部 `MSI_EXIT: 0`；
- 删除 Python312 目录、`py.exe` / `pyw.exe`、WindowsApps 别名、注册表卸载项、Machine / User PATH 中的 Python312 项；
- **保留** `McpManagementService`（系统服务）、`WindowsMCP-GFN` 任务、`C:\Program Files\WindowsMCP`、GFN / Chrome 用户数据。

清理后验证：`where python` / `where py` 找不到；`\WinRemoteMCP` 找不到；Python312 与 winremote leftovers 找不到；Go MCP `/health` 仍为 `0.4.4-gfn` / 22 工具 —— **证明服务完全不依赖目标机 Python**。

---

## 8. `0.4.2–0.4.4-gfn`：普通桌面控制修复与收尾优化

### 8.1 起因

用户明确「普通控制电脑其实也是主要功能」，要求确认经过 GFN 输入层改写、截图重写、卸载 Python 之后，普通桌面控制是否仍正常。于是做了两阶段实机回归，发现 `State-Tool` 的交互元素、`App-Tool(switch)`、`Scrape-Tool` 三个工具报 `RPC error -32603: failed to initialize COM: 函数不正确`。

### 8.2 三层根因（逐层剥离）

1. **`go-ole@v1.3.0` 的 HRESULT 误判**：`ole.CoInitializeEx` 把任何非零 HRESULT 都当错误，而 `CoInitializeEx` 在线程已用兼容模型初始化 COM 时合法返回 `S_FALSE = 1`；`FormatMessage(1)` 在中文 Windows 上显示「函数不正确」。`0.4.2-gfn` 改为直接调 `ole32.CoInitializeEx`，接受 `S_OK / S_FALSE`，对 `RPC_E_CHANGED_MODE` 不做 `CoUninitialize`，并用 `runtime.LockOSThread()` 固定 COM 线程亲和性。
2. **ProgID 根本没注册**：修完 COM 后错误变成 `无效的类字符串`（`CO_E_CLASSSTRING`）。目标机注册表只读探测显示 `HKCR\UIAutomationCore.CUIAutomation` 与 `CUIAutomation8` 都不存在；coclass 只以 CLSID `{ff48dba4-60ef-4201-aa87-54103eef594e}` 注册（`C:\Windows\System32\uiautomationcore.dll`，`ThreadingModel=Both`）。
3. **IDispatch 后期绑定不可能成立**：本机 PowerShell 用该 CLSID 创建对象后 `QueryInterface(IID_IDispatch)` 返回 `E_NOINTERFACE (0x80004002)`。`IUIAutomation` 是 IUnknown 派生的纯 vtable 接口，上游用 `oleutil.CallMethod` / `GetProperty` 的 IDispatch 自动化调用**从来无法工作** —— 这解释了为何 `State-Tool` 一直打印 `[Unavailable - UI Automation error]`。

### 8.3 方案：Win32 窗口树后端，不猜 vtable

完整实现 `IUIAutomation` vtable 需要几十个方法索引、BSTR / SAFEARRAY / 缓存请求处理，任何一个索引错位都会让服务进程直接访问违规崩溃。因此改为**重写 `internal/uiautomation/automation.go` 为 Win32 HWND 树后端**，保持 `NewUIAutomation` / `GetRootElement` / `GetFocusedElement` / `ElementFromHandle` / `GetChildren` / `GetDescendants` / `GetInfo` / `GetBoundingRectangle` / `Release` / `Close` 公开 API 不变，调用方 `app.go` / `state.go` 无需大改：

- `GetWindow(GW_CHILD / GW_HWNDNEXT)` 遍历顶层窗口与子窗口，零 callback、零 COM 状态、零崩溃风险；
- `GetWindowTextW` / `GetClassNameW` / `GetWindowRect` / `IsWindowVisible` / `IsWindowEnabled` / `GetWindowThreadProcessId` 填 `ElementInfo`；
- `controlTypeOf()` 把常见窗口类映射成 `Button` / `Edit` / `ComboBox` / `List` / `Text` / `Window` 等；
- `App-Tool(switch)` 现在能真正枚举顶层窗口并 `SetForegroundWindow`；`State-Tool` 能列出可见窗口及坐标；`Scrape-Tool` 读取前台窗口与子控件文本。

### 8.4 `0.4.4-gfn` 收尾优化

| 优化 | 说明 |
|---|---|
| 移除 `go-ole` | 离线 `go mod tidy` 后 `go.mod` 只剩 `golang.org/x/sys v0.16.0`，`go.sum` 只剩 2 行 |
| 过滤壳窗口 | `State-Tool` 不再列 `WorkerW` / `Program Manager` / `ThumbnailDeviceHelperWnd` / `Chrome Legacy Window` / 1×1 辅助窗口 |
| 诚实文案 | `use_dom=true` 不再输出 `[DOM content extraction would go here]` 占位，改为明确说明 DOM 文本不可得并指向 `Screenshot-Tool` / `Capture-Frames-Tool` |
| `Scrape-Tool` | `url` 改为可选的信息性标签，明确「**不抓取远程 URL、不读浏览器 DOM**」，避免 AI 误以为能爬网页 |

### 8.5 回归结果（目标机 Session 1，真实输入）

| 阶段 | 结果 |
|---|---|
| phase1（只读 + 打开临时「运行」框） | **22 / 22 PASS** |
| phase2（运行框内 `Type` / `Click` / `Scroll` / `Drag` / `Ctrl+A` / `Esc`） | **8 / 8 PASS** |
| `--uia` 最终只读回归（`0.4.4-gfn`） | **13 / 13 PASS** |

只读回归覆盖 `State-Tool`（含 `use_vision` / `use_dom`）、`App-Tool(switch)`、`Scrape-Tool`（带 / 不带 url）、`Chain-Capability-Tool`、`Quick-Action-List-Tool`、`Wait-Tool`、`Screenshot-Tool`、`Capture-Frames-Tool`、`Pointer-Mode-Tool(capability)`。

**现场已恢复**：临时「运行」对话框完全关闭、光标复原到 `(659,533)`、无残留弹窗、服务 `0.4.4-gfn` / 22 工具在线。用户后续明确「原生客户端肯定不需要解决」，C 类 Raw Input 链路不再作为目标，文档中仅保留限制说明避免夸大。

---

## 9. 当前工具清单（22 个）

Tier 1 只读感知（9 个，始终注册）：
`State-Tool`、`Screenshot-Tool`、`Quick-Action-List-Tool`、`Chain-Capability-Tool`、`Window-Focus-Tool`、`App-Tool`、`Scrape-Tool`、`Wait-Tool`、`Capture-Frames-Tool`

Tier 2 输入工具（13 个，默认开启，`-no-input` 可整体关闭）：
`Click-Tool`、`Type-Tool`、`Move-Tool`、`Scroll-Tool`、`Drag-Tool`、`Shortcut-Tool`、`Game-Key-Tool`、`Mouse-Move-Relative-Tool`、`Mouse-Move-Path-Tool`、`Stream-Attach-Tool`、`Release-All-Tool`、`Game-Action-Tool`、`Pointer-Mode-Tool`

Tier 3 可选：`Powershell-Tool`（仅 `-enable-shell`，默认关闭）

---

## 10. 验证结果

```bash
GOSUMDB=off GONOSUMDB='*' go vet ./...
go build -trimpath -ldflags "-s -w" -o dist/windows-mcp-gfn.exe ./cmd/windows-mcp
go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist/windows-mcp-gfn-svc.exe ./cmd/windows-mcp
dist/windows-mcp-gfn.exe -selfcheck
python remote_control.py redeploy
python test_touch_fallback.py
```

```
go version go1.27.3 windows/amd64
VET_OK
BUILD_CLI_OK
BUILD_SVC_OK
version      : 0.4.4-gfn
transports   : stdio | http (MCP Streamable HTTP, POST /mcp)
tool_count   : 22
shell_tool   : disabled (default)
selfcheck OK: no keyboard/mouse event was sent
```

目标机 `/health`：`0.4.4-gfn` / `tools 22` / `transport streamable-http`。`windows-mcp-gfn.exe` 运行在 `Console Session# 1`，PID 随重启变化。

> **禁止**运行 `go test ./...`：上游 `service_test.go` / `tools_test.go` 含 `TestMoveMouse` 等会真实移动鼠标的测试。

---

## 11. 已知边界（务必读完）

1. **真实 GFN 网页版已验证通过，但结论不能外扩**。`F` / `Esc` / `W` / 相对鼠标视角在**网页版 GFN + 崩坏：星穹铁道**实测生效；GFN **原生客户端 / Raw Input / injected filtering** 仍未解决。
2. **仍是用户态 `SendInput`**，`is_real_hid=false`，带 `LLKHF_INJECTED` / `LLMHF_INJECTED`。它不是物理 HID 设备，不产生 `RAWMOUSE` / `MOUSE_INPUT_DATA` 包。
3. **C 类链路纯软件不可用**：需要内核虚拟 HID 驱动 + 有效签名（VHF / KMDF、attestation signing、已签名的 Parsec `parsecvusba`）或物理 USB HID 设备，超出「全部软件」范围。
4. **提权不改变性质**：管理员权限可绕过 UIPI 控制高完整性进程，但不会清除 injected 标记、不会把 `SendInput` 变成真 HID。
5. **触控注入在这台目标机上系统级不可用**：`mode=touch` 自动降级为等价鼠标动作并明确 `touch_supported=false`，不产生 `WM_POINTER` / `WM_TOUCH`。换支持 `InjectTouchInput` 的 Windows 主机时保留完整真实实现。
6. **jitter 只降低行为特征**：不承诺绕过任何人机验证 / bot check / 反作弊；在受反作弊保护的游戏中使用注入输入存在封号风险。
7. **Ollama 未检测到运行实例**：`Capture-Frames-Tool` 不依赖它，可把拼图交给任意本地视觉模型。
8. 上游其余文档（`README.md`、`DEPLOYMENT.md`、`SECURITY.md`、性能基准、`difyz9` Releases 链接）写于补丁之前，其中「11 个工具」「SSE/HTTP 双传输」等表述已过时，以本文件、`GFN_GUIDE.md`、`README_zh-CN.md`、`AI_MCP_GFN_GUIDE.md` 为准。

---

## 12. 改动文件清单

| 文件 | 操作 |
|---|---|
| `go.mod` | 保留 module path；`0.4.4-gfn` 起移除已废弃的 `github.com/go-ole/go-ole` |
| `go.sum` | 仅剩 `golang.org/x/sys v0.16.0` 两条（离线 `go mod tidy` 生成） |
| `internal/uiautomation/automation.go` | **重写**：COM/IDispatch → Win32 窗口树后端（`GetWindow GW_CHILD / GW_HWNDNEXT`） |
| `internal/tools/state.go` | 交互元素改用窗口树、过滤壳窗口、`use_dom` 改为诚实提示 |
| `internal/desktop/service.go` | 重写：删重复桩、加 `held` 跟踪、`Click` 走 `sendInputs` |
| `internal/desktop/keyboard.go` | 重写：40 字节 `INPUT`、`sendInputs`、UTF-16 代理对 |
| `internal/desktop/game.go` | 新增：扫描码 / 相对位移 / 平滑轨迹 / 释放 / 聚焦 / StreamAttach；同步真实 GFN 验证文案 |
| `internal/desktop/screenshot.go` | 重写：`CreateDIBSection` 替代 `GetDIBits`，强制 alpha=255 |
| `internal/desktop/pointer.go` | 新增：三模式指针 + jitter + 闭环落点校正 + capability + touch fallback |
| `internal/desktop/frames.go` | 新增：多帧时间戳拼图（5x7 点阵字模） |
| `internal/mcp/types.go` | 新增 `Content` / `TextContent` / `ImageContent` |
| `internal/mcp/server.go` | 重写：通知 / ping / resources / prompts / logging / image content / **RunHTTP** |
| `internal/tools/game.go` | 新增：10 个工具 + 18 个快捷动作 + 链路诊断；B 链路改为 `VERIFIED` |
| `internal/tools/app.go` | 新增 `args` / `url`，`launch` 走 `CreateProcess` 不经 shell；`Scrape-Tool` 改为窗口文本读取并诚实标注不抓 DOM |
| `internal/tools/pointer.go` | 新增：`Pointer-Mode-Tool`（四枚举） |
| `internal/tools/frames.go` | 新增：`Capture-Frames-Tool` |
| `cmd/windows-mcp/main.go` | 重写：22 工具注册、HTTP 传输、token 强制、`-log-file`、selfcheck |
| `dist/windows-mcp-gfn.exe` / `dist/windows-mcp-gfn-svc.exe` | 新构建产物 |
| `PATCH_NOTES.md` / `GFN_GUIDE.md` / `README_zh-CN.md` / `AI_MCP_GFN_GUIDE.md` | 同步到 `0.5.0-gfn` |

---

## 13. `0.5.0-gfn`：截图分辨率 / 编码 / 延迟与 token 优化

### 13.1 动机与关键事实

用户提出：① 能否调节传输分辨率与截图分辨率；② 如何降低传输时间与工具调用时间；③ 如何降低 AI 读图所需的 token。

关键事实：**视觉 token 由像素尺寸决定，与字节数 / 压缩率无关**。因此 `format=jpeg` 只省传输时间，不省 token；`scale` 同时省传输时间和 token，且是**平方级**（scale 0.5 → 像素数 1/4 → token 约 1/4）。

### 13.2 截图参数（`Screenshot-Tool`）

| 参数 | 范围 | 默认 | 作用 |
|---|---|---|---|
| `region` | `[x,y,w,h]` | 全屏 | 裁剪 |
| `scale` | 0.1–1.0 | 1.0 | GDI `StretchBlt` + HALFTONE 降采样 |
| `max_width` | ≥32 | — | 宽度上限，自动换算 scale |
| `format` | `png` / `jpeg` | `png` | JPEG 对照片 / 游戏帧小 5–10 倍 |
| `quality` | 1–100 | 75 | 仅 JPEG |
| `compression` | `fast` / `default` / `best` | `fast` | 仅 PNG；fast 约快 3 倍、大约 15% |

返回 meta 新增 `width` / `height` / `scale` / `format` / `quality` / `bytes` / `capture_ms` / `encode_ms`。`Capture-Frames-Tool` 同样新增 `format` / `quality`。

### 13.3 实测（目标机 1366×768，LAN）

| 配置 | 总耗时 | 字节 | capture | encode |
|---|---|---|---|---|
| 全屏 PNG（`0.4.4` 旧实现） | 617 ms | 1,017,238 | — | — |
| 全屏 PNG fast（新） | 388–604 ms | 738,558 | 81 ms | 152 ms |
| 全屏 PNG default | 397 ms | 712,502 | 63 ms | 209 ms |
| 全屏 JPEG q75 | 214 ms | 223,842 | 69 ms | 97 ms |
| 全屏 PNG fast scale=0.5 | 219 ms | 285,328 | 77 ms | 41 ms |
| 全屏 JPEG q60 scale=0.5 | **146 ms** | **59,053** | 86 ms | 26 ms |
| `max_width=960` JPEG q70 | 153 ms | 109,700 | 79 ms | 48 ms |
| region 400×300 PNG | 127 ms | 130,225 | 24 ms | 54 ms |
| region 400×300 JPEG q75 | **54 ms** | **29,752** | 16 ms | 15 ms |

多帧拼图（4 帧，`interval_ms=120`）：PNG 480px 宽 **1,050 ms** → JPEG 320px 宽 **811 ms**（−23%）。

### 13.4 token 预算

按 Claude 视觉公式 `tokens ≈ w×h/750`，OpenAI high detail 按 512px tile：

| 采集尺寸 | 像素数 | Claude 估算 | OpenAI high | 相对全屏 |
|---|---|---|---|---|
| 1366×768（全屏） | 1,048,576 | ≈1,398 | ≈1,105（6 tiles） | 基线 |
| 960×540 | 518,400 | ≈691 | ≈425 | −50% |
| 683×384（scale .5） | 262,144 | ≈350 | ≈425（2 tiles） | **−75%** |
| 512×288 | 147,456 | ≈197 | ≈255（1 tile） | −86% |
| 341×192（scale .25） | 65,472 | ≈87 | ≈255 | **−94%** |
| 400×300（region） | 120,000 | ≈160 | ≈255 | −89% |

OpenAI `detail=low` 固定 **85 tokens**，与尺寸无关。

### 13.5 输入延迟参数化

| 工具 | 新参数 | 默认 | 原固定值 | 说明 |
|---|---|---|---|---|
| `Type-Tool` | `char_delay_ms` | 10 | 10 | 0 = 最快；应用丢字时调高 |
| `Drag-Tool` | `delay_ms` | 100（合计 250） | 100 / 50 / 100 | 20–40 可明显提速 |
| `Shortcut-Tool` | `hold_ms` | 50 | 50 | 10–20 更快 |
| `Scroll-Tool` | `pre_move_delay_ms` | 50 | 50 | 0 = 不等待 |

`StreamAttach` 内部前置等待 80 ms → 30 ms（`settle_ms` 仍由调用方控制）。以上均为可变参数，旧调用签名不受影响。

### 13.6 实测框架开销（LAN）

| 操作 | 中位数 | 最小值 |
|---|---|---|
| `Move-Tool` 绝对定位 | 16.3 ms | 8.5 ms |
| `Pointer-Mode-Tool(teleport)` | 31.4 ms | 8.9 ms |
| `Pointer-Mode-Tool(trackpad, 200ms)` | 281.8 ms | 250.6 ms |
| `State-Tool` | 17.7 ms | 11.7 ms |
| `Wait-Tool(0.05s)` | 27.7 ms | 10.2 ms |
| `Game-Action-Tool(dry_run)` | 31.2 ms | 8.2 ms |
| `Chain-Capability-Tool` | 28.4 ms | 8.6 ms |

**框架固定开销约 8–12 ms/次**。因此减少调用次数与降低单次成本同样重要：

- `Capture-Frames-Tool` 一次看 4 帧，替代 4 次 `Screenshot-Tool`；
- `Game-Action-Tool` 一次完成组合动作（`sprint` = shift down → w down → hold → up）；
- `dry_run=true` 先预演，避免失败重试的往返。

### 13.7 推荐配方

| 场景 | 参数 |
|---|---|
| 普通 UI 定位 / 精确点击 | `Screenshot-Tool {region:[...]}`（PNG，scale=1） |
| 快速确认页面状态 | `{format:"jpeg",quality:60,scale:0.5}` |
| 游戏 / 串流观察（低带宽） | `{format:"jpeg",quality:55,scale:0.5,max_width:960}` |
| 视频 / 动画 / 排队多帧 | `Capture-Frames-Tool {count:4,thumb_width:320,format:"jpeg",quality:70}` |
| 批量文本输入 | `Type-Tool {char_delay_ms:0}` |
| 快速拖拽 | `Drag-Tool {delay_ms:30}` |

### 13.8 诚实边界

- `scale` 走 GDI `StretchBlt` + HALFTONE，缩小后**文字变糊**，像素级点击坐标会失准；需要精确坐标时用 `scale=1` + `region`。
- JPEG 有损，压缩伪影影响小字号文字识别；UI 自动化优先 PNG。
- token 估算基于公开公式，不同模型 / 版本的图像预处理（缩放、切块、采样）会带来偏差，实际以模型账单为准。
- 延迟实测依赖网络与目标机负载，本表为 LAN 千兆条件；Tailscale 中继或 WiFi 更慢，但**相对收益比例**不变。

## 14. `0.6.0-gfn`：按《MCP 改进方案》落地的候选改进

### 14.1 已实现且已验证

| 文档项 | 实现 | 验证 |
|---|---|---|
| P0-2 坐标换算 | 截图 meta 新增 `image_to_screen`：`screen = offset + image/scale`，并附公式说明 | 本机 + 目标机实测 `region [0,0,320,240]` / `preset=token`，meta 完整返回 |
| P0-1 光标不同步 | meta 带 Windows 光标坐标、`session`（含 `last_attach_click`）、可选 `mark_cursor` 十字 | 目标机 `Status-Tool` / `Screenshot-Tool` 实测可用 |
| P0-3 小字糊 / 参数难猜 | `preset=sharp|balanced|fast|token`；小区域低方差给 `warnings` | 单元测试 + 端到端调用 |
| P1-6 等画面变化 | `Wait-Change-Tool`：16×16 灰度指纹 / 标题变化 / `title_contains` | 目标机实测 timeout 返回、轮询次数与耗时正确 |
| P1-7 点击结果 | `Click-Tool(verify=true)`：点击区前后指纹 + 前台标题对比 | 代码路径已编译；实际点击未在本轮发出（避免动用户鼠标） |
| P1-8 参数报错 | Click/Type 缺参给可复制示例，`Type-Tool.loc` 可省略 | 静态检查 + 编译 |
| P1-11 首次慢 | 图形面板健康检查重试 3 次，退避 350/700ms | 前端逻辑 |
| P1-16 拼图分辨率 | 0.5.0 已有 `Capture-Frames-Tool` 的缩略图宽 / JPEG | 沿用 |
| P2 操作日志 | 服务端每次调用记工具名 / 耗时 / 成败到 `-log-file`，**不记参数** | 本机测试日志 |

### 14.2 已实现但需在真实 GFN 上目视确认

- `Session-Mode-Tool(mode=ui)`：先 `Ctrl+L` 让浏览器地址栏拿焦点（文档失焦会释放 pointer lock），再 `Esc` 只作用于地址栏，而不是把 Esc 发给网页内容。浏览器不向 Win32 暴露真实 pointer lock 状态，因此返回里明确标注 `verified_on_real_gfn=false` 与 hint 性质。**不要把它当成已实测结论。**
- `safety.hide_cursor_on_stream`：默认关闭。`ShowCursor` 是进程级引用计数，进程异常退出可能留下隐藏光标。

### 14.3 新增工具（22 → 27）

`Wait-Change-Tool`、`Template-Match-Tool`、`Settings-Tool`、`Status-Tool`、`Session-Mode-Tool`。

### 14.4 模板匹配（特殊图形识别的替代方案）

`Template-Match-Tool` 用归一化互相关（NCC）：先把模板缩到 ≤96px 做粗扫，再把候选点映射回原分辨率精修 ±3px，非极大值抑制后返回真实屏幕矩形与置信度，`annotate=true` 画红框。纯 Go、无外部库、无网络。内存合成图单元测试通过（模板 32×28，命中误差 ≤2px）。

### 14.5 完整 OCR：已在 0.6.1 交付（以下为此前的障碍记录）

本机 `Windows.Media.Ocr.OcrEngine.AvailableRecognizerLanguages` 返回 `zh-Hans-CN / en-US / en-GB`，说明引擎存在；但当前执行环境禁止加载 .NET/WinRT 互操作程序集（`Add-Type` 与 `Reflection.Assembly.LoadFrom` 均被安全策略拦截），本机也没有 Tesseract / C# 编译器，因此**无法端到端验证一次真实 OCR 调用**。按「不把未验证代码当成品」的原则，0.6.0 未附带 OCR；0.6.1 已在目标机找到可执行路径并交付，见第 15 节。

可行方案（需你选择）：
1. 在目标机部署一个 C#/WinRT 小助手（调用 `OcrEngine.RecognizeAsync`），由 MCP 以子进程调用并接收词框 JSON；在目标机上实测语言包与延迟后交付。
2. 接入你指定的在线 OCR API（需密钥与出网许可），延迟与隐私成本更高。
3. 若只需「读固定数字/按钮文字」，优先用 `Template-Match-Tool` 或 `region` 放大截图，成本最低。

### 14.6 图形控制台

单文件 `tools/console.html`（工作区副本 `windows_mcp_console.html`），Material 3 浅色风格，无需构建。通过 MCP Streamable HTTP 调用同一套工具；token 只存浏览器 localStorage，可选择读取 `deploy_token.txt`。包含连接/重试、状态卡片、截图预设与坐标换算、会话模式切换、等待变化、模板匹配标注、全部设置读写与恢复默认。

### 14.7 自启动状态

目标机 `WindowsMCP-GFN` 计划任务已设为 **Disabled**（`schtasks /query ... /v /fo CSV` 中状态字段为 `Disabled`），服务当前仍以手动方式运行，`/health` 为 `0.6.0-gfn` / 27 工具。重启后不再自动启动；需要时运行 `schtasks /run /tn WindowsMCP-GFN`（Run 前需临时 `/enable`，Run 后再 `/disable`）。

## 15. `0.6.1-gfn`：OCR 落地（已在目标机验证）

### 15.1 为什么 0.6.0 说做不到、0.6.1 又做到了

0.6.0 的判断基于**控制端**环境：那里禁止加载 WinRT/.NET 互操作程序集，也没有 Tesseract / C# 编译器，所以无法端到端验证。
用户授权连接目标机后，在目标机上确认了另一条路径：Windows 10/11 自带 `Windows.Media.Ocr` 且 `zh-Hans-CN` 语言包可用；PowerShell 5.1 可通过
`Add-Type -AssemblyName System.Runtime.WindowsRuntime` 加载异步扩展，但真正的类型名是 `System.WindowsRuntimeSystemExtensions`（不是 `System.Runtime.WindowsRuntime.WindowsRuntimeSystemExtensions`），
且 `AsTask<T>` 在 PowerShell 里无法自动推断泛型，必须用反射 `MakeGenericMethod` 显式代入 `StorageFile / IRandomAccessStream / BitmapDecoder / SoftwareBitmap / OcrResult`。
C# 编译器虽然在目标机存在，但 `csc.exe` 对 `System32\WinMetadata\*.winmd` 的 WinRT 投影失败（`Windows.*` 命名空间不可见），故未采用。

### 15.2 交付形态

- 目标机 `C:\Program Files\WindowsMCP\ocr.ps1`：调用 WinRT OCR，输出 UTF-8 JSON（每行/每词的文本与像素框）。
- 服务新增 `OCR-Tool`：`region` 可选裁剪、`language` 默认 `zh-Hans-CN`、`annotate` 默认 true。截图后以 `HideWindow` 启动助手（不弹窗），解析 JSON 后把词框按 region 偏移换成**真实屏幕坐标**。
- 返回两块 MCP content：① JSON 文本（full text、每个词的 index/text/x/y/w/h、ocr_ms）；② 真正的 `image/png` 内容块，彩色框 + 3×5 点阵编号标注。AI 端可直接读到文字与坐标，不必看图猜。
- 服务默认在 exe 同目录找 `ocr.ps1`，也可用 `-ocr-script` 指定路径。

### 15.3 实测结果（DESKTOP-B5MJHEL，2026-11-17）

| 调用 | 结果 |
|---|---|
| 助手直连测试图 | `{"ok":true,"language":"zh-Hans-CN","width":1000,"height":480}`，识别到 `1025` / `1050` 及坐标 |
| `OCR-Tool(annotate=false)` 全屏 | 330 个词框，`ocr_ms=12192`，返回完整文本（中文/英文/数字混排，含屏幕坐标） |
| `OCR-Tool(region=[280,0,420,70],annotate=true)` | 20 个词框，`ocr_ms=16336`，返回 `text` + `image` 两块；标注图有彩色框与编号，已目视确认 |
| `/health` | `0.6.1-gfn` / 28 tools |

**边界**：Windows OCR 是离线语言包模型，密集小字与艺术字识别率有限（测试中出现过「下载→卜载」等误识）；全屏识别约 12 秒，属于「按需调用」而非真正实时视频 OCR。需要更快时请紧贴文字用 `region`，或改用 `Template-Match-Tool` 识别固定数字/图标。

### 15.4 图形面板

`tools/console.html` 增加「OCR 文字」页：识别区域、语言、标注开关、文字直出（可复制给 AI）、标注截图预览、词框坐标表。JS 语法检查通过。

---

## 16. `0.6.2-gfn`：面向普通电脑操控的优化

用户明确「目前先做具体给电脑普通操控用的」。这一版不再围绕 GFN，而是补齐日常桌面任务里最费往返的几步。

### 16.1 新增工具（28 → 33）

| 工具 | 解决的问题 | 关键参数 |
|---|---|---|
| `Clipboard-Tool` | AI 端与电脑之间搬文字，长文本/中文比逐字符快一个数量级 | `action=get\|set`, `text` |
| `File-Tool` | `Powershell-Tool` 默认关闭后，AI 缺少只读查看文件/目录的手段 | `action=read\|list`, `path`, `max_bytes` |
| `Window-List-Tool` | 点击前先确认目标窗口，避免点到背后的窗口 | `filter`, `limit` |
| `Find-Element-Tool` | 不再从截图猜按钮坐标，直接在 Win32 HWND 树里按名称/类名找 | `text`, `limit` |
| `Form-Fill-Tool` | 「点输入框 → 输入 → 回车」由 3 次 MCP 往返合并成 1 次 | `loc`, `text`, `clear`, `press_enter`, `method=auto\|type\|paste` |

`App-Tool(mode=switch)` 切换后额外调用 `service.WindowInfo(0)`，返回真实聚焦窗口的标题与矩形，避免误判切换结果。

### 16.2 安全边界

- `File-Tool` 只允许 `read` / `list`，拒绝 `.key/.pem/.ppk/.pfx/.p12/.exe/.dll/.zip/.7z`、`deploy_token.txt`、`.env`、`config.yaml`、`id_rsa*`、`AppData`、`.ssh`、`.aws`、`.workbuddy-ai`；UTF-8 校验通过才返回，上限 1 MB。
- `Clipboard-Tool` 只处理 `CF_UNICODETEXT`，不读图片/文件，不启动 PowerShell。
- `Form-Fill-Tool` 会发送真实输入，因此参数校验必须在任何 `SendInput` 之前完成（见 16.4）。

### 16.3 剪贴板实现细节

`internal/desktop/clipboard.go` 用 `OpenClipboard` / `GetClipboardData(CF_UNICODETEXT)` / `GlobalLock` / `GlobalSize` 读取；写入用 `GlobalAlloc(GMEM_MOVEABLE)` + `GlobalLock` + `SetClipboardData`。

`golang.org/x/sys@v0.16.0` 没有 `GlobalLock` 的 Go 封装，`NewProc.Call` 返回 `uintptr`；直接 `unsafe.Pointer(ptr)` 会被 `go vet` 的 `unsafeptr` 判为 misuse。这里改为通过 `reflect.SliceHeader` 建立 `[]uint16` 视图：内存由 `GlobalAlloc` 持有，不在 Go heap 上、GC 不可见，且只在锁定期间访问，因此该模式在本场景成立。同时补上 `SetClipboardData` 失败时的 `GlobalFree`，避免句柄泄漏。

结果：`go vet ./...` 从 2 条 warning 变为 0。

### 16.4 测试中发现并修复的两个真实缺陷

新增 `internal/tools/ordinary_test.go`（纯参数校验，不发输入、不开窗口）时暴露：

1. `Find-Element-Tool` 的 `text="  "`（纯空格）没有触发必填校验，会拿空格去遍历控件树。修复：`strings.TrimSpace` 后再判断。
2. `Form-Fill-Tool` 传入 `loc=[100]`（长度错误）时旧代码只是把 `haveLoc` 置回 false，**静默忽略错误参数并继续输入文字**。修复：只要 `loc` 字段存在就必须严格校验为 2 个整数，否则直接返回错误，绝不进入输入层。

同时更新了 `internal/mcp/server_test.go` 三处过时断言（服务名 `windows-mcp-go-gfn`、`protocolVersion 2025-06-18`、工具返回值为 `[]Content`），使 `go test -short ./...` 全绿。

### 16.5 图形面板

`tools/console.html` 增加「普通操控」页：剪贴板读写/粘贴/复制选中、只读文件、窗口列表、控件查找、一次填入表单（含「先看前台窗口」确认）、切换应用；关于页同步修正了 OCR 那一栏此前「未交付」的过时描述。

### 16.6 验证状态

| 项目 | 结果 |
|---|---|
| `go vet ./...` | 通过，0 warning |
| `go test -short ./...` | 4 个包全部 ok |
| `go build` | `dist/windows-mcp-gfn.exe` + `dist/windows-mcp-gfn-svc.exe` 均成功 |
| `-selfcheck` | `version 0.6.2-gfn` / `tool_count 33` / shell disabled / 未发送任何输入 |
| JS 语法 | `node --check` 通过 |
| 目标机部署（2026-11-17 休眠恢复后补做） | 已上传 `windows-mcp-gfn-svc.exe`，结束旧进程后替换；`/health` = `0.6.2-gfn` / 33 tools；`WindowsMCP-GFN` 计划任务重新设为 Disabled；服务在 Console Session#1 手动运行 |
| 控制端远程复核 | `GET /health` = `0.6.2-gfn` / 33；`tools/list` 33 项且 5 个新工具全部存在；`Status-Tool` 调用返回 text 内容块 |


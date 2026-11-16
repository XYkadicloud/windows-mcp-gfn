# Windows MCP Go (GFN) — 面向 AI 的连接与使用教程

> 本文档可以直接交给另一个 AI Agent 阅读。它包含**怎么连接、有哪些工具、怎么操作 GeForce NOW、怎么排查、以及不能做什么**。
> 服务已安装、已启动、已在真实 GFN 上实测通过，无需再做安装或配置。

---

## 0. 先读结论

| 项 | 值 |
|---|---|
| 服务名 | `windows-mcp-go-gfn` |
| 版本 | **`0.5.0-gfn`** |
| 协议 | MCP **Streamable HTTP**（JSON-RPC 2.0），`protocolVersion: 2025-06-18` |
| 主端点 | **`http://192.168.1.100:8090/mcp`** |
| 备用端点 | `http://100.64.0.1:8090`（Tailscale，主端点不通时自动降级） |
| 健康检查 | `GET /health`（也需带 token） |
| 工具数 | **22** |
| 认证 | Bearer token，存于本机 **`<WORKDIR>\deploy_token.txt`** |
| 运行位置 | 目标机 `DESKTOP-TARGET` 的 `Console Session# 1`（用户可见桌面） |
| 可执行 | `C:\Program Files\WindowsMCP\windows-mcp-gfn.exe` |
| 计划任务 | `WindowsMCP-GFN`（`-LogonType Interactive -AtLogOn`） |
| 日志 | `C:\ProgramData\WindowsMCP\server.log` |
| 运行时依赖 | **无**（目标机 Python 已彻底卸载，服务仍正常运行） |

**已实测通过的结论**：在**真实 GeForce NOW 网页版 + 《崩坏：星穹铁道》**上，网页文本输入、点击排队进入游戏、扫描码 `F`（打开活动界面）、`Esc`（返回）、`W` 长按移动 + 相对鼠标视角均被远端游戏接收，前后截图几何变化 **29.86%**。这证明 B 链路（网页 pointer lock 串流）纯软件可用。

**不能外扩的结论**：GFN **原生客户端 / Raw Input / injected filtering** 仍不可用；`SendInput` 不是真实 HID；触控注入在这台目标机上被系统级拒绝（已自动降级）。详见第 9 节。

---

## 1. 怎么连接

### 1.1 HTTP 请求格式

```
POST /mcp
Content-Type: application/json
Accept: application/json, text/event-stream
Authorization: Bearer <TOKEN>
MCP-Protocol-Version: 2025-06-18
```

token 也支持 `X-MCP-Token: <TOKEN>` 或 `?token=<TOKEN>`。三处任选其一。

- 普通请求返回 `200` + `application/json`（或按 `Accept` 返回 SSE）；
- **通知**（`notifications/*` 或无 `id`）返回 **202 Accepted，无响应体**，不要等响应；
- 支持单条 JSON-RPC，也支持批量数组；
- `GET` → 405，`DELETE` → 204；
- 支持 CORS。

### 1.2 三步握手

```jsonc
// 1) initialize
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{
  "protocolVersion":"2025-06-18","capabilities":{},
  "clientInfo":{"name":"my-agent","version":"1.0"}}}

// 2) notifications/initialized  —— 这是通知，202，无响应体
{"jsonrpc":"2.0","method":"notifications/initialized"}

// 3) tools/list
{"jsonrpc":"2.0","id":2,"method":"tools/list"}

// 4) tools/call
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{
  "name":"Screenshot-Tool","arguments":{}}}
```

### 1.3 通用 MCP 客户端配置（Streamable HTTP）

不同客户端字段名略有差异，核心是 `type: "http"` + `url` + `headers`：

```json
{
  "mcpServers": {
    "windows-mcp-gfn": {
      "type": "http",
      "url": "http://192.168.1.100:8090/mcp",
      "headers": {
        "Authorization": "Bearer <TOKEN>",
        "MCP-Protocol-Version": "2025-06-18"
      }
    }
  }
}
```

若客户端只支持 `stdio`，可在本机用 `upstream/windows-mcp-go/dist/windows-mcp-gfn.exe -transport stdio` 以 stdio 方式拉起（但那样控制的是**本机**，不是目标机；要控制目标机必须用上面的 HTTP 端点）。

### 1.4 现成的 Python 客户端（推荐）

`<WORKDIR>\mcp_client.py` 已封装好 token 读取、LAN / Tailscale 自动降级、SSE 解析、图片内容块解码：

```python
from mcp_client import MCP

m = MCP()                          # 自动读 deploy_token.txt，自动选可达端点
print(m.health())                  # {'ok': True, 'version': '0.5.0-gfn', 'tools': 22, ...}
print(m.initialize())
m.notify_initialized()
print(m.list_tools())              # 22 个工具名

text, images = m.call_tool("Screenshot-Tool")     # 返回 (文本, [(mime, bytes), ...])
m.save_image(images[0], "shot.png")

text, images = m.call_tool("Capture-Frames-Tool", {"count": 4, "cols": 2, "interval_ms": 300})
print(text)                        # JSON meta：每帧 full_time / timestamp / offset_ms
m.save_image(images[0], "frames.png")
```

`call_tool()` 返回 `(text, images)`：把 `result.content[]` 里的 `image` 块自动 `base64.b64decode`，`text` 块用换行拼接。

### 1.5 连通性自检

```python
from mcp_client import MCP
m = MCP()
h = m.health()
assert h["ok"] and h["version"] == "0.5.0-gfn" and h["tools"] == 22
print("OK", h["transport"], h["protocolVersion"])
```

期望输出：`OK streamable-http 2025-06-18`。

---

## 2. 22 个工具地图

### 2.1 只读感知（9 个，永远可用）

| 工具 | 什么时候用 | 关键参数 |
|---|---|---|
| `State-Tool` | 看当前桌面状态、光标位置、UI 元素树 | 无 |
| `Screenshot-Tool` | **单帧截图**（普通游戏、静态画面、每次动作后观察） | `region=[x,y,w,h]` 可选 |
| `Capture-Frames-Tool` | **多帧变化**（排队、加载、过场、视频、动画） | 见第 5 节 |
| `Chain-Capability-Tool` | 决定用哪条输入链路，**任何控制任务的第一步** | 无 |
| `Quick-Action-List-Tool` | 查 18 个一键动作 id | 无 |
| `Window-Focus-Tool` | 把窗口置前并读标题 / 矩形 | `hwnd`（0 = 前台） |
| `App-Tool` | 启动 / 调整 / 切换应用 | 见第 4 节 |
| `Scrape-Tool` | 提取窗口文本 | — |
| `Wait-Tool` | 等待 | — |

### 2.2 输入工具（13 个）

| 工具 | 什么时候用 | 不要用在 |
|---|---|---|
| `Click-Tool` | 普通网页按钮、GFN 页面按钮 | pointer lock 建立后的视角控制 |
| `Type-Tool` | 文本框输入（GFN 搜索框、中文 / emoji） | 游戏按键 |
| `Move-Tool` | 普通桌面绝对定位 | 游戏 / pointer lock |
| `Scroll-Tool` / `Drag-Tool` / `Shortcut-Tool` | 普通桌面 | 游戏按键 |
| `Pointer-Mode-Tool` | 三模式指针：`teleport` / `trackpad`（平滑+抖动）/ `touch`（自动降级）+ `capability` | 见第 5 节 |
| `Game-Key-Tool` | **游戏按键**：WASD / F / Esc / Space / Shift … 扫描码 | 文本框 |
| `Mouse-Move-Relative-Tool` | 单次相对位移 | 绝对定位场景 |
| `Mouse-Move-Path-Tool` | 平滑相对视角轨迹 | 绝对定位场景 |
| `Stream-Attach-Tool` | 建立 pointer lock（聚焦 + trusted click + settle） | 普通网页 |
| `Release-All-Tool` | **收尾必调**，释放所有按键 / 鼠标键 | — |
| `Game-Action-Tool` | 一次调用完成组合动作，支持 `dry_run` | — |

### 2.3 默认不注册

`Powershell-Tool`（任意命令执行）默认关闭，需服务端显式 `-enable-shell`。**不要依赖它**。

---

## 3. 决策树：先判断 A / B / C

**任何控制任务第一步都调用 `Chain-Capability-Tool`（无参数）**，读返回值：

| 链路 | 场景 | `pure_software_ok` | 正确的工具组合 |
|---|---|---|---|
| **A** `A_web_dom` | 普通 Chrome 网页、表单、按钮 | `true` | `Click-Tool` / `Type-Tool` / `Shortcut-Tool` / `Move-Tool` |
| **B** `B_web_pointerlock` | GFN 网页版、WebRTC 串流、FPS pointer lock | **`true`（已实测）** | `App-Tool` → `Stream-Attach-Tool` → `Pointer-Mode-Tool(mode=trackpad)` / `Mouse-Move-Path-Tool` → `Game-Key-Tool` |
| **C** `C_native_rawinput` | 原生客户端、读 `WM_INPUT` / `RAWMOUSE` 的游戏 | `false` | **停止重试**，纯软件无解 |

B 链路当前返回的 `verified_on`：

```text
2026-11-15 real GeForce NOW WEB stream + Honkai: Star Rail:
F opened the in-game event UI, Esc returned,
W + Mouse-Move-Path moved character/camera (29.86% frame geometry change).
```

**如果判定为 C 类，换任何 flag、任何工具都没用**，直接向用户说明需要内核虚拟 HID 驱动或物理 HID 设备。

---

## 4. `App-Tool`：打开 GFN（含 Chrome profile 坑）

`launch` 模式支持 `args` 和 `url`。`args` 每一项作为**独立参数**直接传给 `CreateProcess`，不经 `cmd.exe`；`url` 在有 `name` 时追加为最后一个参数，无 `name` 时用默认浏览器打开。

```json
{
  "mode": "launch",
  "name": "C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe",
  "args": ["--profile-directory=Default", "--new-window"],
  "url": "https://play.geforcenow.com/"
}
```

> **重要**：GFN 登录态在 Chrome **第一个 `Default` profile**（账号含 GFN / NVIDIA / CloudGaming cookie）。`Profile 1` 没有登录态，开错会落到条款页 / `Sign Up | CloudGaming.my` 注册墙。这是之前实测踩过的坑。

其他模式：`resize`（`window_loc=[x,y]` / `window_size=[w,h]`）、`switch`（按应用名激活）。

---

## 5. 两个新增工具（本轮需求）

### 5.1 `Pointer-Mode-Tool` — 三种指针模式 + 能力探测

用户要求的「像正常移动鼠标一样、不瞬移」「加抖动」「模拟触控」全部在这个工具里。

| mode | 行为 |
|---|---|
| `teleport` | `SetCursorPos` 瞬时绝对定位（原 `Move-Tool` 行为），可 `click` |
| `trackpad` | 连续 `MOUSEEVENTF_MOVE` 相对位移 + 缓动 + 抖动，像手指在触控板上滑 |
| `touch` | `InitializeTouchInjection` + `InjectTouchInput` 真实触控；**不支持时自动等价鼠标降级** |
| `capability` | 只读，报告三种模式在本机的支持情况（无可见动作） |

**第一步永远先查能力**：

```json
{"mode":"capability"}
```

当前目标机返回：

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

完整参数：

| 参数 | 适用 | 默认 | 说明 |
|---|---|---|---|
| `mode` | 全部 | `teleport` | `teleport` / `trackpad` / `touch` / `capability` |
| `x`,`y` | teleport / touch | — | 绝对坐标（touch 且未给 `points` 时表示单点） |
| `click`,`button` | teleport | false / left | 到达后是否点击、`left`/`right`/`middle` |
| `dx`,`dy` | trackpad | — | 相对位移（可为负） |
| `to_x`,`to_y` | trackpad | — | 绝对目标，自动转相对轨迹并**闭环校正落点**（已解决 Windows 指针加速偏差） |
| `steps` | trackpad / touch | 30 / 24 | 插值步数 2–600 |
| `duration_ms` | trackpad / touch | 400 / 500 | 整段时长 0–60000 |
| `jitter` | trackpad | `0` | 抖动幅度 0–20：法向摆动 + 低频漂移 + 随机步间隔 |
| `easing` | trackpad | `human` | `human` / `smoothstep` / `linear` |
| `points` | touch | — | 绝对坐标 `[[100,200],[300,240]]`；1 点 = tap，多点 = swipe |
| `action` | touch | `tap` | `tap` / `swipe` / `hold` |
| `hold_ms` | touch | 80 | 按压时长 |
| `contact` | touch | 4 | 接触半径 |

示例：

```jsonc
// 瞬移 + 点击
{"mode":"teleport","x":815,"y":598,"click":true}

// 像触控板一样平滑移动（带抖动，降低机器人特征）
{"mode":"trackpad","dx":260,"dy":130,"steps":30,"duration_ms":500,"jitter":3,"easing":"human"}

// 精确到某点（自动补偿指针加速）
{"mode":"trackpad","to_x":900,"to_y":520,"jitter":2}

// 触控（本机会自动降级，返回 fallback=true / touch_supported=false）
{"mode":"touch","action":"tap","x":640,"y":600,"hold_ms":60}
{"mode":"touch","action":"swipe","points":[[300,300],[560,430]],"steps":20,"duration_ms":350}
```

**关于 jitter 的口径**：它只「降低被行为风控识别为机器人的概率」，**不保证绕过任何人机验证 / bot check / 反作弊**。工具描述与返回值都明确写了这一点，不要向用户承诺可绕过。

**关于 touch 降级**：`tap` / `hold` → 瞬移 + 左键；`swipe` → 平滑鼠标拖拽。返回 `effective_mode`、`fallback=true`、`touch_supported=false`、`path="SendInput mouse fallback (NO WM_POINTER/WM_TOUCH was generated)"`，**绝不伪装成真实触控事件**。换一台支持 `InjectTouchInput` 的 Windows 主机时，完整真实触控实现仍保留可用。

### 5.2 `Capture-Frames-Tool` — 多帧时间戳拼图

用途：**AI 自己调用**，一次看一段时间里画面怎么变化（排队人数、加载进度、动画、过场、视频）。**普通游戏与静态画面仍用 `Screenshot-Tool`**，不要默认替换。

| 参数 | 默认 | 说明 |
|---|---|---|
| `count` | `6` | 帧数 1–24 |
| `interval_ms` | `250` | 帧间隔 0–60000，总时长约 `(count-1)*interval_ms` |
| `cols` | `3` | 网格列数 1–6，行数自动 `ceil(count/cols)` |
| `thumb_width` | `480` | 每格宽度 120–960，高度按源图比例 |
| `show_timestamp` | `true` | 每格绘制 `#NN HH:MM:SS.mmm +NNNms` |
| `region` | — | 可选 `[x,y,w,h]` 只观察局部 |

返回：真正 MCP `image/png` 内容块 **+** JSON 元数据（`frame_count`、`sheet_width/height`、`frames[]` 每帧 `full_time` / `timestamp` / `offset_ms`）。

```jsonc
{"count":4,"cols":2,"interval_ms":300,"thumb_width":480,"show_timestamp":true}
```

实测输出示例（4 帧）：

```text
#1 19:30:43.113 +134ms
#2 19:30:43.535 +556ms
#3 19:30:43.935 +956ms
#4 19:30:44.375 +1396ms
```

**Ollama**：本机与目标机 `11434` 均探测无响应、`where ollama` 找不到，所以工具**不依赖 Ollama 运行**。可把拼图连同 `frames` 元数据交给任意本地视觉模型（如 Ollama `llava` / `qwen2-vl`）一次总结多帧变化；这是可选项，不是前置条件。

---

## 6. GeForce NOW 标准工作流（已实测）

```
1.  Chain-Capability-Tool                    → 确认 B 链路，读 caveat
2.  App-Tool(launch, args/url)               → 用 Default profile 打开 GFN 登录态
3.  Screenshot-Tool                          → 确认页面已登录
4.  Type-Tool / Click-Tool                   → 搜索 "Honkai: Star Rail"、点「开始游戏」
5.  Capture-Frames-Tool                      → 排队 / 加载时一次看多帧变化（可选）
6.  Click-Tool                               → 装备就绪后点「开始」、点「点击进入」
7.  Stream-Attach-Tool                       → 建立 pointer lock（聚焦 + trusted click）
8.  Pointer-Mode-Tool(mode=trackpad, jitter>0) / Mouse-Move-Path-Tool
                                            → 连续相对视角，不要用 Move-Tool
9.  Game-Key-Tool / Game-Action-Tool         → F 交互 / W 移动 / Esc 返回 / WASD
10. Screenshot-Tool                          → 观察反馈，形成「动作→截图→决策」闭环
11. Release-All-Tool                         → 收尾，务必执行
```

崩铁实测键位：`W/A/S/D` 移动、`Left Shift` 加速、`F` 交互、`Esc` 菜单、`C` 角色、`T` 编队；**空格不是跳跃**；鼠标右键普攻、鼠标移动切视角。

组合动作示例：

```jsonc
{"name":"Game-Action-Tool","arguments":{"action":"gfn_attach"}}
{"name":"Game-Action-Tool","arguments":{"action":"look_right","value":45,"duration_ms":250}}
{"name":"Game-Action-Tool","arguments":{"action":"move_forward","duration_ms":1200}}
{"name":"Game-Action-Tool","arguments":{"action":"fire","duration_ms":150,"repeat":3}}
{"name":"Screenshot-Tool","arguments":{}}
{"name":"Release-All-Tool","arguments":{}}
```

预演（不发任何输入）：`{"action":"sprint","dry_run":true,"duration_ms":800}`。

18 个内置动作：`gfn_attach`、`look_left/right/up/down`、`move_forward/back/left/right`、`jump`、`fire`、`aim`、`reload`、`crouch`、`sprint`、`interact`、`esc`、`release_all`。

---

## 7. 急停与安全

- **任何中断、异常、切换目标、结束任务，最后都要调 `Release-All-Tool`**，否则扫描码按下的 WASD / Shift 会在游戏里保持逻辑按下。
- `Game-Action-Tool` 在任何步骤失败时会自动调用 `ReleaseAll()` 兜底，但主动收尾仍不可省。
- `Game-Action-Tool(dry_run=true)` 只返回执行计划，不发任何输入 —— 不确定时先预演。
- 服务端 `Powershell-Tool` 默认关闭；**不要尝试通过任何方式执行任意命令**。
- 服务绑定 `0.0.0.0` 但强制 Bearer token；防火墙仅放行 `192.168.0.0/24` 与 Tailscale `100.64.0.0/10`。不要把 token 写进会外发的文档 / 代码 / 日志。

---

## 8. 目标机部署状态与「怎么在另一台电脑安装」

### 8.1 当前目标机状态（清理后）

| 项 | 状态 |
|---|---|
| `\WinRemoteMCP` 任务 | **已删除** |
| Python 3.12.9 / `C:\Program Files\Python312` / `py.exe` / WindowsApps 别名 | **已卸载删除** |
| `site-packages\winremote` / `winremote*.exe` / `C:\Users\<USER>\.winremote` | **已删除** |
| `McpManagementService` | 保留（系统服务，STOPPED） |
| `WindowsMCP-GFN` 任务 | **保留**，运行中 |
| Go MCP `/health` | `0.5.0-gfn` / 22 工具 / `streamable-http` |
| Chrome / GFN 用户数据 | 保留，未动 |

清理后复测 `where python` / `where py` 均找不到，Go MCP 仍健康 —— **服务完全不依赖 Python**。

### 8.2 在另一台 Windows 电脑安装（可复制流程）

1. 复制 `dist/windows-mcp-gfn-svc.exe` 到目标机，改名为 `C:\Program Files\WindowsMCP\windows-mcp-gfn.exe`（同时可放一份 CLI 版 `windows-mcp-gfn-cli.exe` 供调试）。
2. 生成一个随机 token，保存到控制端（例如 `deploy_token.txt`）。
3. 用**交互登录计划任务**启动（关键：必须落在用户可见会话，SSH / SYSTEM 启动的 Session 0 进不去桌面）：

```powershell
$dir='C:\Program Files\WindowsMCP'; $logDir='C:\ProgramData\WindowsMCP'
New-Item -ItemType Directory -Force -Path $dir,$logDir | Out-Null
$exe=Join-Path $dir 'windows-mcp-gfn.exe'
$argLine='-transport http -host 0.0.0.0 -port 8090 -token <TOKEN> -log-file "'+(Join-Path $logDir 'server.log')+'"'
$action=New-ScheduledTaskAction -Execute $exe -Argument $argLine -WorkingDirectory $dir
$principal=New-ScheduledTaskPrincipal -UserId '<WINDOWS_USER>' -LogonType Interactive -RunLevel Highest
$trigger=New-ScheduledTaskTrigger -AtLogOn -User '<WINDOWS_USER>'
$settings=New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -MultipleInstances IgnoreNew
Register-ScheduledTask -TaskName 'WindowsMCP-GFN' -InputObject (New-ScheduledTask -Action $action -Principal $principal -Trigger $trigger -Settings $settings) -Force
Start-ScheduledTask -TaskName 'WindowsMCP-GFN'
```

4. 防火墙放行 8090（仅信任网段）：

```powershell
New-NetFirewallRule -Name 'WindowsMCP-GFN-8090' -DisplayName 'Windows MCP Go GFN (8090)' `
  -Direction Inbound -Protocol TCP -LocalPort 8090 -Action Allow -Profile Any `
  -RemoteAddress @('192.168.0.0/24','100.64.0.0/10')
```

5. **检查 Windows Defender 是否自动生成了 Inbound Block 规则**（Block 优先级高于 Allow，会导致连接超时）；若有则删除并补程序级 Allow。这是本机实测踩过的坑。
6. 从控制端验证：`GET /health` → `ok=true` / `0.5.0-gfn` / `tools=22`。
7. 若走公网，优先用 Tailscale IP + token，不要直接暴露到公网。

现成脚本：`remote_control.py`（`install` / `redeploy` / `status` / `netdiag` / `fixfw` / `cleanup_scan`）与 `cleanup_target.py --apply` 已封装上述流程，但脚本里的 HOST / USER / KEY 是针对当前目标机写死的，换机器需先改常量。

---

## 9. 诚实边界（不要向用户夸大）

1. **真实 GFN 网页版已验证通过，但结论不能外扩**。证据是 `F` 打开活动界面、`Esc` 返回、`W` + 相对鼠标造成 `29.86%` 画面几何变化。GFN **原生客户端 / Raw Input / injected filtering** 仍未解决。
2. **所有输入都是用户态 `SendInput`**，带 `LLKHF_INJECTED` / `LLMHF_INJECTED`，`is_real_hid=false`。它不是物理 HID 设备，不产生 `RAWMOUSE` / `MOUSE_INPUT_DATA` 包。C 类需要内核虚拟 HID 驱动 + 有效签名（VHF / KMDF、attestation signing、已签名的 Parsec `parsecvusba`）或物理 USB HID 设备，超出纯软件范围。
3. **提权不改变性质**：管理员权限可绕过 UIPI 控制高完整性进程，但不会清除 injected 标记。
4. **触控注入在这台目标机系统级不可用**：2688 组参数在 Session 0（错误码 5）与 Session 1（错误码 87）全部失败，`InitializeTouchInjection` 全部成功、`PI=96B` / `PTI=144B` 布局正确。`mode=touch` 自动降级并明确标注，不产生 `WM_POINTER` / `WM_TOUCH`。
5. **jitter 只降低行为特征**，不承诺绕过任何人机验证 / bot check / 反作弊；在受反作弊保护的游戏中使用注入输入存在封号风险。
6. **`Ctrl + K` 是 GFN 官方文字输入通道**，不是游戏控制通道；`SendInput` 是 OS 层注入，不是物理真实 HID。（此前另一 AI 说「winremote 用 PostMessage/SendMessage 导致 GFN 失效」已被源码级证伪：`winremote_mcp 0.4.24` 实际依赖 `pyautogui`，没有 `PostMessage` / `SendMessage` / `SendInput` / `pydirectinput` 直接调用；真实差异是虚拟键码不带硬件扫描码。）
7. **Ollama 未检测到运行实例**，`Capture-Frames-Tool` 不依赖它。

---

## 10. 故障排查速查

| 现象 | 处理 |
|---|---|
| `/health` 连不上 | 确认服务在 `Console Session# 1`；查 Defender 自动 Block 规则；查 8090 放行；查 token |
| `tools/list` 少工具 | 服务端是否加了 `-no-input`；用 `-selfcheck` 核对 22 个 |
| 截图报 `failed to get DIB bits` | 部署的不是 `0.5.0-gfn`，重新 `redeploy` |
| 视角不转 / 撞屏边 | 用了绝对定位，改 `trackpad` / `Mouse-Move-Path-Tool` |
| WASD 不动但打字可以 | 用了 `Type-Tool`，改 `Game-Key-Tool` 扫描码 |
| 按键松不开 | 立即 `Release-All-Tool` |
| GFN 落到条款页 / 注册墙 | Chrome 开错 profile，用 `--profile-directory=Default` |
| 普通网页能用、GFN 不能用 | 先 `Chain-Capability-Tool`；C 类停止重试 |
| pointer lock 没建立 | 窗口置前；`Stream-Attach-Tool` 的 trusted click 是前提；调大 `settle_ms` |
| `touch` 返回 `fallback=true` | 预期行为（该主机不支持触控注入），看 `touch_supported=false` |
| 截图是一大段文本 | 用 `Screenshot-Tool` / `Capture-Frames-Tool`，不要用 `State-Tool` 截断的 base64 |

---

## 11. 可直接复制给 AI 的系统提示词片段

```
你通过 MCP Streamable HTTP 控制一台 Windows 电脑。
端点 http://192.168.1.100:8090/mcp，备用 http://100.64.0.1:8090，
Bearer token 在 <WORKDIR>\deploy_token.txt，
协议版本 2025-06-18，服务版本 0.5.0-gfn，共 22 个工具。

规则：
1. 任何控制任务先调 Chain-Capability-Tool 判断 A/B/C 链路；C 类停止重试并说明纯软件无解。
2. 打开 GFN 用 App-Tool 的 --profile-directory=Default，否则会落到注册墙。
3. 游戏按键一律用 Game-Key-Tool（扫描码），不要用 Type-Tool；
   视角一律用 Pointer-Mode-Tool(mode=trackpad) 或 Mouse-Move-Path-Tool（相对位移），不要用 Move-Tool。
4. 进入串流先 Stream-Attach-Tool 建立 pointer lock。
5. 每次动作后用 Screenshot-Tool 观察；观察排队/加载/视频等随时间变化用 Capture-Frames-Tool。
6. 用 Pointer-Mode-Tool(mode=capability) 查三种指针模式支持情况；
   touch 若返回 fallback=true 属预期，别声称产生了真实触控事件。
7. jitter 只降低行为特征，不承诺绕过任何人机验证。
8. 中断、切换目标或结束时必须调 Release-All-Tool。
9. 不要尝试执行任意命令（Powershell-Tool 默认关闭）。
10. 不向用户夸大：真实 GFN 网页版已验证，原生客户端 / Raw Input / 真实 HID / 真实触控均不在能力范围内。
```

---

## 12. 相关文件

| 文件 | 用途 |
|---|---|
| `AI_MCP_GFN_GUIDE.md` | **本文件**（面向 AI 的连接与使用教程） |
| `mcp_client.py` | 现成 Python MCP 客户端（token / 降级 / 图片解码） |
| `deploy_token.txt` | HTTP Bearer token（**不要外发**） |
| `remote_control.py` | SSH 部署 / 热替换 / 状态 / 防火墙 / 清理扫描 |
| `cleanup_target.py` | 目标机 Python / WinRemote 清理（已执行 `--apply`） |
| `test_pointer_frames.py` / `test_touch_fallback.py` | 三模式 / 多帧拼图 / 触控降级实测脚本 |
| `upstream/windows-mcp-go/PATCH_NOTES.md` | 逐项代码改动与验证结果 |
| `upstream/windows-mcp-go/GFN_GUIDE.md` | 云游戏接入、工具参数、18 个动作、故障排查 |
| `upstream/windows-mcp-go/README_zh-CN.md` | 项目总览与快速开始 |
| `upstream/windows-mcp-go/dist/*.exe` | CLI 版与无窗口服务版可执行文件 |

---

## 13. 性能与 token 预算（`0.5.0-gfn`）

### 13.1 怎么调截图分辨率

`Screenshot-Tool` 支持 `region` / `scale` / `max_width` / `format` / `quality` / `compression`。

| 想要 | 参数 |
|---|---|
| 只看局部 | `region=[x,y,w,h]` |
| 降一半分辨率 | `scale=0.5` |
| 宽度不超过 960 | `max_width=960` |
| 体积最小 | `format="jpeg", quality=55, scale=0.5` |
| 无损且最快 | `format="png", compression="fast"` |

### 13.2 实测（1366×768，LAN）

| 配置 | 耗时 | 字节 | Claude token |
|---|---|---|---|
| 全屏 PNG（旧） | 617 ms | 1,017,238 | ≈1,398 |
| 全屏 PNG fast | 388–604 ms | 738,558 | ≈1,398 |
| 全屏 JPEG q75 | 214 ms | 223,842 | ≈1,398 |
| 全屏 JPEG q60 scale=0.5 | 146 ms | 59,053 | ≈350 |
| region 400×300 JPEG | 54 ms | 29,752 | ≈160 |
| CaptureFrames 4 帧 PNG 480 | 1,050 ms | — | — |
| CaptureFrames 4 帧 JPEG 320 | 811 ms | — | — |

### 13.3 token 估算表

| 尺寸 | 像素 | Claude ≈ | OpenAI high |
|---|---|---|---|
| 1366×768 | 1.05M | 1,398 | 1,105 |
| 960×540 | 518K | 691 | 425 |
| 683×384 | 262K | 350 | 425 |
| 512×288 | 147K | 197 | 255 |
| 341×192 | 65K | 87 | 255 |

OpenAI `detail=low` 固定 85 tokens。

**结论**：省 token 靠 `scale` / `region`；省带宽靠 `format=jpeg`。两者互相独立——换 JPEG 不会减少 token。

### 13.4 工具调用开销与提速

框架固定开销约 **8–12 ms/次**（LAN）。减少往返比微调参数更有效：

- 多帧观察用 `Capture-Frames-Tool` 一次，不要循环 `Screenshot-Tool`；
- 组合动作用 `Game-Action-Tool`（`sprint` / `move_forward` 等）；
- 先 `dry_run=true` 预演，避免失败重试；
- 批量文本 `Type-Tool {char_delay_ms:0}`；
- 快速拖拽 `Drag-Tool {delay_ms:30}`；快捷键 `Shortcut-Tool {hold_ms:10}`；滚动 `Scroll-Tool {pre_move_delay_ms:0}`。

### 13.5 边界

`scale` 缩小后文字变糊、像素坐标失准；JPEG 有损会影响小字号识别。需要精确点击时用 `scale=1` + `region`。

# GeForce NOW / 云游戏接入指南（windows-mcp-go v0.5.0-gfn）

面向 AI Agent 与人类操作者的使用手册。本构建基于网上已有的 Go 版 `windows-mcp-go`，补齐了网页串流 / 云游戏所需的输入原语，并新增可通过网络直连的 MCP Streamable HTTP 传输。

> **结论先读**：本构建已在**真实 GeForce NOW 网页版 + 《崩坏：星穹铁道》**上实测通过网页文本输入、鼠标点击排队进入游戏、扫描码 `F` / `Esc` / `W` 按键与相对鼠标视角。但**仅限网页版串流**；GFN 原生客户端 / Raw Input / injected filtering 属于 C 类链路，纯用户态 `SendInput` 仍不可用。先调用 `Chain-Capability-Tool` 判断链路，不要盲目重试。

当前部署：`http://192.168.1.100:8090/mcp`，`/health`，`version 0.5.0-gfn`，`tools 22`，`transport streamable-http`。面向 AI 的完整连接教程见 [AI_MCP_GFN_GUIDE.md](../AI_MCP_GFN_GUIDE.md)。

---

## 1. 安装与接入

### 1.1 产物

```
dist/windows-mcp-gfn.exe       CLI 版：stdio / -selfcheck / 手动调试
dist/windows-mcp-gfn-svc.exe   -H=windowsgui 无控制台窗口版：计划任务常驻
```

单文件，无需 Go / Python 运行时。目标机安装位置 `C:\Program Files\WindowsMCP\windows-mcp-gfn.exe`（由 svc 版复制并改名）。

### 1.2 静态自检（零副作用）

```powershell
.\windows-mcp-gfn.exe -selfcheck
```

只往 `stderr` 打印版本与工具列表，不发送键鼠、不打开窗口、不启动服务。应看到 `tool_count : 22` 与 `shell_tool : disabled (default)`。

### 1.3 两种传输

**方式 A：stdio（本机 MCP 客户端）**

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

**方式 B：Streamable HTTP（推荐，可远程 / 多客户端）**

```powershell
.\windows-mcp-gfn-svc.exe -transport http -host 0.0.0.0 -port 8090 -token <SECRET> -log-file "C:\ProgramData\WindowsMCP\server.log"
```

- `-host 127.0.0.1` 可不传 token；**绑定 `0.0.0.0` 或 Tailscale IP 必须传 `-token`**，否则程序主动拒绝启动。
- 端点 `POST /mcp`、`GET /health`；通知返回 202；支持 `application/json` 与 `text/event-stream`。
- 三处 token 读取：`Authorization: Bearer <token>`、`X-MCP-Token`、`?token=`。
- 安全：非 loopback 时务必配合防火墙白名单（仅放行局域网 / Tailscale 网段）。

### 1.4 让服务落在可见桌面（Session 0 隔离）

SSH 或普通服务启动的进程在 `SessionId=0`，GUI 与 `SendInput` 进不去用户桌面。必须用**交互登录计划任务**把服务放进 `Console Session# 1`：

```powershell
$exe = 'C:\Program Files\WindowsMCP\windows-mcp-gfn.exe'
$argLine = '-transport http -host 0.0.0.0 -port 8090 -token <TOKEN> -log-file "C:\ProgramData\WindowsMCP\server.log"'
$action    = New-ScheduledTaskAction -Execute $exe -Argument $argLine -WorkingDirectory 'C:\Program Files\WindowsMCP'
$principal = New-ScheduledTaskPrincipal -UserId '<WINDOWS_USER>' -LogonType Interactive -RunLevel Highest
$trigger   = New-ScheduledTaskTrigger -AtLogOn -User '<WINDOWS_USER>'
$settings  = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -MultipleInstances IgnoreNew
Register-ScheduledTask -TaskName 'WindowsMCP-GFN' -InputObject (New-ScheduledTask -Action $action -Principal $principal -Trigger $trigger -Settings $settings) -Force
Start-ScheduledTask -TaskName 'WindowsMCP-GFN'
```

`remote_control.py install` / `redeploy` 已封装上述流程（含 SFTP 上传与防火墙规则）。

> **防火墙坑**：Windows Defender 可能在服务首次启动时自动生成 Inbound **Block** 规则，Block 优先级高于 Allow，会导致连接超时。若 `/health` 不通，检查并删除自动 Block 规则，补程序级 Allow。

### 1.5 从源码重建

```powershell
go mod download
go build -trimpath -ldflags "-s -w" -o dist\windows-mcp-gfn.exe .\cmd\windows-mcp
go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist\windows-mcp-gfn-svc.exe .\cmd\windows-mcp
go vet .\...
```

不要运行 `go test ./...`：上游测试用例会真实移动鼠标。

---

## 2. 先做链路判断（A / B / C）

调用 `Chain-Capability-Tool`（无参数）：

| 链路 | 场景 | 纯软件可用性 | 应使用的工具 |
|---|---|---|---|
| **A** `A_web_dom` | 普通 Chrome 网页、表单、按钮 | `true` | `Click-Tool` / `Type-Tool` / `Shortcut-Tool` / `Move-Tool` / `Scroll-Tool` |
| **B** `B_web_pointerlock` | 网页串流、GFN 网页版、WebRTC 串流、FPS pointer lock | **`true`（已实测）** | `App-Tool` → `Stream-Attach-Tool` → `Mouse-Move-Path-Tool` / `Pointer-Mode-Tool(mode=trackpad)` → `Game-Key-Tool` |
| **C** `C_native_rawinput` | 原生客户端、读 `WM_INPUT` / `RAWMOUSE` 的游戏 | `false` | 纯软件无法驱动，停止重试 |

B 链路 `verified_on`：`2026-11-15 real GeForce NOW WEB stream + Honkai: Star Rail: F opened the in-game event UI, Esc returned, W + Mouse-Move-Path moved character/camera (29.86% frame geometry change).`

---

## 3. 真实 GFN 标准工作流（已实测）

```
1. Chain-Capability-Tool                 → 确认 B 链路与 caveat
2. App-Tool(launch, args/url)            → 用 Default profile 打开 GFN 登录态页面
3. Type-Tool / Click-Tool                → 搜索游戏、点击「开始游戏」、排队、点击「开始」
4. Capture-Frames-Tool                   → 排队 / 加载 / 过场时一次看多帧（可选）
5. Stream-Attach-Tool                    → 聚焦串流窗口 + trusted click 建立 pointer lock
6. Mouse-Move-Path-Tool / Pointer-Mode-Tool(mode=trackpad)
                                        → 驱动视角（相对位移，不要用 Move-Tool）
7. Game-Key-Tool / Game-Action-Tool      → WASD / F / Esc 等扫描码按键
8. Screenshot-Tool                       → 观察画面反馈，形成闭环
9. Release-All-Tool                      → 收尾，务必执行
```

### 3.1 Chrome profile 注意事项（踩过的坑）

GFN 登录态在**第一个 `Default` profile**（账号含 GFN / NVIDIA / CloudGaming cookie），不是 `Profile 1`。开错 profile 会落到条款页 / `Sign Up | CloudGaming.my` 注册墙。正确调用：

```json
{"mode":"launch",
 "name":"C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe",
 "args":["--profile-directory=Default","--new-window"],
 "url":"https://play.geforcenow.com/"}
```

`App-Tool` 的 `args` 每项作为独立参数直接传给 `CreateProcess`，不经 `cmd.exe`；只给 `url` 不给 `name` 时用默认浏览器打开。

### 3.2 为什么不能用绝对定位

`Move-Tool` / `Pointer-Mode-Tool(mode=teleport)` 底层是 `SetCursorPos`。pointer lock 下光标被钉住，绝对坐标会被屏幕边界 clamp，无法提供 FPS 需要的连续、无限相对位移。必须用 `Mouse-Move-Relative-Tool`（`MOUSEEVENTF_MOVE`，不带 ABSOLUTE）、`Mouse-Move-Path-Tool` 或 `Pointer-Mode-Tool(mode=trackpad)`。

### 3.3 为什么不能用 Type-Tool 打游戏按键

`Type-Tool` 用 `KEYEVENTF_UNICODE`，只产生 `VK_PACKET` + `WM_CHAR`，适合文本框 / 中文 / emoji，游戏引擎读不到。游戏按键必须走 `Game-Key-Tool` 的 `KEYEVENTF_SCANCODE`。这正是 `pyautogui`（虚拟键码）在 GFN 里失效、`PyDirectInput` / 本构建（硬件扫描码）可用的原因。

### 3.4 为什么必须 Release-All

`Game-Key-Tool(action="down")` 与 `holdKey` 类动作会真实按下扫描码。若中途异常、切换目标或退出 pointer lock 而不补 key-up，WASD / Shift 会在游戏里保持逻辑按下状态。`Game-Action-Tool` 在任何步骤失败时会自动调用 `ReleaseAll()`，但主动收尾仍是必须的。

---

## 4. 工具参数速查

### `App-Tool`（launch）

| 参数 | 说明 |
|---|---|
| `mode` | `launch` / `resize` / `switch` |
| `name` | 可执行文件路径或应用名 |
| `args` | 字符串数组，每项独立参数，无 shell 解释 |
| `url` | 有 `name` 时追加为最后一个参数；无 `name` 时用默认浏览器打开 |

### `Stream-Attach-Tool`

| 参数 | 类型 | 默认 | 说明 |
|---|---|---|---|
| `hwnd` | int | `0` | 窗口句柄；`0` = 当前前台窗口 |
| `click_x` / `click_y` | int | `-1` | 点击坐标；`-1` = 窗口中心 |
| `settle_ms` | int | `250` | 点击后等待 pointer lock 建立的时间，0–5000 |

返回 `pointer_lock: requested_by_trusted_click`、`is_real_hid: false`、`backend: sendinput`，以及真实 GFN 网页版验证说明。

### `Game-Key-Tool`

| 参数 | 类型 | 默认 | 说明 |
|---|---|---|---|
| `key` | string | 必填 | `w` / `space` / `shift` / `esc` / `f` / `f1` / `up` … |
| `action` | enum | `tap` | `tap` / `down` / `up` |
| `duration_ms` | int | `0` | `tap` 长按时间（0–60000） |

支持键名：`w/a/s/d`、`q/e/r/f/t/y/u/i/o/p`、`space`、`shift`(lshift/rshift)、`ctrl`(lctrl)、`alt`、`esc`、`enter`、`tab`、`backspace`、`1-0`、`f1-f12`、方向键、`home/end/pageup/pagedown/insert/delete`、`capslock`、`numlock`、`scrolllock`、`` - = [ ] ; ' \ , . / ``。表中未列键回退 `MapVirtualKeyW`。

### `Mouse-Move-Path-Tool`

| 参数 | 默认 | 说明 |
|---|---|---|
| `points` | 必填 | 相对路点 `[[12,0],[10,-3],[8,2]]`，**不是绝对坐标** |
| `duration_ms` | `300` | 整段轨迹时长 |
| `steps` | `30` | 插值步数（1–600） |

内部 smoothstep `eased = t*t*(3-2*t)` 缓动。

### `Pointer-Mode-Tool`（四模式）

| 参数 | 适用模式 | 默认 | 说明 |
|---|---|---|---|
| `mode` | 全部 | `teleport` | `teleport` / `trackpad` / `touch` / `capability` |
| `x` / `y` / `click` / `button` | teleport | — | 绝对坐标、是否点击、按键 |
| `dx` / `dy` | trackpad | — | 相对位移（可为负） |
| `to_x` / `to_y` | trackpad | — | 绝对目标，自动转成相对轨迹并闭环校正落点 |
| `steps` | trackpad / touch | 30 / 24 | 插值步数 2–600 |
| `duration_ms` | trackpad / touch | 400 / 500 | 整段时长 0–60000 |
| `jitter` | trackpad | `0` | 空间抖动 0–20，加法向摆动 + 低频漂移 + 随机步间隔 |
| `easing` | trackpad | `human` | `human` / `smoothstep` / `linear` |
| `points` | touch | — | 绝对坐标 `[[100,200],[300,240]]`，1 点 = tap，多点 = swipe |
| `action` | touch | `tap` | `tap` / `swipe` / `hold` |
| `hold_ms` | touch | 80 | 按压时长 |
| `contact` | touch | 4 | 接触半径 |

**先用 `{"mode":"capability"}` 查本机支持情况**：

```json
{"teleport":{"supported":true},"trackpad":{"supported":true},
 "touch":{"supported":false},"touch_supported":false,
 "touch_probe_error":"InjectTouchInput failed, lasterr=The parameter is incorrect."}
```

`touch` 在这台目标机上**自动降级**为等价鼠标动作（`tap` → 瞬移+左键；`swipe` → 平滑拖拽），返回 `effective_mode` / `fallback=true` / `touch_supported=false`，并明确 `NO WM_POINTER/WM_TOUCH was generated`。`jitter` 只降低行为风控特征，**不保证绕过任何 bot check**。

### `Capture-Frames-Tool`（多帧时间戳拼图）

| 参数 | 默认 | 说明 |
|---|---|---|
| `count` | `6` | 帧数 1–24 |
| `interval_ms` | `250` | 帧间隔 0–60000 |
| `cols` | `3` | 网格列数 1–6 |
| `thumb_width` | `480` | 每格宽度 120–960 |
| `show_timestamp` | `true` | 每格绘制 `#NN HH:MM:SS.mmm +NNNms` |
| `region` | — | 可选 `[x,y,w,h]` 只看局部 |

返回真正 MCP `image/png` 内容块 + JSON 元数据（每帧 `full_time` / `timestamp` / `offset_ms`）。用于排队、加载、过场、视频、动画等**多帧变化**；普通静态画面与普通游戏仍用 `Screenshot-Tool`。可把拼图连同 `frames` 元数据交给本地视觉模型（如 Ollama `llava` / `qwen2-vl`）一次总结；当前实现不依赖 Ollama 运行。

### `Game-Action-Tool`

| 参数 | 默认 | 说明 |
|---|---|---|
| `action` | 必填 | 来自 `Quick-Action-List-Tool` 的 id |
| `duration_ms` | `400` | 长按 / 保持时间 |
| `value` | `60` | 视角转动距离 |
| `repeat` | `1` | 重复次数 1–50 |
| `dry_run` | `false` | `true` 只返回执行计划，不发任何输入 |

### `Screenshot-Tool`（分辨率 / 编码 / token 可调）

| 参数 | 默认 | 说明 |
|---|---|---|
| `region` | 全屏 | `[x,y,w,h]` 裁剪 |
| `scale` | `1.0` | 0.1–1.0，GDI `StretchBlt` + HALFTONE 降采样 |
| `max_width` | — | 宽度上限，自动换算 scale |
| `format` | `png` | `png` / `jpeg` |
| `quality` | `75` | JPEG 质量 1–100 |
| `compression` | `fast` | PNG 压缩级别 `fast` / `default` / `best` |

返回真正图像内容块 + meta（`width` / `height` / `scale` / `format` / `bytes` / `capture_ms` / `encode_ms`）。

**实测（1366×768，LAN）**：

| 配置 | 耗时 | 字节 | Claude token 估算 |
|---|---|---|---|
| 全屏 PNG（旧实现） | 617 ms | 1,017,238 | ≈1,398 |
| 全屏 PNG fast | 388–604 ms | 738,558 | ≈1,398 |
| 全屏 JPEG q75 | 214 ms | 223,842 | ≈1,398 |
| 全屏 JPEG q60 scale=0.5 | **146 ms** | **59,053** | **≈350** |
| region 400×300 JPEG | **54 ms** | 29,752 | ≈160 |

> **关键**：token 只与像素尺寸有关（`≈w×h/750`）。换 JPEG 只省带宽、不省 token；降 `scale` 才省 token，且是平方级（scale 0.5 → token 1/4）。

`Window-Focus-Tool` 参数 `hwnd`（`0` = 前台）。`Release-All-Tool` 无参数。

---

## 5. 18 个一键动作

用 `Quick-Action-List-Tool` 获取实时列表，用 `Game-Action-Tool` 调用。

| id | 说明 | 执行计划 |
|---|---|---|
| `gfn_attach` | 聚焦串流窗口并 trusted click 建立 pointer lock | StreamAttach(center click) + settle |
| `look_left/right/up/down` | 视角四向 | `MouseMovePath([±v,0])` / `([0,±v])` |
| `move_forward/back/left/right` | W/S/A/D 长按 | scancode down → hold → up |
| `jump` | 空格跳跃 | scancode space tap |
| `fire` / `aim` | 左键开火 / 右键开镜 | mouse button down → hold → up |
| `reload` | R 换弹 | scancode r tap |
| `crouch` | Ctrl 蹲下 | scancode ctrl down → hold → up |
| `sprint` | Shift + W 冲刺 | shift down → w down → hold → w up → shift up |
| `interact` | E 交互 | scancode e tap |
| `esc` | Esc 退出 pointer lock / 菜单 | scancode esc tap |
| `release_all` | 释放所有按键和鼠标 | `ReleaseAll()` |

> 崩铁实测键位提示：`W/A/S/D` 移动、`Left Shift` 加速、`F` 交互、`Esc` 菜单、`C` 角色、`T` 编队；**空格不是跳跃**；鼠标右键普攻、鼠标移动切视角。

示例：

```
Game-Action-Tool {"action":"gfn_attach"}
Game-Action-Tool {"action":"look_right","value":45,"duration_ms":250}
Game-Action-Tool {"action":"move_forward","duration_ms":1200}
Pointer-Mode-Tool {"mode":"trackpad","dx":120,"dy":-20,"jitter":3}
Screenshot-Tool  {}
Release-All-Tool {}
```

---

## 6. 故障排查

| 现象 | 排查方向 |
|---|---|
| `/health` 连不上 | 目标机服务是否在 `Console Session# 1`；Defender 是否生成自动 Block 规则；8090 是否放行；token 是否正确 |
| 工具列表里没有输入工具 | 是否误加 `-no-input`；检查 `-selfcheck` |
| 完全没有反应 | 上游 48 字节 `INPUT` 已修复；看 `SendInput sent X of N events` 报错 |
| 截图报 `failed to get DIB bits` | 已用 `CreateDIBSection` 重写，确认部署的是 `0.5.0-gfn` |
| 视角不转 / 一转撞屏边 | 用了 `Move-Tool` 绝对定位，改用相对位移 / `trackpad` |
| WASD 不动但打字可以 | 用了 `Type-Tool`，改用 `Game-Key-Tool` 扫描码 |
| 按键松不开 | 立即 `Release-All-Tool` |
| GFN 落到条款页 / 注册墙 | Chrome 开错 profile，用 `--profile-directory=Default` |
| 普通网页能用、GFN 不能用 | 先 `Chain-Capability-Tool`；若判定 C 类，纯软件无解，不要换 flag 重试 |
| pointer lock 未建立 | 确认窗口在前台；`Stream-Attach-Tool` 的 trusted click 是前提；调大 `settle_ms` |
| `touch` 返回 `fallback=true` | 该主机系统级拒绝 `InjectTouchInput`（2688 组参数实测），已自动降级，属预期行为 |
| 页面识别为自动化 | 本服务不走 CDP / `dispatchEvent`；用 `trackpad` 缓动 + `jitter` 降低行为特征，但不保证绕过 |
| 截图返回一大段文本 | 用 `Screenshot-Tool` / `Capture-Frames-Tool`，不要用上游 `State-Tool` 截断的 base64 |

---

## 7. 诚实边界（务必读完）

1. **真实 GFN 网页版已验证通过**：`F` 打开活动界面、`Esc` 返回、`W` + 相对鼠标造成 `29.86%` 画面几何变化。但结论**仅限网页版串流**，不能外扩到 GFN 原生客户端。
2. **仍然是注入输入**：`backend = sendinput_user_mode`，`is_real_hid = false`，带 `LLKHF_INJECTED` / `LLMHF_INJECTED`。会过滤合成输入的软件、读取 Raw Input 的原生客户端、反作弊系统都可能丢弃或标记它。
3. **C 类需要的不是更多 flag**，而是内核虚拟 HID 驱动 + 有效签名（VHF / KMDF、attestation signing、已签名的 Parsec `parsecvusba`），或物理 USB HID 设备。超出「全部软件」范围。
4. **提权不改变性质**：管理员权限可绕过 UIPI 控制高完整性进程，但不会清除 injected 标记、不会让 `SendInput` 进入 HID 设备栈。
5. **触控注入在这台目标机系统级不可用**：`touch` 自动降级为等价鼠标动作并明确标注；换支持 `InjectTouchInput` 的 Windows 主机时保留完整真实触控实现。
6. **jitter 只降低行为特征**，不承诺绕过任何人机验证 / bot check；在受反作弊保护的游戏中使用注入输入存在封号风险，本项目不鼓励也不承诺规避检测。
7. `Ctrl + K` 是 GFN 官方**文字输入**通道，不是游戏控制通道；`SendInput` 是 OS 层注入，不是物理真实 HID。

---

## 8. 相关文档

- `AI_MCP_GFN_GUIDE.md` — **面向 AI 的连接方式 / 工具地图 / 完整教程（最终交付）**
- `PATCH_NOTES.md` — 逐项代码改动、编译修复、验证结果
- `README_zh-CN.md` — 项目总览与快速开始
- 原 Python 项目的 `AGENT_GUIDE.md` / `DRIVERS.md` — A/B/C 链路与真 HID 边界的更完整说明

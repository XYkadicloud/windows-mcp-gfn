# windows-mcp-gfn

**A Go MCP server that controls a Windows desktop, with a verified input path
for browser-based cloud game streaming (GeForce NOW web).**

Version `0.6.2-gfn` - MCP Streamable HTTP - 33 tools - single executable, no
runtime dependencies. Based on the existing open-source Go project
`ilibx/windows-mcp-go` (a fork of `itsharex/windows-mcp-go`), not a from-scratch
rewrite.

| Item | Value |
|---|---|
| Version | `0.6.2-gfn` |
| Protocol | MCP Streamable HTTP, `protocolVersion: 2025-06-18` |
| Endpoint | `POST /mcp`, `GET /health` |
| Tools | 33 (incl. 5 ordinary-desktop tools; shell disabled by default) |
| Runtime | None. One `.exe`; no Go, Python, or .NET required on the target |
| License | MIT |

> **Verified result (2026-11-15):** on the real **GeForce NOW web client +
> Honkai: Star Rail**, web text input, mouse clicks through the queue, scancode
> `F` (opened the in-game event UI), `Esc` (returned), and `W` hold +
> relative-mouse camera movement all reached the remote game. Before/after
> frame comparison showed a **29.86%** geometric change. This validates the
> **browser pointer-lock streaming** path only - see [Boundaries](#boundaries).

---

## Why this fork exists

The upstream Go build had three defects that made it look alive but unable to
control anything:

1. `INPUT` was declared as 48 bytes; on x64 Win32 it is **40**. Passing the
   wrong `cbSize` makes `SendInput` silently fail - all keyboard/mouse injection
   was a no-op.
2. Only `KEYEVENTF_UNICODE` typing existed (`VK_PACKET` + `WM_CHAR`), which
   game engines do not read, and only `SetCursorPos` absolute positioning,
   which is clamped under pointer lock.
3. No network transport, so an AI could not connect to it directly.

This build fixes all three, adds hardware scancode keys, continuous relative
mouse movement, a smoothstep path tool, an HTTP transport, three pointer modes,
and a multi-frame timestamp contact sheet. Full root-cause detail is in
[PATCH_NOTES.md](PATCH_NOTES.md).

---

## Quick start

```powershell
# 1. Zero-side-effect self check (no input, no window, no service)
.\dist\windows-mcp-gfn.exe -selfcheck

# 2. Run as a network service (non-loopback REQUIRES a token)
.\dist\windows-mcp-gfn-svc.exe -transport http -host 0.0.0.0 -port 8090 `
    -token <SECRET> -log-file "C:\ProgramData\WindowsMCP\server.log"

# 3. Verify from the control machine
python tools\launch_mcp.py
```

On the **target** Windows machine the service must run in the user's visible
session (`Console Session# 1`). SSH and SYSTEM launches land in `SessionId=0`,
where GUI and `SendInput` cannot reach the desktop. Use an interactive logon
scheduled task - see [deploy/install_service.ps1](deploy/install_service.ps1).

For Claude Desktop / other MCP clients that only support `stdio`, see
[GFN_GUIDE.md](GFN_GUIDE.md#1-安装与接入).

---

## What is new in 0.6.2

Ordinary desktop control is now a first-class path, not just a side effect of
the game input layer:

- `Clipboard-Tool(get|set)`: direct Win32 CF_UNICODETEXT read/write, no
  PowerShell and no window. Combined with `Shortcut-Tool(ctrl+v)`, long text
  and CJK input are much faster than character-by-character injection.
- `File-Tool(read|list)`: read-only UTF-8 text / directory listing. Refuses
  credential-like names (`.key`, `.pem`, `.env`, `deploy_token.txt`,
  `config.yaml`, `AppData`, `.ssh`, ...) and binary files.
- `Window-List-Tool`: visible top-level windows with title, class, PID and
  rectangle, with an optional filter.
- `Find-Element-Tool`: searches the foreground window's Win32 HWND tree by
  name/class and returns the center screen coordinate plus a ready-to-copy
  `Click-Tool` payload. Web page contents are not exposed here.
- `Form-Fill-Tool`: one call for "click field -> type/paste -> Enter";
  `method=auto` switches to clipboard paste for text longer than 40 chars.
- `App-Tool(mode=switch)` now reports the actually focused window after the
  switch, so an AI can confirm it did not click a background window.
- `tools/console.html` gained a "普通操控" page for all of the above.
- Validation hardening: blank `Find-Element-Tool.text` and malformed
  `Form-Fill-Tool.loc` are now rejected before any input event is sent.
- `go vet ./...` and `go test -short ./...` are clean; static self-check
  reports 33 tools.

## What is new in 0.6.0

- `Screenshot-Tool` meta now carries `image_to_screen` (explicit image-pixel -> screen-coordinate mapping), the Windows cursor position, a session hint and low-information crop warnings. `preset=sharp|balanced|fast|token` removes parameter guesswork; `mark_cursor=true` draws a crosshair on the Windows cursor.
- `Session-Mode-Tool(mode=ui|game)` releases held keys and focuses the browser omnibox with Ctrl+L before Esc, so exiting pointer lock does not also close an in-game menu. The browser's real lock flag is not exposed to Win32, so results are labelled as hints.
- `Wait-Change-Tool` waits for a pixel-region or window-title change; `Click-Tool(verify=true)` reports whether the clicked area actually changed.
- `Template-Match-Tool` performs local normalized-cross-correlation template matching and returns marked-up images - a dependency-free substitute for fixed-icon / button recognition (no OCR, no network).
- `Settings-Tool` (get/set/reset, JSON persisted next to the executable) plus a single-file Material-style web console at `tools/console.html` for visual control.
- Friendly argument errors: `Type-Tool.loc` is now optional (defaults to the current cursor), Click/Type missing-argument messages include copyable examples.
- `OCR-Tool`: offline Windows.Media.Ocr (`zh-Hans-CN` / `en-US`) on the target host; returns a real image block with colored word boxes + index labels AND a JSON text block with every word's screen coordinates. Needs `ocr.ps1` next to the exe. Verified on the target machine (full screen: 330 word boxes in 12.2 s).

## Repository layout

```
cmd/windows-mcp/        main.go - 33 tool registration, HTTP transport, token gate
internal/desktop/       Win32 input, screenshot (CreateDIBSection), 3 pointer modes,
                        multi-frame sheet, game/scancode primitives, window tree UIA
internal/mcp/           JSON-RPC / Streamable HTTP server, image content blocks
internal/tools/         33 MCP tool definitions
internal/uiautomation/  Win32 HWND-tree backend (replaced broken COM/IDispatch)
dist/                   windows-mcp-gfn.exe (CLI) + windows-mcp-gfn-svc.exe (no console)
tools/                  parameterized MCP client, config template, launcher
deploy/                 generic interactive-session install template
docs/upstream/          legacy upstream docs (stale, provenance only)
*.md                    authoritative documentation (see below)
```

## Documentation

| File | Purpose |
|---|---|
| [README.md](README.md) | This file - repository overview |
| [README_zh-CN.md](README_zh-CN.md) | Chinese project overview and quick start |
| [GFN_GUIDE.md](GFN_GUIDE.md) | Cloud gaming / GFN workflow, tool parameters, 18 actions, troubleshooting |
| [AI_MCP_GFN_GUIDE.md](AI_MCP_GFN_GUIDE.md) | **AI-facing**: how to connect, tool map, decision tree, copy-paste system prompt |
| [PATCH_NOTES.md](PATCH_NOTES.md) | Every code change, root cause, verification result, known limits |
| [SECURITY.md](SECURITY.md) | Credential handling and honest capability boundaries |
| [PUSH_TO_GITHUB.md](PUSH_TO_GITHUB.md) | How to publish this repo to GitHub |

---

## Credentials

**This repository contains no credentials.** Specifically it does not contain:
the HTTP Bearer token (`deploy_token.txt`), SSH private keys, `config.yaml`,
`mcp_config.json`, or any screenshots. The `.gitignore` enforces this.

Endpoints and tokens are supplied at runtime via environment variables
(`MCP_HOST`, `MCP_PORT`, `MCP_TOKEN` / `MCP_TOKEN_FILE`) or a local
`mcp_config.json` copied from `tools/mcp_config.example.json`. See
[tools/README.md](tools/README.md).

The service refuses to bind a non-loopback address without `-token`. Combine it
with a firewall allow-list and prefer Tailscale over exposing port 8090.

---

## Performance and token budget

`Screenshot-Tool` exposes `region` / `scale` / `max_width` / `format` / `quality` / `compression`. Measured on a 1366x768 host over LAN:

| Capture | Latency | Bytes | Claude tokens (approx) |
|---|---|---|---|
| Full PNG (previous build) | 617 ms | 1,017,238 | ~1,398 |
| Full PNG, fast compression | 388-604 ms | 738,558 | ~1,398 |
| Full JPEG q75 | 214 ms | 223,842 | ~1,398 |
| Full JPEG q60, scale 0.5 | 146 ms | 59,053 | ~350 |
| region 400x300 JPEG | 54 ms | 29,752 | ~160 |

Vision tokens scale with **pixel count** (`~w*h/750`), not with bytes. Switching to JPEG cuts bandwidth only; downscaling cuts both, quadratically. Input tools also accept `char_delay_ms` / `delay_ms` / `hold_ms` / `pre_move_delay_ms` to trim fixed waits. The per-call framework floor is about 8-12 ms on LAN, so batching via `Capture-Frames-Tool` / `Game-Action-Tool` matters as much as per-call tuning.

## Boundaries

1. **Browser streaming only.** The GFN native client / Raw Input /
   `WM_INPUT` / `RAWMOUSE` path is **not** solvable in pure user mode.
2. **All input is user-mode `SendInput`**, carrying `LLKHF_INJECTED` /
   `LLMHF_INJECTED`. `is_real_hid = false`; no `RAWMOUSE` packets are produced.
   A real HID path requires a signed kernel virtual-HID driver or a physical
   USB HID device.
3. **Touch injection is machine-dependent.** `InjectTouchInput` is rejected at
   system level on the test host (2688 parameter combinations failed across
   Session 0 and Session 1). `Pointer-Mode-Tool(mode=touch)` therefore falls
   back to an equivalent mouse action and reports `touch_supported=false`. It
   never pretends to have delivered `WM_POINTER` / `WM_TOUCH`.
4. **`jitter` only reduces behavioural signatures.** It does not bypass bot
   checks, CAPTCHAs, or anti-cheat. Using injected input in protected games
   carries a ban risk; this project neither enables nor promises evasion.
5. **Elevation does not change any of the above.** Administrator rights bypass
   UIPI but do not clear injected flags.

---

## Build

```powershell
git clone --depth 1 https://github.com/XYkadicloud/windows-mcp-gfn.git
cd windows-mcp-gfn
go vet .\...
go build -trimpath -ldflags "-s -w" -o dist\windows-mcp-gfn.exe .\cmd\windows-mcp
go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist\windows-mcp-gfn-svc.exe .\cmd\windows-mcp
```

Toolchain used: `go1.27.3 windows/amd64`. Only dependency:
`golang.org/x/sys v0.16.0`.

**Do not run `go test ./...`** - upstream tests such as `TestMoveMouse` move the
real cursor.

---

## Credits

- Original Python concept: [CursorTouch/Windows-MCP](https://github.com/CursorTouch/Windows-MCP)
- Go upstream: [itsharex/windows-mcp-go](https://github.com/itsharex/windows-mcp-go),
  via fork [ilibx/windows-mcp-go](https://github.com/ilibx/windows-mcp-go)
- [Model Context Protocol](https://modelcontextprotocol.io/)

MIT license. See [LICENSE](LICENSE).

package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/difyz9/windows-mcp-go/internal/desktop"
	"github.com/difyz9/windows-mcp-go/internal/mcp"
	"github.com/difyz9/windows-mcp-go/internal/tools"
)

const version = "0.6.2-gfn"

func main() {
	transport := flag.String("transport", "stdio",
		"Transport: stdio | http (aliases: streamable-http, sse)")
	host := flag.String("host", "127.0.0.1",
		"HTTP bind address; 127.0.0.1 (default), or 0.0.0.0 / Tailscale IP for remote access (requires -token)")
	port := flag.Int("port", 8090, "HTTP listen port")
	token := flag.String("token", "",
		"Bearer token for HTTP transport; REQUIRED when -host is not loopback")
	logFile := flag.String("log-file", "",
		"Append diagnostics to this file too (useful when launched by Task Scheduler with no console)")
	showVersion := flag.Bool("version", false, "Show version")
	selfcheck := flag.Bool("selfcheck", false, "Static self-check: list tools/config, send NOTHING, open NO window")
	noInput := flag.Bool("no-input", false, "Disable all input tools (read-only mode)")
	enableShell := flag.Bool("enable-shell", false, "Enable Powershell-Tool (arbitrary command execution; OFF by default)")
	ocrScript := flag.String("ocr-script", "", "Path to ocr.ps1 helper (default: ocr.ps1 next to the executable)")
	flag.Parse()

	// stdout 在 stdio 模式下是 MCP 协议通道。默认日志走 stderr；若指定
	// log-file 则只写文件（无控制台窗口的 GUI 子系统构建里 stderr 无效，
	// 用 MultiWriter 会因 stderr 写入失败而漏掉文件日志）。
	log.SetOutput(os.Stderr)
	if *logFile != "" {
		if f, err := os.OpenFile(*logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644); err == nil {
			log.SetOutput(f)
			defer f.Close()
		} else {
			log.Printf("WARNING: cannot open log file %q: %v", *logFile, err)
		}
	}

	if *showVersion {
		fmt.Printf("Windows MCP Go (GFN patch) v%s\n", version)
		return
	}

	server := mcp.NewServer()
	service := desktop.NewService()

	// Tier 1: 只读感知，始终注册。
	base := []mcp.Tool{
		tools.StateTool(service),
		tools.ScreenshotTool(service),
		tools.QuickActionListTool(service),
		tools.ChainCapabilityTool(service),
		tools.WindowFocusTool(service),
		tools.AppTool(service),
		tools.ScrapeTool(service),
		tools.WaitTool(service),
		tools.WaitChangeTool(service),
		tools.OCRTool(service, *ocrScript),
		tools.WindowListTool(service),
		tools.FindElementTool(service),
		tools.ClipboardTool(service),
		tools.FileTool(),
		tools.FormFillTool(service),
		tools.CaptureFramesTool(service),
		tools.TemplateMatchTool(service),
		tools.SettingsTool(service),
		tools.StatusTool(service),
		tools.SessionModeTool(service),
	}

	// Tier 2: 输入工具，默认开启（否则无法控制游戏），可用 -no-input 整体关闭。
	if !*noInput {
		base = append(base,
			tools.ClickTool(service),
			tools.TypeTool(service),
			tools.MoveTool(service),
			tools.ScrollTool(service),
			tools.DragTool(service),
			tools.ShortcutTool(service),
			// 游戏 / 云游戏输入链路（KEYEVENTF_SCANCODE + 相对鼠标 + pointer lock）
			tools.GameKeyTool(service),
			tools.MouseMoveRelativeTool(service),
			tools.MouseMovePathTool(service),
			tools.StreamAttachTool(service),
			tools.ReleaseAllTool(service),
			tools.GameActionTool(service),
			// 三种指针模式（瞬移 / 触控板平滑滑动+抖动 / Windows 触控注入）
			tools.PointerModeTool(service),
		)
	}

	// Tier 3: 任意命令执行。原企划硬性禁止，默认关闭，需显式 -enable-shell。
	if *enableShell {
		base = append(base, tools.PowershellTool(service))
	}

	for _, t := range base {
		server.RegisterTool(t.Name, t)
	}

	if *selfcheck {
		printSelfcheck(server, *noInput, *enableShell)
		return
	}

	addr := fmt.Sprintf("%s:%d", *host, *port)
	log.Printf("Starting windows-mcp-go-gfn v%s transport=%s addr=%s tools=%d input=%v shell=%v",
		version, *transport, addr, len(base), !*noInput, *enableShell)

	switch strings.ToLower(*transport) {
	case "stdio":
		if err := server.RunStdio(); err != nil {
			log.Fatalf("Server error: %v", err)
		}
	case "http", "streamable-http", "sse":
		if !isLoopback(*host) && *token == "" {
			log.Fatalf("REFUSING to bind %s without -token: the service can move the mouse and type on the desktop. "+
				"Use -host 127.0.0.1 (SSH tunnel) or pass -token <secret>.", addr)
		}
		if err := server.RunHTTP(addr, *token); err != nil {
			log.Fatalf("HTTP server error: %v", err)
		}
	default:
		log.Fatalf("Unsupported transport: %s (use stdio or http)", *transport)
	}
}

func isLoopback(host string) bool {
	switch strings.ToLower(strings.TrimSpace(host)) {
	case "", "127.0.0.1", "localhost", "::1", "[::1]":
		return true
	}
	return false
}

// printSelfcheck 只打印静态信息：不启动服务、不发送键鼠、不打开窗口。
func printSelfcheck(server *mcp.Server, noInput, enableShell bool) {
	fmt.Fprintln(os.Stderr, "=== windows-mcp-go-gfn static selfcheck (NO input sent, NO window opened) ===")
	fmt.Fprintf(os.Stderr, "version      : %s\n", version)
	fmt.Fprintf(os.Stderr, "transports   : stdio | http (MCP Streamable HTTP, POST /mcp)\n")
	fmt.Fprintf(os.Stderr, "input_tools  : %s\n", boolLabel(!noInput, "enabled", "disabled (-no-input)"))
	fmt.Fprintf(os.Stderr, "shell_tool   : %s\n", boolLabel(enableShell, "enabled", "disabled (default)"))
	fmt.Fprintf(os.Stderr, "tool_count   : %d\n", len(server.ListToolNames()))
	for _, n := range server.ListToolNames() {
		fmt.Fprintf(os.Stderr, "  - %s\n", n)
	}
	fmt.Fprintln(os.Stderr, "=== selfcheck OK: no keyboard/mouse event was sent ===")
}

func boolLabel(v bool, whenTrue, whenFalse string) string {
	if v {
		return whenTrue
	}
	return whenFalse
}

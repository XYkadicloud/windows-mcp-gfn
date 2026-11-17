package mcp

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// Server 代表 MCP 服务器
type Server struct {
	name         string
	version      string
	instructions string
	tools        map[string]Tool
	// mu 串行化工具调用：HTTP 传输下多个客户端可能并发请求，而桌面输入状态
	// （held keys、前台窗口、pointer lock）是有状态的，必须顺序执行。
	mu sync.Mutex
}

// Tool 代表一个 MCP 工具
type Tool struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"inputSchema"`
	Handler     ToolHandler
}

// ToolHandler 是工具的处理函数类型
type ToolHandler func(params map[string]interface{}) (interface{}, error)

// NewServer 创建新的 MCP 服务器
func NewServer() *Server {
	return &Server{
		name:    "windows-mcp-go-gfn",
		version: "0.6.2-gfn",
		instructions: "Windows 桌面自动化 MCP 服务（Go 改进版）。输入分三条链路：" +
			"A 普通浏览器网页 → 直接用 Click/Type/Shortcut；" +
			"B 网页串流/云游戏(pointer lock) → 先 Stream-Attach-Tool 建立 pointer lock，" +
			"再用 Mouse-Move-Relative-Tool / Mouse-Move-Path-Tool 发连续相对位移、" +
			"Game-Key-Tool 发扫描码 down/up 做 WASD 长按，或用 Game-Action-Tool 一键调用常用组合；" +
			"该链路已在真实 GeForce NOW 网页版 + 崩坏：星穹铁道实测通过；" +
			"C 原生客户端读 Raw Input → 纯用户态 SendInput 无法驱动，先用 Chain-Capability-Tool 确认。" +
			"所有输入都是 injected 用户态输入（LLKHF_INJECTED），不是真实 HID 设备。" +
			"指针三种模式统一用 Pointer-Mode-Tool：teleport 瞬移 / trackpad 平滑滑动(可加 jitter 抖动) / touch 触控注入；" +
			"先用 mode=capability 查本机支持情况，touch 在不支持触控注入的 Windows 上会自动降级为等价鼠标动作并返回 touch_supported=false。" +
			"观察视频、动画、过场等多帧变化用 Capture-Frames-Tool（带时间帧戳的拼图），普通静态画面与游戏仍用 Screenshot-Tool。" +
			"Screenshot-Tool 支持 region 裁剪、scale 降采样(0.1-1.0)、max_width 宽度上限、format=png|jpeg、quality(JPEG 1-100)、compression(png fast/default/best)；" +
			"低带宽或高频观察用 format=jpeg + scale=0.5（显著更小更快），需要像素级 UI 定位时用 PNG + scale=1；" +
			"返回值 meta 含 width/height/bytes/capture_ms/encode_ms，可据此决定是否继续降采样。" +
			"0.6.0 新增：meta 带 image_to_screen（图片像素→真实屏幕坐标的换算，别再手乘 1.333）、cursor 光标坐标、session 提示、preset(sharp|balanced|fast|token) 和 mark_cursor 十字标记；" +
			"Session-Mode-Tool(mode=ui|game) 用 Ctrl+L 让浏览器自己释放 pointer lock，避免一次 Esc 连游戏菜单一起关掉（需在真实游戏上目视确认一次）；" +
			"Wait-Change-Tool 等画面/标题变化；Click-Tool(verify=true) 回报点击后画面是否真的变了；" +
			"Template-Match-Tool 用模板匹配识别固定图标/按钮并画框标注（无 OCR、无联网依赖）；" +
			"Settings-Tool + 图形面板共用同一份持久化设置；Status-Tool 一次返回完整状态。" +
			"0.6.1 新增 OCR-Tool：调用目标机 Windows.Media.Ocr 离线识别，返回标注截图 + 每个词的真实屏幕坐标 JSON；" +
			"识别小字时先用 region 紧贴文字裁剪。需要 ocr.ps1 放在 exe 同目录或用 -ocr-script 指定。" +
			"0.6.2 聚焦普通桌面操控：Clipboard-Tool 读写纯文本（配合 ctrl+c/ctrl+v）、File-Tool 只读文本/目录（拒绝凭证与二进制）、" +
			"Window-List-Tool 列出窗口标题/矩形、Find-Element-Tool 按名称找控件并返回中心坐标、Form-Fill-Tool 一次完成点击+输入+回车（长文本走剪贴板粘贴）；" +
			"App-Tool(switch) 现在回报切换后真实聚焦窗口的标题与矩形。" +
			"State-Tool 的交互元素列表、App-Tool(switch)、Scrape-Tool 改用 Win32 窗口树后端，不依赖 COM/UI Automation，普通桌面自动化正常可用；" +
			"浏览器网页 DOM 文本仍需用 Screenshot-Tool / Capture-Frames-Tool 观察。" +
			"中断、切换目标或结束时务必调用 Release-All-Tool 释放按键。",
		tools: make(map[string]Tool),
	}
}

// RegisterTool 注册一个工具
func (s *Server) RegisterTool(name string, tool Tool) {
	tool.Name = name
	s.tools[name] = tool
	log.Printf("Registered tool: %s", name)
}

// ListToolNames 返回已注册工具名（供 --selfcheck 使用，不发任何输入）。
func (s *Server) ListToolNames() []string {
	names := make([]string, 0, len(s.tools))
	for n := range s.tools {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// 日志输出由 cmd/windows-mcp/main.go 统一配置（默认 stderr，可同时写文件）。
// 这里不再调用 log.SetOutput，以免覆盖 main 配置的 log-file。
// 关键约束：stdout 永远只能承载 MCP 协议数据。

// RunStdio 使用 stdio 传输运行服务器。
func (s *Server) RunStdio() error {
	log.Println("MCP server running on stdio")

	decoder := json.NewDecoder(os.Stdin)
	encoder := json.NewEncoder(os.Stdout)

	for {
		var request MCPRequest
		if err := decoder.Decode(&request); err != nil {
			if err == io.EOF {
				return nil
			}
			log.Printf("Error decoding request: %v", err)
			continue
		}

		s.mu.Lock()
		response := s.handleRequest(&request)
		s.mu.Unlock()
		if response == nil { // JSON-RPC 通知：绝不能回响应
			continue
		}
		if err := encoder.Encode(response); err != nil {
			log.Printf("Error encoding response: %v", err)
		}
	}
}

// RunSSE 兼容旧入口，委托给 RunHTTP（无 token）。
func (s *Server) RunSSE(addr string) error {
	return s.RunHTTP(addr, "")
}

// RunHTTP 用 MCP Streamable HTTP 传输运行服务器。
//
// 无状态单端点 /mcp：
//   - POST 发 JSON-RPC（单条或批量），按 Accept 返回 application/json 或 SSE
//   - 通知（notifications/* 或无 id）返回 202 Accepted，绝不带响应体
//   - GET 返回 405（本服务不主动推送，MCP 规范允许）
//   - DELETE 返回 204
//   - /health 返回服务状态，便于安装验证
//
// token 非空时要求 Authorization: Bearer <token>、X-MCP-Token 或 ?token=。
func (s *Server) RunHTTP(addr, token string) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", s.mcpEndpoint(token))
	mux.HandleFunc("/health", s.healthEndpoint)

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		// 不设 WriteTimeout：Game-Key-Tool 长按、Mouse-Move-Path 轨迹可能超时。
	}
	log.Printf("MCP streamable-http listening on http://%s/mcp (token_protected=%v, tools=%d)",
		addr, token != "", len(s.tools))
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func (s *Server) healthEndpoint(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"ok":              true,
		"name":            s.name,
		"version":         s.version,
		"tools":           len(s.tools),
		"transport":       "streamable-http",
		"protocolVersion": "2025-06-18",
		"endpoint":        "/mcp",
		"note":            "POST /mcp with JSON-RPC; notifications get 202.",
	})
}

func (s *Server) mcpEndpoint(token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "POST, GET, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers",
			"Content-Type, Authorization, X-MCP-Token, Mcp-Session-Id, MCP-Protocol-Version, Accept")
		w.Header().Set("Access-Control-Expose-Headers", "Mcp-Session-Id")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if !httpAuthorized(r, token) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="windows-mcp-go-gfn"`)
			http.Error(w, "unauthorized: provide Authorization: Bearer <token>", http.StatusUnauthorized)
			return
		}

		switch r.Method {
		case http.MethodPost:
			s.handleHTTPPost(w, r)
		case http.MethodGet:
			w.Header().Set("Allow", "POST, DELETE")
			http.Error(w, "server-initiated SSE stream not supported (stateless server)", http.StatusMethodNotAllowed)
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			w.Header().Set("Allow", "POST, GET, DELETE, OPTIONS")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

func httpAuthorized(r *http.Request, token string) bool {
	if token == "" {
		return true
	}
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:]) == token
	}
	if r.Header.Get("X-MCP-Token") == token {
		return true
	}
	if r.URL.Query().Get("token") == token {
		return true
	}
	return false
}

func (s *Server) handleHTTPPost(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 16<<20))
	if err != nil {
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	var reqs []MCPRequest
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal(body, &reqs); err != nil {
			writeRPCError(w, nil, -32700, "Parse error: "+err.Error())
			return
		}
	} else {
		var req MCPRequest
		if err := json.Unmarshal(body, &req); err != nil {
			writeRPCError(w, nil, -32700, "Parse error: "+err.Error())
			return
		}
		reqs = []MCPRequest{req}
	}

	s.mu.Lock()
	responses := make([]*MCPResponse, 0, len(reqs))
	for i := range reqs {
		if resp := s.handleRequest(&reqs[i]); resp != nil {
			responses = append(responses, resp)
		}
	}
	s.mu.Unlock()

	if len(responses) == 0 {
		// 纯通知：MCP over HTTP 规定 202 Accepted，且不能有响应体。
		w.WriteHeader(http.StatusAccepted)
		return
	}

	accept := r.Header.Get("Accept")
	if !strings.Contains(accept, "application/json") && strings.Contains(accept, "text/event-stream") {
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache, no-transform")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		for _, resp := range responses {
			b, _ := json.Marshal(resp)
			_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", b)
			if flusher != nil {
				flusher.Flush()
			}
		}
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if len(reqs) == 1 && len(responses) == 1 {
		_ = json.NewEncoder(w).Encode(responses[0])
		return
	}
	_ = json.NewEncoder(w).Encode(responses)
}

func okLabel(ok bool) string {
	if ok {
		return "ok"
	}
	return "error"
}

func writeRPCError(w http.ResponseWriter, id interface{}, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(&MCPResponse{
		Jsonrpc: "2.0",
		ID:      id,
		Error:   &MCPError{Code: code, Message: msg},
	})
}

// handleRequest 处理 MCP 请求
func (s *Server) handleRequest(request *MCPRequest) *MCPResponse {
	// JSON-RPC 通知（notifications/* 或没有 id）不能回响应，否则客户端会
	// 把这条响应当成下一条请求的回复，协议流就此错位。
	if strings.HasPrefix(request.Method, "notifications/") || request.ID == nil {
		return nil
	}

	switch request.Method {
	case "initialize":
		return s.handleInitialize(request)
	case "ping":
		return &MCPResponse{Jsonrpc: "2.0", ID: request.ID, Result: map[string]interface{}{}}
	case "tools/list":
		return s.handleListTools(request)
	case "tools/call":
		return s.handleCallTool(request)
	case "resources/list":
		return emptyResult(request, "resources", []interface{}{})
	case "resources/templates/list":
		return emptyResult(request, "resourceTemplates", []interface{}{})
	case "prompts/list":
		return emptyResult(request, "prompts", []interface{}{})
	case "logging/setLevel":
		return &MCPResponse{Jsonrpc: "2.0", ID: request.ID, Result: map[string]interface{}{}}
	default:
		return &MCPResponse{
			Jsonrpc: "2.0",
			ID:      request.ID,
			Error: &MCPError{
				Code:    -32601,
				Message: fmt.Sprintf("Method not found: %s", request.Method),
			},
		}
	}
}

func emptyResult(request *MCPRequest, key string, value interface{}) *MCPResponse {
	return &MCPResponse{
		Jsonrpc: "2.0",
		ID:      request.ID,
		Result:  map[string]interface{}{key: value},
	}
}

// handleInitialize 处理初始化请求：回显客户端请求的协议版本最稳妥。
func (s *Server) handleInitialize(request *MCPRequest) *MCPResponse {
	proto := "2025-06-18"
	if p, ok := request.Params.(map[string]interface{}); ok {
		if v, ok := p["protocolVersion"].(string); ok && v != "" {
			proto = v
		}
	}
	return &MCPResponse{
		Jsonrpc: "2.0",
		ID:      request.ID,
		Result: map[string]interface{}{
			"protocolVersion": proto,
			"serverInfo": map[string]string{
				"name":    s.name,
				"version": s.version,
			},
			"capabilities": map[string]interface{}{
				"tools":   map[string]interface{}{},
				"logging": map[string]interface{}{},
			},
			"instructions": s.instructions,
		},
	}
}

// handleListTools 处理工具列表请求（按名字排序，保证输出稳定）
func (s *Server) handleListTools(request *MCPRequest) *MCPResponse {
	names := s.ListToolNames()
	tools := make([]map[string]interface{}, 0, len(names))
	for _, n := range names {
		tool := s.tools[n]
		tools = append(tools, map[string]interface{}{
			"name":        tool.Name,
			"description": tool.Description,
			"inputSchema": tool.InputSchema,
		})
	}

	return &MCPResponse{
		Jsonrpc: "2.0",
		ID:      request.ID,
		Result: map[string]interface{}{
			"tools": tools,
		},
	}
}

// handleCallTool 处理工具调用请求
func (s *Server) handleCallTool(request *MCPRequest) *MCPResponse {
	started := time.Now()
	params, ok := request.Params.(map[string]interface{})
	if !ok {
		return &MCPResponse{
			Jsonrpc: "2.0",
			ID:      request.ID,
			Error:   &MCPError{Code: -32602, Message: "Invalid params"},
		}
	}

	toolName, ok := params["name"].(string)
	if !ok {
		return &MCPResponse{
			Jsonrpc: "2.0",
			ID:      request.ID,
			Error:   &MCPError{Code: -32602, Message: "Tool name is required"},
		}
	}

	tool, exists := s.tools[toolName]
	if !exists {
		return &MCPResponse{
			Jsonrpc: "2.0",
			ID:      request.ID,
			Error:   &MCPError{Code: -32602, Message: fmt.Sprintf("Tool not found: %s", toolName)},
		}
	}

	toolParams, _ := params["arguments"].(map[string]interface{})
	result, err := tool.Handler(toolParams)
	// 操作日志：只记工具名、耗时、成败，不记参数（参数里可能有密码/令牌/隐私文字）。
	log.Printf("tool_call name=%s duration_ms=%d result=%s", toolName,
		time.Since(started).Milliseconds(), okLabel(err == nil))
	if err != nil {
		return &MCPResponse{
			Jsonrpc: "2.0",
			ID:      request.ID,
			Error:   &MCPError{Code: -32603, Message: err.Error()},
		}
	}

	// 工具可以返回：string / Content / []Content / 任意值 / nil。
	// 截图类工具靠 []Content 返回真正的 image 块，而不是把 base64 当文本塞回去。
	var contents []Content
	switch v := result.(type) {
	case nil:
		contents = []Content{TextContent("")}
	case []Content:
		contents = v
	case Content:
		contents = []Content{v}
	case string:
		contents = []Content{TextContent(v)}
	default:
		contents = []Content{TextContent(fmt.Sprint(v))}
	}

	return &MCPResponse{
		Jsonrpc: "2.0",
		ID:      request.ID,
		Result:  map[string]interface{}{"content": contents},
	}
}

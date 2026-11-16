package mcp

// MCPRequest 代表一个 MCP 请求
type MCPRequest struct {
	Jsonrpc string      `json:"jsonrpc"`
	ID      interface{} `json:"id"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params,omitempty"`
}

// MCPResponse 代表一个 MCP 响应
type MCPResponse struct {
	Jsonrpc string      `json:"jsonrpc"`
	ID      interface{} `json:"id"`
	Result  interface{} `json:"result,omitempty"`
	Error   *MCPError   `json:"error,omitempty"`
}

// MCPError 代表一个 MCP 错误
type MCPError struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// Content 是 MCP tools/call 返回的单个 content 块。
// 工具可以直接返回 Content 或 []Content，server 会正确序列化；
// 返回 string 时自动包装成 text 块（保持对旧工具的兼容）。
type Content struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	Data     string `json:"data,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
}

// TextContent 构造文本块。
func TextContent(s string) Content { return Content{Type: "text", Text: s} }

// ImageContent 构造图片块（data 为 base64，不带 data: 前缀）。
func ImageContent(base64Data, mimeType string) Content {
	return Content{Type: "image", Data: base64Data, MimeType: mimeType}
}

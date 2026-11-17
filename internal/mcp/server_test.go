package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNewServer(t *testing.T) {
	server := NewServer()

	if server == nil {
		t.Fatal("Server is nil")
	}

	if server.name != "windows-mcp-go-gfn" {
		t.Errorf("Server name = %s, want windows-mcp-go-gfn", server.name)
	}

	if server.tools == nil {
		t.Error("Tools map is nil")
	}
}

func TestRegisterTool(t *testing.T) {
	server := NewServer()

	tool := Tool{
		Name:        "test-tool",
		Description: "A test tool",
		InputSchema: map[string]interface{}{
			"type": "object",
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			return "test result", nil
		},
	}

	server.RegisterTool("test-tool", tool)

	if len(server.tools) != 1 {
		t.Errorf("Tools count = %d, want 1", len(server.tools))
	}

	registered, ok := server.tools["test-tool"]
	if !ok {
		t.Error("Tool not registered")
	}

	if registered.Name != "test-tool" {
		t.Errorf("Registered tool name = %s, want test-tool", registered.Name)
	}
}

func TestHandleInitialize(t *testing.T) {
	server := NewServer()

	request := &MCPRequest{
		Jsonrpc: "2.0",
		ID:      1,
		Method:  "initialize",
	}

	response := server.handleInitialize(request)

	if response.Error != nil {
		t.Errorf("Unexpected error: %v", response.Error)
	}

	if response.Result == nil {
		t.Error("Result is nil")
	}

	result, ok := response.Result.(map[string]interface{})
	if !ok {
		t.Fatal("Result is not a map")
	}

	if result["protocolVersion"] != "2025-06-18" {
		t.Errorf("Protocol version = %v, want 2025-06-18", result["protocolVersion"])
	}
}

func TestHandleListTools(t *testing.T) {
	server := NewServer()

	// 注册一个测试工具
	tool := Tool{
		Name:        "test-tool",
		Description: "Test",
		InputSchema: map[string]interface{}{},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			return nil, nil
		},
	}
	server.RegisterTool("test-tool", tool)

	request := &MCPRequest{
		Jsonrpc: "2.0",
		ID:      1,
		Method:  "tools/list",
	}

	response := server.handleListTools(request)

	if response.Error != nil {
		t.Errorf("Unexpected error: %v", response.Error)
	}

	result, ok := response.Result.(map[string]interface{})
	if !ok {
		t.Fatal("Result is not a map")
	}

	tools, ok := result["tools"].([]map[string]interface{})
	if !ok {
		t.Fatal("Tools is not an array")
	}

	if len(tools) != 1 {
		t.Errorf("Tools count = %d, want 1", len(tools))
	}
}

func TestHandleCallTool(t *testing.T) {
	server := NewServer()

	// 注册一个测试工具
	tool := Tool{
		Name:        "test-tool",
		Description: "Test",
		InputSchema: map[string]interface{}{},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			return "test result", nil
		},
	}
	server.RegisterTool("test-tool", tool)

	request := &MCPRequest{
		Jsonrpc: "2.0",
		ID:      1,
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name":      "test-tool",
			"arguments": map[string]interface{}{},
		},
	}

	response := server.handleCallTool(request)

	if response.Error != nil {
		t.Errorf("Unexpected error: %v", response.Error)
	}

	result, ok := response.Result.(map[string]interface{})
	if !ok {
		t.Fatal("Result is not a map")
	}

	// 截图类工具返回真正的 image content block，因此这里统一是 []Content。
	content, ok := result["content"].([]Content)
	if !ok {
		t.Fatalf("Content is %T, want []Content", result["content"])
	}

	if len(content) == 0 || content[0].Type != "text" || content[0].Text != "test result" {
		t.Errorf("Unexpected content: %+v", content)
	}
}

func TestMCPRequestJSON(t *testing.T) {
	jsonStr := `{"jsonrpc":"2.0","id":1,"method":"initialize"}`

	var request MCPRequest
	err := json.NewDecoder(strings.NewReader(jsonStr)).Decode(&request)

	if err != nil {
		t.Fatalf("Failed to decode JSON: %v", err)
	}

	if request.Jsonrpc != "2.0" {
		t.Errorf("Jsonrpc = %s, want 2.0", request.Jsonrpc)
	}

	if request.Method != "initialize" {
		t.Errorf("Method = %s, want initialize", request.Method)
	}
}

func TestMCPResponseJSON(t *testing.T) {
	response := MCPResponse{
		Jsonrpc: "2.0",
		ID:      1,
		Result: map[string]interface{}{
			"status": "ok",
		},
	}

	data, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("Failed to marshal JSON: %v", err)
	}

	if len(data) == 0 {
		t.Error("Marshaled data is empty")
	}

	var decoded MCPResponse
	err = json.Unmarshal(data, &decoded)
	if err != nil {
		t.Fatalf("Failed to unmarshal JSON: %v", err)
	}

	if decoded.Jsonrpc != "2.0" {
		t.Errorf("Jsonrpc = %s, want 2.0", decoded.Jsonrpc)
	}
}

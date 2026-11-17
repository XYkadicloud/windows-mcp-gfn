package tools

import (
	"strings"
	"testing"

	"github.com/difyz9/windows-mcp-go/internal/desktop"
)

// 这些测试只验证参数校验与工具声明，不调用 SendInput、不打开窗口、不改剪贴板。
func TestOrdinaryToolDeclarations(t *testing.T) {
	service := desktop.NewService()
	want := map[string]bool{
		"Clipboard-Tool":    false,
		"File-Tool":         false,
		"Window-List-Tool":  false,
		"Find-Element-Tool": false,
		"Form-Fill-Tool":    false,
	}

	check := func(name, got string) {
		if got != name {
			t.Errorf("tool name = %q, want %q", got, name)
		}
		want[name] = true
	}
	check("Clipboard-Tool", ClipboardTool(service).Name)
	check("File-Tool", FileTool().Name)
	check("Window-List-Tool", WindowListTool(service).Name)
	check("Find-Element-Tool", FindElementTool(service).Name)
	check("Form-Fill-Tool", FormFillTool(service).Name)
	for name, seen := range want {
		if !seen {
			t.Errorf("tool %s was not checked", name)
		}
	}
}

func TestFileAllowedBlocksCredentials(t *testing.T) {
	blocked := []string{
		`C:\Users\me\deploy_token.txt`,
		`C:\Users\me\.env`,
		`C:\Users\me\config.yaml`,
		`C:\Users\me\.ssh\id_rsa`,
		`C:\Users\me\AppData\Local\notes.txt`,
		`C:\Users\me\server.key`,
		`C:\Users\me\cert.pfx`,
		`C:\Users\me\archive.zip`,
	}
	for _, p := range blocked {
		if err := fileAllowed(p); err == nil {
			t.Errorf("fileAllowed(%q) should refuse", p)
		}
	}
	allowed := []string{
		`C:\Users\me\Desktop\notes.txt`,
		`C:\Users\me\Documents\report.md`,
	}
	for _, p := range allowed {
		if err := fileAllowed(p); err != nil {
			t.Errorf("fileAllowed(%q) unexpected refusal: %v", p, err)
		}
	}
}

func TestFileToolRefusesCredentialsBeforeIO(t *testing.T) {
	tool := FileTool()
	_, err := tool.Handler(map[string]interface{}{
		"action": "read",
		"path":   `C:\Users\me\deploy_token.txt`,
	})
	if err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatalf("expected credential refusal, got %v", err)
	}
	if _, err := tool.Handler(map[string]interface{}{}); err == nil {
		t.Fatal("expected error when path is missing")
	}
}

func TestFindElementRequiresText(t *testing.T) {
	service := desktop.NewService()
	tool := FindElementTool(service)
	if _, err := tool.Handler(map[string]interface{}{}); err == nil {
		t.Fatal("expected error when text is missing")
	}
	if _, err := tool.Handler(map[string]interface{}{"text": "  "}); err == nil {
		t.Fatal("expected error when text is blank")
	}
}

func TestFormFillRejectsBadInputBeforeSending(t *testing.T) {
	service := desktop.NewService()
	tool := FormFillTool(service)
	if _, err := tool.Handler(map[string]interface{}{}); err == nil {
		t.Fatal("expected error when text is missing")
	}
	_, err := tool.Handler(map[string]interface{}{
		"text": "hello",
		"loc":  []interface{}{100},
	})
	if err == nil || !strings.Contains(err.Error(), "loc must be") {
		t.Fatalf("expected loc validation error, got %v", err)
	}
	if _, err := tool.Handler(map[string]interface{}{
		"text":   "hello",
		"method": "explode",
	}); err == nil {
		t.Fatal("expected error for unknown method")
	}
}

func TestClipboardToolRejectsBadAction(t *testing.T) {
	service := desktop.NewService()
	tool := ClipboardTool(service)
	if _, err := tool.Handler(map[string]interface{}{"action": "delete"}); err == nil {
		t.Fatal("expected error for unknown clipboard action")
	}
	if _, err := tool.Handler(map[string]interface{}{"action": "set"}); err == nil {
		t.Fatal("expected error when set has no text")
	}
}

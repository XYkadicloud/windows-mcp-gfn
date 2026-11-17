package tools

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/difyz9/windows-mcp-go/internal/desktop"
	"github.com/difyz9/windows-mcp-go/internal/mcp"
)

// ClipboardTool 是普通桌面操控里最省事的一条通道：
// AI 把文字写进剪贴板，再用 Shortcut-Tool(ctrl+v) 粘贴；反向则读出用户复制的文字。
func ClipboardTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name: "Clipboard-Tool",
		Description: "Read or write the Windows clipboard text (no PowerShell, no window). " +
			"action='get' returns the full plain text; action='set' writes the supplied text. " +
			"Typical flow: Clipboard-Tool(set) -> Shortcut-Tool(shortcut='ctrl+v') to paste into any app; " +
			"or Shortcut-Tool('ctrl+c') -> Clipboard-Tool(get) to read what the user selected. " +
			"Only CF_UNICODETEXT is supported; images/files are not copied.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"action": map[string]interface{}{"type": "string", "enum": []string{"get", "set"}, "default": "get"},
				"text":   map[string]interface{}{"type": "string", "description": "Text to write for action='set'"},
			},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			action := strings.ToLower(strArg(params, "action", "get"))
			switch action {
			case "get":
				text, err := service.GetClipboardText()
				if err != nil {
					return nil, err
				}
				return asJSON(map[string]interface{}{
					"ok": true, "action": "get", "text": text, "chars": len([]rune(text)),
					"note": "CF_UNICODETEXT only; binary/image clipboard content is not returned.",
				}), nil
			case "set":
				text, ok := params["text"].(string)
				if !ok {
					return nil, fmt.Errorf("action='set' needs text, e.g. {\"action\":\"set\",\"text\":\"hello\"}")
				}
				if err := service.SetClipboardText(text); err != nil {
					return nil, err
				}
				return asJSON(map[string]interface{}{
					"ok": true, "action": "set", "chars": len([]rune(text)),
					"next": "Shortcut-Tool {shortcut:'ctrl+v'} pastes it into the focused app.",
				}), nil
			default:
				return nil, fmt.Errorf("action must be get or set (got %q)", action)
			}
		},
	}
}

var blockedNames = map[string]bool{
	"deploy_token.txt": true, ".env": true, "config.yaml": true,
	"id_rsa": true, "id_ed25519": true, "id_dsa": true, "id_ecdsa": true,
	"ntuser.dat": true, "sam": true, "system": true, "security": true,
}

func fileAllowed(path string) error {
	clean := filepath.Clean(os.ExpandEnv(path))
	lower := strings.ToLower(clean)
	base := strings.ToLower(filepath.Base(clean))
	if blockedNames[base] {
		return fmt.Errorf("refusing to read credential-like file %s", base)
	}
	for _, ext := range []string{".key", ".pem", ".ppk", ".pfx", ".p12", ".exe", ".dll", ".zip", ".7z"} {
		if strings.HasSuffix(base, ext) {
			return fmt.Errorf("refusing to read %s files (use Screenshot-Tool for visual content)", ext)
		}
	}
	parts := strings.Split(lower, string(filepath.Separator))
	for _, p := range parts {
		if p == ".ssh" || p == ".aws" || p == ".workbuddy-ai" || p == "appdata" {
			return fmt.Errorf("refusing to read from protected directory segment %q", p)
		}
	}
	return nil
}

// FileTool 是只读的文件/目录查看器，填补 Powershell-Tool 默认关闭时的空白。
// 明确拒绝凭证类文件与二进制文件，避免一次调用把密钥送进模型上下文。
func FileTool() mcp.Tool {
	return mcp.Tool{
		Name: "File-Tool",
		Description: "READ-ONLY file and directory inspection for ordinary desktop tasks. " +
			"action='read' returns UTF-8 text (max_bytes capped at 1 MB); action='list' returns names/sizes/modified times. " +
			"Credential-like files (.key/.pem/.pfx, .ssh, .env, deploy_token.txt, config.yaml, AppData) are REFUSED. " +
			"No write, delete, move or execute - use a dedicated file tool for that.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"action":    map[string]interface{}{"type": "string", "enum": []string{"read", "list"}, "default": "read"},
				"path":      map[string]interface{}{"type": "string", "description": "Absolute path; %USERPROFILE% is expanded"},
				"max_bytes": map[string]interface{}{"type": "integer", "default": 65536, "minimum": 1, "maximum": 1048576},
			},
			"required": []string{"path"},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			path, ok := params["path"].(string)
			if !ok || strings.TrimSpace(path) == "" {
				return nil, fmt.Errorf("path is required, e.g. {\"path\":\"C:/Users/me/Desktop/notes.txt\"}")
			}
			if err := fileAllowed(path); err != nil {
				return nil, err
			}
			clean := filepath.Clean(os.ExpandEnv(path))
			action := strings.ToLower(strArg(params, "action", "read"))

			if action == "list" {
				entries, err := os.ReadDir(clean)
				if err != nil {
					return nil, fmt.Errorf("cannot list %s: %v", clean, err)
				}
				items := make([]map[string]interface{}, 0, len(entries))
				for _, e := range entries {
					info, err := e.Info()
					if err != nil {
						continue
					}
					items = append(items, map[string]interface{}{
						"name": e.Name(), "dir": e.IsDir(), "size": info.Size(),
						"modified": info.ModTime().Format("2006-01-02 15:04:05"),
					})
				}
				return asJSON(map[string]interface{}{"ok": true, "action": "list", "path": clean, "count": len(items), "items": items}), nil
			}
			if action != "read" {
				return nil, fmt.Errorf("action must be read or list (got %q)", action)
			}

			info, err := os.Stat(clean)
			if err != nil {
				return nil, fmt.Errorf("cannot stat %s: %v", clean, err)
			}
			if info.IsDir() {
				return nil, fmt.Errorf("%s is a directory; use action='list'", clean)
			}
			maxBytes := intArgD(params, "max_bytes", 65536)
			if maxBytes < 1 || maxBytes > 1048576 {
				return nil, fmt.Errorf("max_bytes must be between 1 and 1048576")
			}
			f, err := os.Open(clean)
			if err != nil {
				return nil, err
			}
			defer f.Close()
			buf := make([]byte, maxBytes)
			n, _ := f.Read(buf)
			buf = buf[:n]
			if !utf8.Valid(buf) {
				return nil, fmt.Errorf("file is not valid UTF-8 text; binary files are not returned")
			}
			return asJSON(map[string]interface{}{
				"ok": true, "action": "read", "path": clean,
				"bytes": n, "size": info.Size(), "truncated": info.Size() > int64(n),
				"content": string(buf),
			}), nil
		},
	}
}

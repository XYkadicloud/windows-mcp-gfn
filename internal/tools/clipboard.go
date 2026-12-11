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

// FileTool 是文件/目录管理器：读、列出、写、追加、建目录、删除、移动/改名。
// 凭证类文件与二进制文件仍被拒绝，避免一次调用把密钥送进模型上下文；
// 写操作默认覆盖，父目录不存在时自动创建；delete/move 仍受 fileAllowed 保护。
func FileTool() mcp.Tool {
	return mcp.Tool{
		Name: "File-Tool",
		Description: "File and directory manager for ordinary desktop tasks. " +
			"action='read' returns UTF-8 text (max_bytes capped at 1 MB); action='list' returns names/sizes/modified times; " +
			"action='write' overwrites the file with 'content' (creates parent dirs); action='append' appends 'content' to the file; " +
			"action='mkdir' creates the directory (including parents); action='delete' deletes a file or empty directory; " +
			"action='move' renames/moves the file to 'dest'. " +
			"Credential-like files (.key/.pem/.pfx, .ssh, .env, deploy_token.txt, config.yaml, AppData) are REFUSED. " +
			"No execute - use Powershell-Tool for that.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"action":    map[string]interface{}{"type": "string", "enum": []string{"read", "list", "write", "append", "mkdir", "delete", "move"}, "default": "read"},
				"path":      map[string]interface{}{"type": "string", "description": "Absolute path; %USERPROFILE% is expanded"},
				"content":   map[string]interface{}{"type": "string", "description": "Text content for action='write'/'append'"},
				"dest":      map[string]interface{}{"type": "string", "description": "Destination path for action='move'"},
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

			switch action {
			case "list":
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

			case "write", "append":
				content, ok := params["content"].(string)
				if !ok {
					return nil, fmt.Errorf("action=%q needs 'content', e.g. {\"action\":%q,\"path\":%q,\"content\":\"hello\"}", action, action, clean)
				}
				if dir := filepath.Dir(clean); dir != "" {
					if err := os.MkdirAll(dir, 0755); err != nil {
						return nil, fmt.Errorf("cannot create parent dir %s: %v", dir, err)
					}
				}
				if action == "write" {
					if err := os.WriteFile(clean, []byte(content), 0644); err != nil {
						return nil, fmt.Errorf("cannot write %s: %v", clean, err)
					}
				} else {
					f, err := os.OpenFile(clean, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0644)
					if err != nil {
						return nil, fmt.Errorf("cannot append to %s: %v", clean, err)
					}
					if _, err := f.WriteString(content); err != nil {
						f.Close()
						return nil, fmt.Errorf("cannot append to %s: %v", clean, err)
					}
					f.Close()
				}
				info, _ := os.Stat(clean)
				size := int64(len(content))
				if info != nil {
					size = info.Size()
				}
				return asJSON(map[string]interface{}{
					"ok": true, "action": action, "path": clean,
					"bytes": len(content), "size": size,
				}), nil

			case "mkdir":
				if err := os.MkdirAll(clean, 0755); err != nil {
					return nil, fmt.Errorf("cannot mkdir %s: %v", clean, err)
				}
				return asJSON(map[string]interface{}{"ok": true, "action": "mkdir", "path": clean}), nil

			case "delete":
				if err := os.Remove(clean); err != nil {
					return nil, fmt.Errorf("cannot delete %s: %v (only files and empty directories; use Powershell-Tool to force-remove a tree)", clean, err)
				}
				return asJSON(map[string]interface{}{"ok": true, "action": "delete", "path": clean}), nil

			case "move":
				dest, ok := params["dest"].(string)
				if !ok || strings.TrimSpace(dest) == "" {
					return nil, fmt.Errorf("action='move' needs 'dest', e.g. {\"action\":\"move\",\"path\":%q,\"dest\":\"C:/Users/me/Desktop/new.txt\"}", clean)
				}
				if err := fileAllowed(dest); err != nil {
					return nil, err
				}
				destClean := filepath.Clean(os.ExpandEnv(dest))
				if dir := filepath.Dir(destClean); dir != "" {
					if err := os.MkdirAll(dir, 0755); err != nil {
						return nil, fmt.Errorf("cannot create dest parent dir %s: %v", dir, err)
					}
				}
				if err := os.Rename(clean, destClean); err != nil {
					return nil, fmt.Errorf("cannot move %s to %s: %v", clean, destClean, err)
				}
				return asJSON(map[string]interface{}{"ok": true, "action": "move", "path": clean, "dest": destClean}), nil

			case "read":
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

			default:
				return nil, fmt.Errorf("action must be read, list, write, append, mkdir, delete or move (got %q)", action)
			}
		},
	}
}

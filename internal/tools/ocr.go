package tools

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/difyz9/windows-mcp-go/internal/desktop"
	"github.com/difyz9/windows-mcp-go/internal/mcp"
)

// Windows OCR 助手：目标机上的 ocr.ps1 调用 Windows.Media.Ocr（zh-Hans-CN），
// 输出 {"ok":...,"text":...,"lines":[{"words":[{"text","x","y","w","h"}]}]}。
// 本工具负责截图 → 调助手 → 把词框画到图上 → 同时返回标注图和文字 JSON。
type ocrWord struct {
	Text string `json:"text"`
	X    int    `json:"x"`
	Y    int    `json:"y"`
	W    int    `json:"w"`
	H    int    `json:"h"`
}
type ocrLine struct {
	Text  string    `json:"text"`
	X     int       `json:"x"`
	Y     int       `json:"y"`
	W     int       `json:"w"`
	H     int       `json:"h"`
	Words []ocrWord `json:"words"`
}
type ocrResult struct {
	Ok       bool      `json:"ok"`
	Language string    `json:"language"`
	Width    int       `json:"width"`
	Height   int       `json:"height"`
	Text     string    `json:"text"`
	Lines    []ocrLine `json:"lines"`
	Error    string    `json:"error"`
}

func defaultOcrScript() string {
	exe, err := os.Executable()
	if err == nil {
		p := filepath.Join(filepath.Dir(exe), "ocr.ps1")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	// 目标机标准安装目录兜底
	p := filepath.Join("C:", "Program Files", "WindowsMCP", "ocr.ps1")
	return p
}

var digit3x5 = map[byte][5]string{
	'0': {"111", "101", "101", "101", "111"},
	'1': {"010", "110", "010", "010", "111"},
	'2': {"111", "001", "111", "100", "111"},
	'3': {"111", "001", "111", "001", "111"},
	'4': {"101", "101", "111", "001", "001"},
	'5': {"111", "100", "111", "001", "111"},
	'6': {"111", "100", "111", "101", "111"},
	'7': {"111", "001", "010", "010", "010"},
	'8': {"111", "101", "111", "101", "111"},
	'9': {"111", "101", "111", "001", "111"},
}

func drawIndex(img *image.RGBA, n, x, y int) {
	label := fmt.Sprintf("%d", n)
	bg := color.RGBA{255, 255, 255, 255}
	fg := color.RGBA{15, 15, 15, 255}
	w := len(label)*8 + 3
	draw.Draw(img, image.Rect(x-1, y-1, x+w, y+12), image.NewUniform(bg), image.Point{}, draw.Src)
	for i := 0; i < len(label); i++ {
		glyph, ok := digit3x5[label[i]]
		if !ok {
			continue
		}
		ox := x + i*8
		for row, line := range glyph {
			for col, ch := range line {
				if ch == '1' {
					draw.Draw(img, image.Rect(ox+col*2, y+row*2, ox+col*2+2, y+row*2+2), image.NewUniform(fg), image.Point{}, draw.Src)
				}
			}
		}
	}
}

func OCRTool(service *desktop.Service, scriptPath string) mcp.Tool {
	if strings.TrimSpace(scriptPath) == "" {
		scriptPath = defaultOcrScript()
	}
	return mcp.Tool{
		Name: "OCR-Tool",
		Description: "Real offline OCR via Windows.Media.Ocr on the target host (zh-Hans-CN / en-US). " +
			"Captures a screenshot, sends it to the local ocr.ps1 helper and returns BOTH a REAL image block " +
			"with colored boxes + index labels over recognized words AND a JSON text block containing every " +
			"word's SCREEN coordinates. Use region to crop small text (e.g. queue numbers / stamina) for better accuracy. " +
			"No network, no API key. annotate=false returns text JSON only. " +
			"Requires ocr.ps1 next to the service executable (or -ocr-script).",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"region":   map[string]interface{}{"type": "array", "description": "Optional [x,y,w,h] crop in screen coordinates; crop tightly around small text", "items": map[string]interface{}{"type": "integer"}, "minItems": 4, "maxItems": 4},
				"language": map[string]interface{}{"type": "string", "default": "zh-Hans-CN", "description": "Windows OCR language tag, e.g. zh-Hans-CN or en-US"},
				"annotate": map[string]interface{}{"type": "boolean", "default": true, "description": "Return the screenshot with colored word boxes and index labels"},
			},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			x, y, w, h := 0, 0, 0, 0
			if raw, ok := params["region"].([]interface{}); ok && len(raw) == 4 {
				var ok1, ok2, ok3, ok4 bool
				x, ok1 = toInt(raw[0])
				y, ok2 = toInt(raw[1])
				w, ok3 = toInt(raw[2])
				h, ok4 = toInt(raw[3])
				if !ok1 || !ok2 || !ok3 || !ok4 || w <= 0 || h <= 0 {
					return nil, fmt.Errorf("region must be [x,y,w,h] with positive w/h")
				}
			} else {
				sw, sh, err := service.GetScreenSize()
				if err != nil {
					return nil, err
				}
				w, h = sw, sh
			}
			language := strArg(params, "language", "zh-Hans-CN")

			img, err := service.CaptureRegionScaled(x, y, w, h, 1.0)
			if err != nil {
				return nil, err
			}
			f, err := os.CreateTemp("", "wmc-ocr-*.png")
			if err != nil {
				return nil, err
			}
			tmp := f.Name()
			defer os.Remove(tmp)
			if err := png.Encode(f, img); err != nil {
				f.Close()
				return nil, err
			}
			f.Close()

			if _, err := os.Stat(scriptPath); err != nil {
				return nil, fmt.Errorf("OCR helper not found at %s: deploy ocr.ps1 next to the service exe or pass -ocr-script", scriptPath)
			}
			cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive",
				"-ExecutionPolicy", "Bypass", "-File", scriptPath, tmp, language)
			cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
			started := time.Now()
			out, err := cmd.CombinedOutput()
			ocrMs := time.Since(started).Milliseconds()
			if err != nil {
				return nil, fmt.Errorf("OCR helper failed after %d ms: %v; output=%s", ocrMs, err, string(out)[:minLen(string(out), 400)])
			}
			var res ocrResult
			if err := json.Unmarshal(out, &res); err != nil {
				return nil, fmt.Errorf("cannot parse OCR helper output: %v; raw=%s", err, string(out)[:minLen(string(out), 400)])
			}
			if !res.Ok {
				return nil, fmt.Errorf("OCR helper error: %s", res.Error)
			}

			// 词框从图片坐标换成真实屏幕坐标（region 偏移 + scale 1）。
			boxes := make([]map[string]interface{}, 0)
			for li, line := range res.Lines {
				for wi, word := range line.Words {
					boxes = append(boxes, map[string]interface{}{
						"index": len(boxes) + 1, "line": li + 1, "word": wi + 1,
						"text": word.Text,
						"x":    word.X + x, "y": word.Y + y, "w": word.W, "h": word.H,
						"screen_x": x + word.X, "screen_y": y + word.Y,
					})
				}
			}
			meta := map[string]interface{}{
				"ok": true, "language": res.Language, "text": res.Text,
				"width": res.Width, "height": res.Height,
				"region":     []int{x, y, w, h},
				"word_count": len(boxes), "words": boxes,
				"ocr_ms": ocrMs, "backend": "Windows.Media.Ocr via ocr.ps1",
				"note": "Coordinates are SCREEN coordinates (region offset applied). Windows OCR is offline and language-pack dependent; crop tightly around small text for best results.",
			}

			annotate := true
			if v, ok := params["annotate"].(bool); ok {
				annotate = v
			}
			contents := []mcp.Content{mcp.TextContent(asJSON(meta))}
			if annotate && len(boxes) > 0 {
				marked, ok := img.(*image.RGBA)
				if !ok {
					marked = image.NewRGBA(img.Bounds())
					draw.Draw(marked, marked.Bounds(), img, img.Bounds().Min, draw.Src)
				}
				palette := []color.RGBA{{26, 115, 232, 255}, {25, 135, 84, 255}, {217, 119, 6, 255}, {146, 57, 190, 255}}
				for i, b := range boxes {
					bx := toIntOr(b["x"], 0) - x
					by := toIntOr(b["y"], 0) - y
					bw := toIntOr(b["w"], 0)
					bh := toIntOr(b["h"], 0)
					c := palette[i%len(palette)]
					for t := 0; t < 2; t++ {
						draw.Draw(marked, image.Rect(bx-t, by-t, bx+bw+t, by-t+1), image.NewUniform(c), image.Point{}, draw.Src)
						draw.Draw(marked, image.Rect(bx-t, by+bh+t-1, bx+bw+t, by+bh+t), image.NewUniform(c), image.Point{}, draw.Src)
						draw.Draw(marked, image.Rect(bx-t, by-t, bx-t+1, by+bh+t), image.NewUniform(c), image.Point{}, draw.Src)
						draw.Draw(marked, image.Rect(bx+bw+t-1, by-t, bx+bw+t, by+bh+t), image.NewUniform(c), image.Point{}, draw.Src)
					}
					drawIndex(marked, i+1, bx, by-12)
				}
				var buf bytes.Buffer
				if err := png.Encode(&buf, marked); err != nil {
					return nil, err
				}
				meta["annotated"] = true
				contents[0] = mcp.TextContent(asJSON(meta))
				contents = append(contents, mcp.ImageContent(base64.StdEncoding.EncodeToString(buf.Bytes()), "image/png"))
			}
			return contents, nil
		},
	}
}

func minLen(s string, n int) int {
	if len(s) < n {
		return len(s)
	}
	return n
}

func toIntOr(v interface{}, def int) int {
	if i, ok := v.(int); ok {
		return i
	}
	return def
}

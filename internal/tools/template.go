package tools

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"sort"

	"github.com/difyz9/windows-mcp-go/internal/desktop"
	"github.com/difyz9/windows-mcp-go/internal/mcp"
)

// 特殊图形识别（模板匹配）。不依赖 OCR、不联网、不需要任何外部库：
// 给一张从截图里裁出来的小图（模板），在当前屏幕上做归一化互相关(NCC)扫描，
// 返回命中位置与置信度，并可在画面上画框标注。适合固定图标、按钮、状态灯。

func decodeTemplateImage(data []byte) (image.Image, error) {
	if img, err := png.Decode(bytes.NewReader(data)); err == nil {
		return img, nil
	}
	if img, err := jpeg.Decode(bytes.NewReader(data)); err == nil {
		return img, nil
	}
	return nil, fmt.Errorf("template must be a PNG or JPEG image")
}

func grayNearest(img image.Image, scale float64) *image.Gray {
	b := img.Bounds()
	w := int(float64(b.Dx())*scale + 0.5)
	h := int(float64(b.Dy())*scale + 0.5)
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	out := image.NewGray(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		sy := b.Min.Y + int(float64(y)/scale)
		if sy >= b.Max.Y {
			sy = b.Max.Y - 1
		}
		for x := 0; x < w; x++ {
			sx := b.Min.X + int(float64(x)/scale)
			if sx >= b.Max.X {
				sx = b.Max.X - 1
			}
			out.SetGray(x, y, color.GrayModel.Convert(img.At(sx, sy)).(color.Gray))
		}
	}
	return out
}

// nccAt 计算模板 t 与画面 s 在 (ox,oy) 处的归一化互相关，范围 [-1,1]。
func nccAt(t, s *image.Gray, ox, oy int) float64 {
	tw, th := t.Bounds().Dx(), t.Bounds().Dy()
	var st, ss, stt, sss, sts float64
	n := float64(tw * th)
	for y := 0; y < th; y++ {
		for x := 0; x < tw; x++ {
			a := float64(t.GrayAt(x, y).Y)
			b := float64(s.GrayAt(ox+x, oy+y).Y)
			st += a
			ss += b
			stt += a * a
			sss += b * b
			sts += a * b
		}
	}
	num := sts - st*ss/n
	den := math.Sqrt((stt - st*st/n) * (sss - ss*ss/n))
	if den < 1e-6 {
		return 0
	}
	return num / den
}

type templateMatch struct {
	X          int     `json:"x"`
	Y          int     `json:"y"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	Confidence float64 `json:"confidence"`
}

// matchTemplate 在 screen 中查找 template。
// 为控制耗时：先把模板缩到 <=96px 宽、画面按同比例缩小做粗扫，
// 再把候选点映射回原分辨率做 ±3px 精修。
func matchTemplate(screen, template image.Image, threshold float64, maxMatches int) ([]templateMatch, float64, error) {
	tw, th := template.Bounds().Dx(), template.Bounds().Dy()
	if tw < 4 || th < 4 {
		return nil, 0, fmt.Errorf("template is too small (%dx%d); crop at least 8x8 px", tw, th)
	}
	sw, sh := screen.Bounds().Dx(), screen.Bounds().Dy()
	if tw > sw || th > sh {
		return nil, 0, fmt.Errorf("template %dx%d is larger than the searched image %dx%d", tw, th, sw, sh)
	}
	scale := 1.0
	if tw > 96 {
		scale = 96.0 / float64(tw)
	}
	ts := grayNearest(template, scale)
	ss := grayNearest(screen, scale)
	twS, thS := ts.Bounds().Dx(), ts.Bounds().Dy()
	swS, shS := ss.Bounds().Dx(), ss.Bounds().Dy()
	if twS > swS || thS > shS {
		return nil, 0, fmt.Errorf("scaled template does not fit the scaled screen")
	}

	type cand struct {
		x, y int
		c    float64
	}
	cands := make([]cand, 0, 64)
	best := -1.0
	for y := 0; y <= shS-thS; y++ {
		for x := 0; x <= swS-twS; x++ {
			c := nccAt(ts, ss, x, y)
			if c > best {
				best = c
			}
			if c >= threshold {
				cands = append(cands, cand{x, y, c})
			}
		}
	}
	if maxMatches <= 0 {
		maxMatches = 5
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].c > cands[j].c })

	// 非极大值抑制 + 原分辨率精修
	tFull := grayNearest(template, 1.0)
	sFull := grayNearest(screen, 1.0)
	used := make([]templateMatch, 0, maxMatches)
	for _, cd := range cands {
		cx := int(float64(cd.x) / scale)
		cy := int(float64(cd.y) / scale)
		bestC, bx, by := -1.0, cx, cy
		for dy := -3; dy <= 3; dy++ {
			for dx := -3; dx <= 3; dx++ {
				px, py := cx+dx, cy+dy
				if px < 0 || py < 0 || px+tw > sw || py+th > sh {
					continue
				}
				c := nccAt(tFull, sFull, px, py) // 精修范围很小
				if c > bestC {
					bestC, bx, by = c, px, py
				}
			}
		}
		if bestC < threshold {
			continue
		}
		tooClose := false
		for _, u := range used {
			if math.Abs(float64(u.X-bx)) < float64(tw)/2 && math.Abs(float64(u.Y-by)) < float64(th)/2 {
				tooClose = true
				break
			}
		}
		if tooClose {
			continue
		}
		used = append(used, templateMatch{bx, by, tw, th, bestC})
		if len(used) >= maxMatches {
			break
		}
	}
	return used, best, nil
}

func TemplateMatchTool(service *desktop.Service) mcp.Tool {
	return mcp.Tool{
		Name: "Template-Match-Tool",
		Description: "Find a user-supplied image template (a small crop of a button/icon/status light) in the current screenshot, using normalized cross-correlation. " +
			"Provide template_base64 (PNG/JPEG) or template_file (local path). Returns every match's SCREEN rectangle and confidence; " +
			"annotate=true also returns the searched image with red boxes drawn around matches. " +
			"No OCR, no network, no external dependency. This is the practical substitute for 'special shape recognition' on this host.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"template_base64": map[string]interface{}{"type": "string", "description": "Base64-encoded PNG/JPEG template"},
				"template_file":   map[string]interface{}{"type": "string", "description": "Local PNG/JPEG file path (alternative to base64)"},
				"region":          map[string]interface{}{"type": "array", "description": "Optional [x,y,w,h] search region in screen coordinates", "items": map[string]interface{}{"type": "integer"}, "minItems": 4, "maxItems": 4},
				"threshold":       map[string]interface{}{"type": "number", "default": 0.85, "description": "NCC threshold 0-1; 0.85 is strict, 0.7 is loose"},
				"max_matches":     map[string]interface{}{"type": "integer", "default": 5, "minimum": 1, "maximum": 30},
				"annotate":        map[string]interface{}{"type": "boolean", "default": true, "description": "Return the searched image with red boxes around matches"},
			},
		},
		Handler: func(params map[string]interface{}) (interface{}, error) {
			var data []byte
			var err error
			if b64 := strArg(params, "template_base64", ""); b64 != "" {
				data, err = base64.StdEncoding.DecodeString(b64)
				if err != nil {
					return nil, fmt.Errorf("template_base64 is not valid base64: %v", err)
				}
			} else if path := strArg(params, "template_file", ""); path != "" {
				data, err = os.ReadFile(path)
				if err != nil {
					return nil, fmt.Errorf("cannot read template_file: %v", err)
				}
			} else {
				return nil, fmt.Errorf("provide template_base64 or template_file: crop a small PNG from a screenshot to use as the target image")
			}
			tpl, err := decodeTemplateImage(data)
			if err != nil {
				return nil, err
			}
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
				w, h, err = service.GetScreenSize()
				if err != nil {
					return nil, err
				}
			}
			screen, err := service.CaptureRegionScaled(x, y, w, h, 1.0)
			if err != nil {
				return nil, err
			}
			threshold := 0.85
			if v, ok := toFloat(params["threshold"]); ok && v >= 0 && v <= 1 {
				threshold = v
			}
			matches, best, err := matchTemplate(screen, tpl, threshold, intArgD(params, "max_matches", 5))
			if err != nil {
				return nil, err
			}

			// 命中矩形换成真实屏幕坐标（region 有偏移时补上）。
			for i := range matches {
				matches[i].X += x
				matches[i].Y += y
			}

			res := map[string]interface{}{
				"ok": true, "matches": matches, "count": len(matches),
				"best_correlation": best, "threshold": threshold,
				"searched_region": []int{x, y, w, h},
			}
			contents := []mcp.Content{mcp.TextContent(asJSON(res))}
			if boolArg(params, "annotate", true) && len(matches) > 0 {
				marked, ok := screen.(*image.RGBA)
				if !ok {
					marked = image.NewRGBA(screen.Bounds())
					draw.Draw(marked, marked.Bounds(), screen, screen.Bounds().Min, draw.Src)
				}
				red := image.NewUniform(color.RGBA{255, 40, 40, 255})
				for _, m := range matches {
					// m 已是屏幕坐标，画框时减回 region 偏移。
					mx, my := m.X-x, m.Y-y
					for t := 0; t < 3; t++ {
						draw.Draw(marked, image.Rect(mx-t, my-t, mx+m.Width+t, my-t+1), red, image.Point{}, draw.Src)
						draw.Draw(marked, image.Rect(mx-t, my+m.Height+t-1, mx+m.Width+t, my+m.Height+t), red, image.Point{}, draw.Src)
						draw.Draw(marked, image.Rect(mx-t, my-t, mx-t+1, my+m.Height+t), red, image.Point{}, draw.Src)
						draw.Draw(marked, image.Rect(mx+m.Width+t-1, my-t, mx+m.Width+t, my+m.Height+t), red, image.Point{}, draw.Src)
					}
				}
				var buf bytes.Buffer
				if err := png.Encode(&buf, marked); err != nil {
					return nil, err
				}
				contents = append(contents, mcp.ImageContent(base64.StdEncoding.EncodeToString(buf.Bytes()), "image/png"))
				res["annotated"] = true
				// meta 已编码进第一块，更新它以便调用方读到
				contents[0] = mcp.TextContent(asJSON(res))
			}
			return contents, nil
		},
	}
}

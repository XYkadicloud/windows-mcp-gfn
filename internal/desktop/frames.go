package desktop

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"time"
)

// FrameSpec 描述一次多帧采集。默认值由工具层给出，这里只做 clamp。
type FrameSpec struct {
	Count      int
	IntervalMs int
	Region     [4]int // 全 0 = 全屏
	Cols       int
	ThumbWidth int
	ShowTime   bool
	Format     string // "png"（默认）或 "jpeg"
	Quality    int    // JPEG 质量 1-100
}

type FrameMeta struct {
	Index     int    `json:"index"`
	Timestamp string `json:"timestamp"`  // 15:04:05.000
	FullTime  string `json:"full_time"`  // 2006-01-02 15:04:05.000
	OffsetMs  int64  `json:"offset_ms"`  // 相对第一帧
}

// FrameSheet 是多帧拼图的结果：一张 PNG + 每帧时间帧戳元数据。
type FrameSheet struct {
	ImageBase64 string      `json:"-"`
	Mime        string      `json:"mime"`
	Width       int         `json:"sheet_width"`
	Height      int         `json:"sheet_height"`
	ThumbW      int         `json:"thumb_width"`
	ThumbH      int         `json:"thumb_height"`
	Cols        int         `json:"cols"`
	Rows        int         `json:"rows"`
	Frames      []FrameMeta `json:"frames"`
	Region      string      `json:"region"`
}

// CaptureFrameSheet 连续抓 count 帧，缩成网格拼成一张图，每格下方画
// "#NN HH:MM:SS.mmm +NNNms" 时间帧戳。用于 AI 主动查看视频/动画/过场，
// 普通静态画面与游戏仍应使用 Screenshot-Tool（单帧，更快、更清晰）。
func (s *Service) CaptureFrameSheet(spec FrameSpec) (*FrameSheet, error) {
	count := ptrClamp(spec.Count, 1, 24)
	interval := ptrClamp(spec.IntervalMs, 0, 60000)
	cols := ptrClamp(spec.Cols, 1, 6)
	if cols > count {
		cols = count
	}
	thumbW := ptrClamp(spec.ThumbWidth, 120, 960)

	var regionDesc string
	useRegion := spec.Region != [4]int{}
	if useRegion {
		x, y, w, h := spec.Region[0], spec.Region[1], spec.Region[2], spec.Region[3]
		if w <= 0 || h <= 0 {
			return nil, fmt.Errorf("region must be [x,y,width,height] with positive width/height, got %v", spec.Region)
		}
		regionDesc = fmt.Sprintf("%d,%d,%d,%d", x, y, w, h)
	}

	frames := make([]image.Image, 0, count)
	metas := make([]FrameMeta, 0, count)
	start := time.Now()
	for i := 0; i < count; i++ {
		var (
			img image.Image
			err error
		)
		if useRegion {
			img, err = s.CaptureRegion(spec.Region[0], spec.Region[1], spec.Region[2], spec.Region[3])
		} else {
			img, err = s.CaptureScreen()
		}
		if err != nil {
			return nil, fmt.Errorf("capture frame %d/%d failed: %v", i+1, count, err)
		}
		now := time.Now()
		frames = append(frames, img)
		metas = append(metas, FrameMeta{
			Index:     i + 1,
			Timestamp: now.Format("15:04:05.000"),
			FullTime:  now.Format("2006-01-02 15:04:05.000"),
			OffsetMs:  now.Sub(start).Milliseconds(),
		})
		if i < count-1 && interval > 0 {
			time.Sleep(time.Duration(interval) * time.Millisecond)
		}
	}

	b := frames[0].Bounds()
	thumbH := int(float64(thumbW) * float64(b.Dy()) / float64(b.Dx()))
	if thumbH < 1 {
		thumbH = 1
	}
	scale := 1
	if thumbW >= 320 {
		scale = 2
	}
	labelH := 7*scale + 6
	cellH := thumbH + labelH
	rows := (count + cols - 1) / cols

	sheet := image.NewRGBA(image.Rect(0, 0, cols*thumbW, rows*cellH))
	draw.Draw(sheet, sheet.Bounds(), &image.Uniform{color.RGBA{22, 24, 30, 255}}, image.Point{}, draw.Src)
	maxX, maxY := sheet.Bounds().Dx(), sheet.Bounds().Dy()

	for i, src := range frames {
		cx, cy := (i%cols)*thumbW, (i/cols)*cellH
		thumb := resizeBox(src, thumbW, thumbH)
		draw.Draw(sheet, image.Rect(cx, cy, cx+thumbW, cy+thumbH), thumb, image.Point{}, draw.Src)
		draw.Draw(sheet, image.Rect(cx, cy+thumbH, cx+thumbW, cy+cellH),
			&image.Uniform{color.RGBA{12, 14, 20, 255}}, image.Point{}, draw.Src)

		label := fmt.Sprintf("#%02d", metas[i].Index)
		if spec.ShowTime {
			label = fmt.Sprintf("#%02d %s +%dms", metas[i].Index, metas[i].Timestamp, metas[i].OffsetMs)
		}
		drawText(sheet, label, cx+3, cy+thumbH+3, scale, color.RGBA{225, 234, 248, 255}, maxX, maxY)
	}

	enc, err := EncodeImage(sheet, spec.Format, spec.Quality, png.BestSpeed)
	if err != nil {
		return nil, fmt.Errorf("encode frame sheet failed: %v", err)
	}
	return &FrameSheet{
		ImageBase64: enc.B64,
		Mime:        enc.Mime,
		Width:       maxX,
		Height:      maxY,
		ThumbW:      thumbW,
		ThumbH:      thumbH,
		Cols:        cols,
		Rows:        rows,
		Frames:      metas,
		Region:      regionDesc,
	}, nil
}

// resizeBox 用 box-average 下采样（比最近邻更平滑）。对 *image.RGBA 走快速路径。
func resizeBox(src image.Image, w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw < 1 || sh < 1 {
		return dst
	}

	if rgba, ok := src.(*image.RGBA); ok {
		for y := 0; y < h; y++ {
			y0 := b.Min.Y + y*sh/h
			y1 := b.Min.Y + (y+1)*sh/h
			if y1 <= y0 {
				y1 = y0 + 1
			}
			if y1 > b.Max.Y {
				y1 = b.Max.Y
			}
			for x := 0; x < w; x++ {
				x0 := b.Min.X + x*sw/w
				x1 := b.Min.X + (x+1)*sw/w
				if x1 <= x0 {
					x1 = x0 + 1
				}
				if x1 > b.Max.X {
					x1 = b.Max.X
				}
				var r, g, bl uint64
				n := 0
				for yy := y0; yy < y1; yy++ {
					for xx := x0; xx < x1; xx++ {
						i := rgba.PixOffset(xx, yy)
						r += uint64(rgba.Pix[i])
						g += uint64(rgba.Pix[i+1])
						bl += uint64(rgba.Pix[i+2])
						n++
					}
				}
				if n == 0 {
					n = 1
				}
				o := dst.PixOffset(x, y)
				dst.Pix[o] = uint8(r / uint64(n))
				dst.Pix[o+1] = uint8(g / uint64(n))
				dst.Pix[o+2] = uint8(bl / uint64(n))
				dst.Pix[o+3] = 255
			}
		}
		return dst
	}

	// 通用回退路径（理论上本项目截图始终走上面的 *image.RGBA 分支）
	for y := 0; y < h; y++ {
		y0 := b.Min.Y + y*sh/h
		y1 := b.Min.Y + (y+1)*sh/h
		if y1 <= y0 {
			y1 = y0 + 1
		}
		if y1 > b.Max.Y {
			y1 = b.Max.Y
		}
		for x := 0; x < w; x++ {
			x0 := b.Min.X + x*sw/w
			x1 := b.Min.X + (x+1)*sw/w
			if x1 <= x0 {
				x1 = x0 + 1
			}
			if x1 > b.Max.X {
				x1 = b.Max.X
			}
			var r, g, bl uint64
			n := 0
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					c := color.NRGBAModel.Convert(src.At(xx, yy)).(color.NRGBA)
					r += uint64(c.R)
					g += uint64(c.G)
					bl += uint64(c.B)
					n++
				}
			}
			if n == 0 {
				n = 1
			}
			o := dst.PixOffset(x, y)
			dst.Pix[o] = uint8(r / uint64(n))
			dst.Pix[o+1] = uint8(g / uint64(n))
			dst.Pix[o+2] = uint8(bl / uint64(n))
			dst.Pix[o+3] = 255
		}
	}
	return dst
}

// 5x7 点阵字模：只覆盖时间帧戳需要的字符，避免引入 x/image/font 依赖。
var glyph5x7 = map[rune][7]string{
	'0': {".###.", "#...#", "#..##", "#.#.#", "##..#", "#...#", ".###."},
	'1': {"..#..", ".##..", "..#..", "..#..", "..#..", "..#..", ".###."},
	'2': {".###.", "#...#", "....#", "...#.", "..#..", ".#...", "#####"},
	'3': {"#####", "...#.", "..#..", "...#.", "....#", "#...#", ".###."},
	'4': {"...#.", "..##.", ".#.#.", "#..#.", "#####", "...#.", "...#."},
	'5': {"#####", "#....", "####.", "....#", "....#", "#...#", ".###."},
	'6': {"..##.", ".#...", "#....", "####.", "#...#", "#...#", ".###."},
	'7': {"#####", "....#", "...#.", "..#..", ".#...", ".#...", ".#..."},
	'8': {".###.", "#...#", "#...#", ".###.", "#...#", "#...#", ".###."},
	'9': {".###.", "#...#", "#...#", ".####", "....#", "...#.", ".##.."},
	':': {".....", "..#..", "..#..", ".....", "..#..", "..#..", "....."},
	'.': {".....", ".....", ".....", ".....", ".....", "..##.", "..##."},
	'+': {".....", "..#..", "..#..", "#####", "..#..", "..#..", "....."},
	'-': {".....", ".....", ".....", "#####", ".....", ".....", "....."},
	'#': {".#.#.", ".#.#.", "#####", ".#.#.", "#####", ".#.#.", ".#.#."},
	' ': {".....", ".....", ".....", ".....", ".....", ".....", "....."},
	's': {".....", ".....", ".####", "#....", ".###.", "....#", "####."},
	'm': {".....", ".....", "##.#.", "#.#.#", "#.#.#", "#.#.#", "#.#.#"},
	'?': {".###.", "#...#", "....#", "...#.", "..#..", ".....", "..#.."},
}

func fillRect(dst *image.RGBA, x, y, w, h int, col color.RGBA, maxX, maxY int) {
	for yy := y; yy < y+h; yy++ {
		if yy < 0 || yy >= maxY {
			continue
		}
		for xx := x; xx < x+w; xx++ {
			if xx < 0 || xx >= maxX {
				continue
			}
			dst.SetRGBA(xx, yy, col)
		}
	}
}

func drawText(dst *image.RGBA, text string, x, y, scale int, col color.RGBA, maxX, maxY int) {
	pen := x
	for _, ch := range text {
		g, ok := glyph5x7[ch]
		if !ok {
			g = glyph5x7['?']
		}
		for row := 0; row < 7; row++ {
			for c := 0; c < 5 && c < len(g[row]); c++ {
				if g[row][c] == '#' {
					fillRect(dst, pen+c*scale, y+row*scale, scale, scale, col, maxX, maxY)
				}
			}
		}
		pen += 6 * scale
		if pen > maxX {
			break
		}
	}
}

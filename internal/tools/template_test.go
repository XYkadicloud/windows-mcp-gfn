package tools

import (
	"image"
	"image/color"
	"testing"
)

// 纯内存测试：不发任何输入、不开窗口，只验证模板匹配算法本身。
func TestMatchTemplateSynthetic(t *testing.T) {
	bg := color.RGBA{245, 245, 245, 255}
	fg := color.RGBA{20, 20, 20, 255}
	screen := image.NewRGBA(image.Rect(0, 0, 240, 180))
	for y := 0; y < 180; y++ {
		for x := 0; x < 240; x++ {
			screen.Set(x, y, bg)
		}
	}
	const tx, ty, tw, th = 70, 45, 32, 28
	// 模板必须有纹理：纯色块的 NCC 分母为 0，匹配算法会正常返回 0。
	for y := ty; y < ty+th; y++ {
		for x := tx; x < tx+tw; x++ {
			if (x+y)%8 < 4 {
				screen.Set(x, y, fg)
			} else {
				screen.Set(x, y, color.RGBA{180, 180, 180, 255})
			}
		}
	}
	// 再加一个干扰块，确认能区分位置
	for y := 120; y < 140; y++ {
		for x := 20; x < 45; x++ {
			screen.Set(x, y, fg)
		}
	}
	tpl := screen.SubImage(image.Rect(tx, ty, tx+tw, ty+th))

	matches, best, err := matchTemplate(screen, tpl, 0.9, 5)
	if err != nil {
		t.Fatalf("matchTemplate error: %v", err)
	}
	if best < 0.9 {
		t.Fatalf("best correlation too low: %.3f", best)
	}
	if len(matches) == 0 {
		t.Fatal("no matches returned")
	}
	m := matches[0]
	if abs(m.X-tx) > 2 || abs(m.Y-ty) > 2 {
		t.Fatalf("wrong location: got (%d,%d), want near (%d,%d)", m.X, m.Y, tx, ty)
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

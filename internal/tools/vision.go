package tools

import "image"

// 这些是轻量的画面“指纹”，只用于判断画面有没有变化 / 区域是不是废图，
// 不做 OCR，也不把内容发给模型。16x16 灰度对 UI 点击和加载状态足够敏感，
// 单次比较只需 256 字节。
func imageSignature(img image.Image) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	sig := make([]byte, 256)
	if w <= 0 || h <= 0 {
		return sig
	}
	for y := 0; y < 16; y++ {
		sy := b.Min.Y + y*h/16
		for x := 0; x < 16; x++ {
			sx := b.Min.X + x*w/16
			r, g, bl, _ := img.At(sx, sy).RGBA()
			sig[y*16+x] = byte((r>>10 + g>>10 + bl>>10) / 3)
		}
	}
	return sig
}

func meanAbsDiff(a, b []byte) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return -1
	}
	var sum uint64
	for i := range a {
		d := int(a[i]) - int(b[i])
		if d < 0 {
			d = -d
		}
		sum += uint64(d)
	}
	return float64(sum) / float64(len(a))
}

// imageVariance 用亮度方差判断截图区域是不是“内容太少”。
// 纯色块、被裁废的区域方差接近 0。
func imageVariance(img image.Image) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	stepX, stepY := w/32, h/32
	if stepX < 1 {
		stepX = 1
	}
	if stepY < 1 {
		stepY = 1
	}
	var sum, sum2 float64
	n := 0
	for y := b.Min.Y; y < b.Max.Y; y += stepY {
		for x := b.Min.X; x < b.Max.X; x += stepX {
			r, g, bl, _ := img.At(x, y).RGBA()
			v := float64(r>>10+g>>10+bl>>10) / 3
			sum += v
			sum2 += v * v
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sum2/float64(n) - (sum/float64(n))*(sum/float64(n))
}

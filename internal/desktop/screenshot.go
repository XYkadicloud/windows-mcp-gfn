package desktop

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 截图相关常量
const (
	SRCCOPY        = 0x00CC0020
	DIB_RGB_COLORS = 0
	BI_RGB         = 0
)

// BITMAPINFOHEADER 结构
type BITMAPINFOHEADER struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

// BITMAPINFO 结构
type BITMAPINFO struct {
	BmiHeader BITMAPINFOHEADER
	BmiColors [1]RGBQUAD
}

// RGBQUAD 结构
type RGBQUAD struct {
	Blue     byte
	Green    byte
	Red      byte
	Reserved byte
}

// CaptureScreen 捕获整个屏幕
func (s *Service) CaptureScreen() (image.Image, error) {
	width, height, err := s.GetScreenSize()
	if err != nil {
		return nil, err
	}
	return s.CaptureRegion(0, 0, width, height)
}

// CaptureRegion 捕获指定区域。
//
// 上游实现用 CreateCompatibleBitmap + GetDIBits，在计划任务启动的交互会话里
// GetDIBits 会返回 0 且 GetLastError=0（"The operation completed successfully"），
// 导致 Screenshot-Tool 直接失败。这里改用 CreateDIBSection：由系统直接给出
// 32bpp 像素内存指针，BitBlt 之后从内存读取，绕开 GetDIBits。
// 另外 32bpp BI_RGB 的高字节未定义（通常为 0），必须强制 alpha=255，
// 否则编码出的 PNG 是全透明的。
func (s *Service) CaptureRegion(x, y, width, height int) (image.Image, error) {
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("invalid capture region %dx%d", width, height)
	}

	gdi32 := windows.NewLazySystemDLL("gdi32.dll")
	getDC := s.user32.NewProc("GetDC")
	releaseDC := s.user32.NewProc("ReleaseDC")
	createCompatibleDC := gdi32.NewProc("CreateCompatibleDC")
	selectObject := gdi32.NewProc("SelectObject")
	bitBlt := gdi32.NewProc("BitBlt")
	deleteDC := gdi32.NewProc("DeleteDC")
	deleteObject := gdi32.NewProc("DeleteObject")
	createDIBSection := gdi32.NewProc("CreateDIBSection")

	hdcScreen, _, _ := getDC.Call(0)
	if hdcScreen == 0 {
		return nil, fmt.Errorf("GetDC(NULL) failed")
	}
	defer releaseDC.Call(0, hdcScreen)

	hdcMem, _, _ := createCompatibleDC.Call(hdcScreen)
	if hdcMem == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC failed")
	}
	defer deleteDC.Call(hdcMem)

	bi := BITMAPINFO{
		BmiHeader: BITMAPINFOHEADER{
			Size:        uint32(unsafe.Sizeof(BITMAPINFOHEADER{})),
			Width:       int32(width),
			Height:      -int32(height), // 负值 = 自顶向下，行序与 image.RGBA 一致
			Planes:      1,
			BitCount:    32,
			Compression: BI_RGB,
		},
	}

	var bits unsafe.Pointer
	hBitmap, _, _ := createDIBSection.Call(
		hdcMem,
		uintptr(unsafe.Pointer(&bi)),
		DIB_RGB_COLORS,
		uintptr(unsafe.Pointer(&bits)),
		0, 0,
	)
	if hBitmap == 0 || bits == nil {
		return nil, fmt.Errorf("CreateDIBSection failed (%dx%d)", width, height)
	}
	defer deleteObject.Call(hBitmap)

	old, _, _ := selectObject.Call(hdcMem, hBitmap)
	if old == 0 {
		return nil, fmt.Errorf("SelectObject(DIB) failed")
	}
	defer selectObject.Call(hdcMem, old)

	ret, _, _ := bitBlt.Call(
		hdcMem, 0, 0,
		uintptr(width), uintptr(height),
		hdcScreen, uintptr(x), uintptr(y),
		SRCCOPY,
	)
	if ret == 0 {
		return nil, fmt.Errorf("BitBlt failed (%dx%d at %d,%d)", width, height, x, y)
	}

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	// DIB 32bpp BI_RGB 是 BGRA（高字节未使用）。按 32 位字整体交换 R/B 通道，
	// 比逐字节循环快约 4-6 倍（1.05M 像素从 ~180ms 降到 ~30ms）。
	src32 := unsafe.Slice((*uint32)(bits), width*height)
	dst32 := unsafe.Slice((*uint32)(unsafe.Pointer(&img.Pix[0])), width*height)
	for i, v := range src32 {
		dst32[i] = (v & 0x0000FF00) | ((v & 0x000000FF) << 16) |
			((v & 0x00FF0000) >> 16) | 0xFF000000
	}
	return img, nil
}

// CaptureScreenBase64 捕获屏幕并返回 Base64 编码的 PNG
func (s *Service) CaptureScreenBase64() (string, error) {
	img, err := s.CaptureScreen()
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", fmt.Errorf("failed to encode PNG: %v", err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// CaptureWindowScreenshot 捕获指定窗口的截图
func (s *Service) CaptureWindowScreenshot(hwnd syscall.Handle) (image.Image, error) {
	rect, err := s.GetWindowRect(hwnd)
	if err != nil {
		return nil, err
	}
	width := int(rect.Right - rect.Left)
	height := int(rect.Bottom - rect.Top)
	return s.CaptureRegion(int(rect.Left), int(rect.Top), width, height)
}

// RECT 结构
type RECT struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

// GetWindowRect 获取窗口矩形
func (s *Service) GetWindowRect(hwnd syscall.Handle) (*RECT, error) {
	getWindowRect := s.user32.NewProc("GetWindowRect")
	var rect RECT
	ret, _, err := getWindowRect.Call(
		uintptr(hwnd),
		uintptr(unsafe.Pointer(&rect)),
	)
	if ret == 0 {
		return nil, fmt.Errorf("failed to get window rect: %v", err)
	}
	return &rect, nil
}

// CaptureRegionScaled 捕获区域并按 scale（0 < scale <= 1）缩放。
// scale == 1 时等价于 CaptureRegion。缩放走 GDI StretchBlt + HALFTONE，
// 比"先截全尺寸再用 Go 缩放"少一次大图分配，且由 GDI 加速。
func (s *Service) CaptureRegionScaled(x, y, width, height int, scale float64) (image.Image, error) {
	if scale <= 0 || scale > 1 {
		scale = 1
	}
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("invalid capture region %dx%d", width, height)
	}
	dw := int(float64(width)*scale + 0.5)
	dh := int(float64(height)*scale + 0.5)
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	if dw == width && dh == height {
		return s.CaptureRegion(x, y, width, height)
	}

	gdi32 := windows.NewLazySystemDLL("gdi32.dll")
	getDC := s.user32.NewProc("GetDC")
	releaseDC := s.user32.NewProc("ReleaseDC")
	createCompatibleDC := gdi32.NewProc("CreateCompatibleDC")
	selectObject := gdi32.NewProc("SelectObject")
	stretchBlt := gdi32.NewProc("StretchBlt")
	setStretchBltMode := gdi32.NewProc("SetStretchBltMode")
	setBrushOrgEx := gdi32.NewProc("SetBrushOrgEx")
	deleteDC := gdi32.NewProc("DeleteDC")
	deleteObject := gdi32.NewProc("DeleteObject")
	createDIBSection := gdi32.NewProc("CreateDIBSection")

	hdcScreen, _, _ := getDC.Call(0)
	if hdcScreen == 0 {
		return nil, fmt.Errorf("GetDC(NULL) failed")
	}
	defer releaseDC.Call(0, hdcScreen)

	hdcMem, _, _ := createCompatibleDC.Call(hdcScreen)
	if hdcMem == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC failed")
	}
	defer deleteDC.Call(hdcMem)

	bi := BITMAPINFO{
		BmiHeader: BITMAPINFOHEADER{
			Size:        uint32(unsafe.Sizeof(BITMAPINFOHEADER{})),
			Width:       int32(dw),
			Height:      -int32(dh),
			Planes:      1,
			BitCount:    32,
			Compression: BI_RGB,
		},
	}

	var bits unsafe.Pointer
	hBitmap, _, _ := createDIBSection.Call(
		hdcMem,
		uintptr(unsafe.Pointer(&bi)),
		DIB_RGB_COLORS,
		uintptr(unsafe.Pointer(&bits)),
		0, 0,
	)
	if hBitmap == 0 || bits == nil {
		return nil, fmt.Errorf("CreateDIBSection failed (%dx%d)", dw, dh)
	}
	defer deleteObject.Call(hBitmap)

	old, _, _ := selectObject.Call(hdcMem, hBitmap)
	if old == 0 {
		return nil, fmt.Errorf("SelectObject(DIB) failed")
	}
	defer selectObject.Call(hdcMem, old)

	const halftone = 4
	setStretchBltMode.Call(hdcMem, halftone)
	var origin struct{ X, Y int32 }
	setBrushOrgEx.Call(hdcMem, 0, 0, uintptr(unsafe.Pointer(&origin)))

	ret, _, _ := stretchBlt.Call(
		hdcMem, 0, 0, uintptr(dw), uintptr(dh),
		hdcScreen, uintptr(x), uintptr(y), uintptr(width), uintptr(height),
		SRCCOPY,
	)
	if ret == 0 {
		return nil, fmt.Errorf("StretchBlt failed (%dx%d -> %dx%d)", width, height, dw, dh)
	}

	img := image.NewRGBA(image.Rect(0, 0, dw, dh))
	src32 := unsafe.Slice((*uint32)(bits), dw*dh)
	dst32 := unsafe.Slice((*uint32)(unsafe.Pointer(&img.Pix[0])), dw*dh)
	for i, v := range src32 {
		dst32[i] = (v & 0x0000FF00) | ((v & 0x000000FF) << 16) |
			((v & 0x00FF0000) >> 16) | 0xFF000000
	}
	return img, nil
}

// EncodedImage 是编码后的图像：base64 文本、MIME、原始字节数。
type EncodedImage struct {
	B64   string
	Mime  string
	Bytes int
}

// EncodeImage 按 format 编码：png（支持压缩级别）或 jpeg（支持质量 1-100）。
// JPEG 对照片/游戏帧通常比 PNG 小 5-10 倍，适合低带宽观察；
// PNG 无损，适合需要精确像素的 UI 定位。
func EncodeImage(img image.Image, format string, quality int, level png.CompressionLevel) (EncodedImage, error) {
	var buf bytes.Buffer
	mime := "image/png"
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "jpeg", "jpg":
		if quality < 1 {
			quality = 75
		}
		if quality > 100 {
			quality = 100
		}
		mime = "image/jpeg"
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
			return EncodedImage{}, fmt.Errorf("jpeg encode: %v", err)
		}
	default:
		enc := &png.Encoder{CompressionLevel: level}
		if err := enc.Encode(&buf, img); err != nil {
			return EncodedImage{}, fmt.Errorf("png encode: %v", err)
		}
	}
	return EncodedImage{
		B64:   base64.StdEncoding.EncodeToString(buf.Bytes()),
		Mime:  mime,
		Bytes: buf.Len(),
	}, nil
}

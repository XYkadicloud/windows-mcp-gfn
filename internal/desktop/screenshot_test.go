package desktop

import (
	"image"
	"testing"
)

func TestCaptureScreen(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping screenshot test in short mode")
	}

	service := NewService()
	img, err := service.CaptureScreen()

	if err != nil {
		t.Fatalf("Failed to capture screen: %v", err)
	}

	if img == nil {
		t.Fatal("Screenshot is nil")
	}

	bounds := img.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		t.Errorf("Invalid screenshot dimensions: %dx%d", bounds.Dx(), bounds.Dy())
	}

	t.Logf("Screenshot captured: %dx%d", bounds.Dx(), bounds.Dy())
}

func TestCaptureRegion(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping screenshot test in short mode")
	}

	service := NewService()

	// 捕获 100x100 的区域
	img, err := service.CaptureRegion(0, 0, 100, 100)

	if err != nil {
		t.Fatalf("Failed to capture region: %v", err)
	}

	bounds := img.Bounds()
	if bounds.Dx() != 100 || bounds.Dy() != 100 {
		t.Errorf("Region size mismatch. Expected 100x100, got %dx%d",
			bounds.Dx(), bounds.Dy())
	}
}

func TestCaptureScreenBase64(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping screenshot test in short mode")
	}

	service := NewService()
	encoded, err := service.CaptureScreenBase64()

	if err != nil {
		t.Fatalf("Failed to capture and encode screenshot: %v", err)
	}

	if len(encoded) == 0 {
		t.Error("Encoded screenshot is empty")
	}

	t.Logf("Screenshot encoded, length: %d bytes", len(encoded))
}

func TestScreenshotPixelFormat(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping screenshot test in short mode")
	}

	service := NewService()
	img, err := service.CaptureRegion(0, 0, 10, 10)

	if err != nil {
		t.Fatalf("Failed to capture region: %v", err)
	}

	// 检查图像类型
	_, ok := img.(*image.RGBA)
	if !ok {
		t.Error("Screenshot is not RGBA format")
	}

	// 验证像素可访问
	rgba := img.(*image.RGBA)
	if len(rgba.Pix) == 0 {
		t.Error("Screenshot pixel data is empty")
	}
}

func BenchmarkCaptureScreen(b *testing.B) {
	service := NewService()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = service.CaptureScreen()
	}
}

func BenchmarkCaptureRegion(b *testing.B) {
	service := NewService()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = service.CaptureRegion(0, 0, 100, 100)
	}
}

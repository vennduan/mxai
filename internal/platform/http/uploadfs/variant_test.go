package uploadfs

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// encodeJPEG 生成指定宽高的 JPEG（纯色渐变，保证压缩后仍可解码）。
func encodeJPEG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{uint8(x % 255), uint8(y % 255), uint8((x * y) % 255), 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

// encodePNG 生成指定宽高的 PNG。
func encodePNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{uint8(x % 255), uint8(y % 255), uint8((x * y) % 255), 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

// newImageHandler 造一个带真实图片的 uploads 目录。
// names 的 key 是文件名，value 是图片字节。
func newImageHandler(t *testing.T, names map[string][]byte) *Handler {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "product", "2026", "12"), 0o755); err != nil {
		t.Fatalf("create uploads dir: %v", err)
	}
	for name, body := range names {
		path := filepath.Join(root, "product", "2026", "12", name)
		if err := os.WriteFile(path, body, 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return New(root)
}

// imageWidth 解码响应体，返回图片实际宽度。
func imageWidth(t *testing.T, body []byte) int {
	t.Helper()
	decoded, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("decode response image: %v", err)
	}
	return decoded.Bounds().Dx()
}

// TestDerivedVariantServesMissingTier 核心回归（item 528）：
// 原图存在但档位文件不存在时，必须补派生并返回 200，不能 404。
//
// 反面证据：删掉 serveDerivedVariant 后这条测试红（GET /…-480.jpg → 404）。
func TestDerivedVariantServesMissingTier(t *testing.T) {
	h := newImageHandler(t, map[string][]byte{"small.jpg": encodeJPEG(t, 400, 300)})

	for _, width := range []int{480, 960, 1600} {
		target := fmt.Sprintf("/product/2026/12/small-%d.jpg", width)
		recorder := request(t, h, http.MethodGet, target, nil)

		if recorder.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200 (档位必须存在)", target, recorder.Code)
		}
		if got := recorder.Header().Get("Content-Type"); got != "image/jpeg" {
			t.Errorf("%s Content-Type = %q, want image/jpeg", target, got)
		}
		if got := recorder.Header().Values("Cache-Control"); len(got) != 1 || got[0] != CacheControl {
			t.Errorf("%s Cache-Control = %v, want [%q]", target, got, CacheControl)
		}
		if recorder.Header().Get("ETag") == "" {
			t.Errorf("%s must carry ETag", target)
		}
		// 不放大：目标宽度超过原图宽度时用原图本身（400px）。
		if got := imageWidth(t, recorder.Body.Bytes()); got != 400 {
			t.Errorf("%s width = %d, want 400 (不得放大)", target, got)
		}
	}
}

// TestDerivedVariantScalesDown 目标宽度小于原图时按比例缩小。
func TestDerivedVariantScalesDown(t *testing.T) {
	h := newImageHandler(t, map[string][]byte{"wide.jpg": encodeJPEG(t, 1200, 900)})

	recorder := request(t, h, http.MethodGet, "/product/2026/12/wide-960.jpg", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if got := imageWidth(t, recorder.Body.Bytes()); got != 960 {
		t.Errorf("width = %d, want 960", got)
	}
}

// TestDerivedVariantCachesToDisk 补派生结果要落盘：下次请求直接命中文件。
func TestDerivedVariantCachesToDisk(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "product"), 0o755); err != nil {
		t.Fatalf("create dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "product", "a.jpg"), encodeJPEG(t, 400, 300), 0o644); err != nil {
		t.Fatalf("write original: %v", err)
	}
	h := New(root)

	recorder := request(t, h, http.MethodGet, "/product/a-480.jpg", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	cached := filepath.Join(root, "product", "a-480.jpg")
	if _, err := os.Stat(cached); err != nil {
		t.Fatalf("tier must be cached on disk: %v", err)
	}
	// 第二次请求应直接命中缓存文件（内容一致）。
	second := request(t, h, http.MethodGet, "/product/a-480.jpg", nil)
	if second.Code != http.StatusOK {
		t.Fatalf("second status = %d, want 200", second.Code)
	}
	if !bytes.Equal(recorder.Body.Bytes(), second.Body.Bytes()) {
		t.Error("cached tier must serve identical bytes")
	}
}

// TestDerivedVariantRejectsUnknownWidth 档位目录之外的宽度不补派生（保持 404）。
func TestDerivedVariantRejectsUnknownWidth(t *testing.T) {
	h := newImageHandler(t, map[string][]byte{"small.jpg": encodeJPEG(t, 400, 300)})

	for _, target := range []string{
		"/product/2026/12/small-2000.jpg", // 不在档位目录内
		"/product/2026/12/small-0.jpg",    // 非法宽度
		"/product/2026/12/small-abc.jpg",  // 非数字
	} {
		recorder := request(t, h, http.MethodGet, target, nil)
		if recorder.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", target, recorder.Code)
		}
		if got := recorder.Header().Values("Cache-Control"); len(got) != 0 {
			t.Errorf("%s 404 must not set Cache-Control, got %v", target, got)
		}
	}
}

// TestDerivedVariantRejectsNonDerivableSource 不可派生的格式（webp/gif）不补派生。
func TestDerivedVariantRejectsNonDerivableSource(t *testing.T) {
	h := newImageHandler(t, map[string][]byte{"icon.webp": []byte("webp-bytes")})

	recorder := request(t, h, http.MethodGet, "/product/2026/12/icon-480.webp", nil)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}
}

// TestDerivedVariantRejectsTierOfTier 只能从原图派生，不能从档位派生档位。
func TestDerivedVariantRejectsTierOfTier(t *testing.T) {
	h := newImageHandler(t, map[string][]byte{"a-480.jpg": encodeJPEG(t, 400, 300)})

	recorder := request(t, h, http.MethodGet, "/product/2026/12/a-480-960.jpg", nil)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}
}

// TestDerivedVariantNeedsOriginal 没有原图就没有档位。
func TestDerivedVariantNeedsOriginal(t *testing.T) {
	h := newImageHandler(t, nil)

	recorder := request(t, h, http.MethodGet, "/product/2026/12/missing-480.jpg", nil)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}
}

// TestDerivedVariantKeepsPNGFormat .png 原图的档位仍是 PNG（前端按后缀推导地址）。
func TestDerivedVariantKeepsPNGFormat(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "product"), 0o755); err != nil {
		t.Fatalf("create dir: %v", err)
	}
	pngBytes := encodePNG(t, 1200, 900)
	if err := os.WriteFile(filepath.Join(root, "product", "logo.png"), pngBytes, 0o644); err != nil {
		t.Fatalf("write original: %v", err)
	}
	h := New(root)

	recorder := request(t, h, http.MethodGet, "/product/logo-960.png", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); got != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", got)
	}
	if got := imageWidth(t, recorder.Body.Bytes()); got != 960 {
		t.Errorf("width = %d, want 960", got)
	}
}

package uploadfs

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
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

// craftPNGHeader 生成一个只有 PNG 签名与 IHDR 块的字节流：
// 宽高可以任意指定（模拟「小文件大尺寸」的超大图），
// 但没有 IDAT 像素数据，因此 image.Decode 一定失败，
// 只有 image.DecodeConfig（只读图片头）能读出宽高。
func craftPNGHeader(t *testing.T, width, height int) []byte {
	t.Helper()
	var buf bytes.Buffer
	buf.Write([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a})

	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], uint32(width))
	binary.BigEndian.PutUint32(ihdr[4:8], uint32(height))
	ihdr[8] = 8 // bit depth
	ihdr[9] = 2 // color type: truecolor
	writePNGChunk(&buf, "IHDR", ihdr)
	return buf.Bytes()
}

func writePNGChunk(buf *bytes.Buffer, chunkType string, data []byte) {
	length := make([]byte, 4)
	binary.BigEndian.PutUint32(length, uint32(len(data)))
	buf.Write(length)
	buf.Write([]byte(chunkType))
	buf.Write(data)

	sum := crc32.ChecksumIEEE(append([]byte(chunkType), data...))
	crc := make([]byte, 4)
	binary.BigEndian.PutUint32(crc, sum)
	buf.Write(crc)
}

// TestDerivedVariantServesOriginalWhenPixelBudgetExceeded 超像素上限时（item 862）：
// 不解码，直接回原图字节并返回 200——降级路径必须保留，前端才不会拿到 404。
//
// 反面证据：删掉 ErrPixelLimitExceeded 分支后这条测试红（状态变成 404）。
func TestDerivedVariantServesOriginalWhenPixelBudgetExceeded(t *testing.T) {
	original := craftPNGHeader(t, 12000, 9000)
	h := newImageHandler(t, map[string][]byte{"huge.png": original})

	recorder := request(t, h, http.MethodGet, "/product/2026/12/huge-480.png", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200（超限时回原图字节，不许 404）", recorder.Code)
	}
	if !bytes.Equal(recorder.Body.Bytes(), original) {
		t.Error("超限时必须原样回原图字节")
	}
	// 不落盘缓存：缓存一份超大原图等于把内存/磁盘问题挪到别处。
	if _, err := os.Stat(filepath.Join(h.rootPath, "product", "2026", "12", "huge-480.png")); err == nil {
		t.Error("超限时不得把原图写成档位缓存文件")
	}
}

// TestDerivedVariantRejectsCorruptOriginal 损坏/非图片原图：无法派生，回 404。
func TestDerivedVariantRejectsCorruptOriginal(t *testing.T) {
	h := newImageHandler(t, map[string][]byte{"broken.jpg": []byte("not-an-image")})

	recorder := request(t, h, http.MethodGet, "/product/2026/12/broken-480.jpg", nil)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}
	if got := recorder.Header().Values("Cache-Control"); len(got) != 0 {
		t.Errorf("404 must not set Cache-Control, got %v", got)
	}
}

// TestDerivedVariantPixelBudgetMatrix 对立场景矩阵（item 862）：
// 每种输入的返回码与「是否真的解码」都被钉死，防止以后有人把上限判断挪到解码之后。
//
//	场景              原图                 请求            返回码  是否派生/回原图
//	正常小图          480×480 JPEG        …-480.jpg       200     不放大 → 回原图字节
//	正常大图          4000×3000 JPEG      …-480.jpg       200     派生为 480px 宽
//	超大图            12000×9000 PNG 头   …-480.png       200     超上限 → 不解码，回原图字节
//	非图片/损坏文件   乱码 / 截断 JPEG    …-480.jpg       404     派生失败
func TestDerivedVariantPixelBudgetMatrix(t *testing.T) {
	small := encodeJPEG(t, 480, 480)
	large := encodeJPEG(t, 4000, 3000)
	oversized := craftPNGHeader(t, 12000, 9000)
	corrupt := []byte("not-an-image")

	cases := []struct {
		name       string
		original   string
		body       []byte
		target     string
		wantStatus int
		wantSame   bool // 响应字节与原图逐字节相同（= 回原图字节）
		decodable  bool // 响应体本身是不是可解码图片（超大图样本只有 PNG 头，不可解码）
	}{
		{name: "正常小图 480x480", original: "small.jpg", body: small, target: "/product/2026/12/small-480.jpg", wantStatus: 200, wantSame: true, decodable: true},
		{name: "正常大图 4000x3000", original: "large.jpg", body: large, target: "/product/2026/12/large-480.jpg", wantStatus: 200, wantSame: false, decodable: true},
		{name: "超大图 12000x9000", original: "huge.png", body: oversized, target: "/product/2026/12/huge-480.png", wantStatus: 200, wantSame: true},
		{name: "损坏/非图片", original: "broken.jpg", body: corrupt, target: "/product/2026/12/broken-480.jpg", wantStatus: 404},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newImageHandler(t, map[string][]byte{tc.original: tc.body})
			recorder := request(t, h, http.MethodGet, tc.target, nil)

			if recorder.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", recorder.Code, tc.wantStatus)
			}
			same := bytes.Equal(recorder.Body.Bytes(), tc.body)
			if same != tc.wantSame {
				t.Errorf("回原图字节 = %v, want %v", same, tc.wantSame)
			}
			width := 0
			if recorder.Code == 200 && tc.decodable {
				width = imageWidth(t, recorder.Body.Bytes())
			}
			t.Logf("场景=%s 返回码=%d 回原图字节=%v 响应宽度=%d", tc.name, recorder.Code, same, width)
		})
	}
}

// TestDerivedVariantDoesNotUpscale1200To1600 覆盖 item 528 的核心尺寸段（1200–1599px 原图）：
//
// 上传期 DeriveTiers 跳过宽于原图的档位（1200px 图只派生 480/960），
// 详情页固定请求 1600 档 ⇒ 该尺寸段的 1600 档请求原先必然 404。
// 现在由请求期补派生：必须 200，且**不得放大**——回原图字节本身（宽度仍是 1200）。
//
// 反面证据（两条变异都必须让本用例红）：
// ① 去掉 imagevariant.RenderTier 的「width >= srcWidth 直接回原图」分支（改成放大到 1600）⇒ 响应宽度变 1600、字节不再等于原图 ⇒ 红。
// ② 删掉 uploadfs.Handler.serveDerivedVariant（不回落到 http.NotFound）⇒ 状态变 404 ⇒ 红。
func TestDerivedVariantDoesNotUpscale1200To1600(t *testing.T) {
	original := encodeJPEG(t, 1200, 900)
	h := newImageHandler(t, map[string][]byte{"wide.jpg": original})

	target := "/product/2026/12/wide-1600.jpg"
	recorder := request(t, h, http.MethodGet, target, nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("%s status = %d, want 200（1200px 原图请求 1600 档不得 404）", target, recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); got != "image/jpeg" {
		t.Errorf("Content-Type = %q, want image/jpeg", got)
	}
	if got := recorder.Header().Values("Cache-Control"); len(got) != 1 || got[0] != CacheControl {
		t.Errorf("Cache-Control = %v, want [%q]", got, CacheControl)
	}
	if recorder.Header().Get("ETag") == "" {
		t.Error("must carry ETag")
	}
	// 不放大：1600 > 1200 ⇒ 回原图字节本身，响应宽度仍是 1200。
	if got := imageWidth(t, recorder.Body.Bytes()); got != 1200 {
		t.Errorf("width = %d, want 1200（不得放大到 1600）", got)
	}
	if !bytes.Equal(recorder.Body.Bytes(), original) {
		t.Error("响应字节必须与原图逐字节相同（回原图本身，不重新编码）")
	}
}

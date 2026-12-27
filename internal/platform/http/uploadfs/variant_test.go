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
	h := newImageHandler(t, map[string][]byte{"wide.jpg": encodeJPEG(t, 1200, 900)})

	for _, width := range []int{480, 960} {
		target := fmt.Sprintf("/product/2026/12/wide-%d.jpg", width)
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
		if got := imageWidth(t, recorder.Body.Bytes()); got != width {
			t.Errorf("%s width = %d, want %d", target, got, width)
		}
	}
}

// encodePalettePNG 生成一张调色板 PNG：原图极小，派生档位反而更大。
func encodePalettePNG(t *testing.T, size int) []byte {
	t.Helper()
	palette := image.NewPaletted(image.Rect(0, 0, size, size), color.Palette{
		color.RGBA{18, 26, 42, 255}, color.RGBA{30, 36, 50, 255},
		color.RGBA{58, 66, 82, 255}, color.RGBA{222, 226, 232, 255},
	})
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			index := uint8(0)
			if x+2*y < size {
				index = 1
			}
			dx, dy := x-size/2, y-size/3
			if dx*dx+dy*dy <= (size/3)*(size/3) {
				index = 2
			}
			palette.SetColorIndex(x, y, index)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, palette); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

// TestDerivedVariantRejectsTierNotSmaller 派生出来不比原图小的档位不提供（item 509 决定一）：
//
// 浏览器按宽度挑档时，若为「更窄的尺寸」挑到一个反而更大的文件就是纯浪费。
// 因此这一档要 404（前端收到失败会去掉 srcset、回落原图），而且不落盘缓存。
//
// 反面证据：把 imagevariant.RenderTier 的 tierIsSmaller 判断去掉 ⇒ 本用例红（状态变 200）。
func TestDerivedVariantRejectsTierNotSmaller(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "product", "2026", "12"), 0o755); err != nil {
		t.Fatalf("create dir: %v", err)
	}
	original := encodePalettePNG(t, 900)
	if err := os.WriteFile(filepath.Join(root, "product", "2026", "12", "poster.png"), original, 0o644); err != nil {
		t.Fatalf("write original: %v", err)
	}
	h := New(root)

	target := "/product/2026/12/poster-640.png"
	recorder := request(t, h, http.MethodGet, target, nil)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("%s status = %d, want 404（不比原图小的档位不提供）", target, recorder.Code)
	}
	if got := recorder.Header().Values("Cache-Control"); len(got) != 0 {
		t.Errorf("404 must not set Cache-Control, got %v", got)
	}
	// 不落盘：这一档不存在，别留一个比原图还大的缓存文件。
	if _, err := os.Stat(filepath.Join(root, "product", "2026", "12", "poster-640.png")); err == nil {
		t.Error("dropped tier must not be cached on disk")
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
	if err := os.WriteFile(filepath.Join(root, "product", "a.jpg"), encodeJPEG(t, 1200, 900), 0o644); err != nil {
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

	recorder := request(t, h, http.MethodGet, "/product/logo-480.png", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); got != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", got)
	}
	if got := imageWidth(t, recorder.Body.Bytes()); got != 480 {
		t.Errorf("width = %d, want 480", got)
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
		{name: "正常小图 480x480（档位与原图等大 ⇒ 不提供）", original: "small.jpg", body: small, target: "/product/2026/12/small-480.jpg", wantStatus: 404},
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

// TestDerivedVariantDoesNotUpscale1200To1600 目标宽度超过原图宽度时的行为（item 509 决定一）：
//
// 上传期 DeriveTiers 跳过宽于原图的档位（1200px 图只派生更窄的档位）；
// 请求期补派生时，「不比原图小」的档位一律不提供 ⇒ 404。
// 前端收到 404 会去掉 srcset、回落原图，浏览器不会为「更窄的尺寸」
// 下载一个反而更大的文件。
//
// 反面证据：把 RenderTier 的 width >= srcWidth 分支改回「回原图字节」⇒ 本用例红（状态变 200）。
func TestDerivedVariantDoesNotUpscale1200To1600(t *testing.T) {
	h := newImageHandler(t, map[string][]byte{"wide.jpg": encodeJPEG(t, 1200, 900)})

	target := "/product/2026/12/wide-1600.jpg"
	recorder := request(t, h, http.MethodGet, target, nil)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("%s status = %d, want 404（不比原图小的档位不提供）", target, recorder.Code)
	}
	if got := recorder.Header().Values("Cache-Control"); len(got) != 0 {
		t.Errorf("404 must not set Cache-Control, got %v", got)
	}
}

// assertWebPContainer 校验响应体是 WEBP 容器（RIFF....WEBP）。
func assertWebPContainer(t *testing.T, body []byte) {
	t.Helper()
	if len(body) < 12 || string(body[0:4]) != "RIFF" || string(body[8:12]) != "WEBP" {
		t.Fatalf("response is not a WEBP container: % x", body[:min(len(body), 16)])
	}
}

// TestDerivedVariantServesWebPFromPNG PNG 源请求 .webp 档：补派生 WebP 并落盘缓存。
func TestDerivedVariantServesWebPFromPNG(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "product", "2026", "12"), 0o755); err != nil {
		t.Fatalf("create dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "product", "2026", "12", "logo.png"), encodePNG(t, 1200, 900), 0o644); err != nil {
		t.Fatalf("write original: %v", err)
	}
	h := New(root)

	target := "/product/2026/12/logo-480.webp"
	recorder := request(t, h, http.MethodGet, target, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("%s status = %d, want 200", target, recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); got != "image/webp" {
		t.Errorf("Content-Type = %q, want image/webp", got)
	}
	if got := recorder.Header().Values("Cache-Control"); len(got) != 1 || got[0] != CacheControl {
		t.Errorf("Cache-Control = %v, want [%q]", got, CacheControl)
	}
	if recorder.Header().Get("ETag") == "" {
		t.Error("webp tier must carry ETag")
	}
	assertWebPContainer(t, recorder.Body.Bytes())
	if got := imageWidth(t, recorder.Body.Bytes()); got != 480 {
		t.Errorf("width = %d, want 480", got)
	}

	// 补派生结果必须落盘：后缀 .webp，与原图同目录。
	cached := filepath.Join(root, "product", "2026", "12", "logo-480.webp")
	if _, err := os.Stat(cached); err != nil {
		t.Fatalf("webp tier must be cached on disk: %v", err)
	}
	// 第二次请求走缓存文件路径（tierNotSmallerThanOriginal 要能按 .webp 后缀找到 PNG 原图）。
	second := request(t, h, http.MethodGet, target, nil)
	if second.Code != http.StatusOK {
		t.Fatalf("second status = %d, want 200", second.Code)
	}
	if !bytes.Equal(recorder.Body.Bytes(), second.Body.Bytes()) {
		t.Error("cached webp tier must serve identical bytes")
	}
}

// TestDerivedVariantServesWebPFromJPEG JPEG 源同样可以派生 .webp 档。
func TestDerivedVariantServesWebPFromJPEG(t *testing.T) {
	h := newImageHandler(t, map[string][]byte{"wide.jpg": encodeJPEG(t, 1200, 900)})

	target := "/product/2026/12/wide-480.webp"
	recorder := request(t, h, http.MethodGet, target, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("%s status = %d, want 200", target, recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); got != "image/webp" {
		t.Errorf("Content-Type = %q, want image/webp", got)
	}
	assertWebPContainer(t, recorder.Body.Bytes())
	if got := imageWidth(t, recorder.Body.Bytes()); got != 480 {
		t.Errorf("width = %d, want 480", got)
	}
}

// TestDerivedVariantWebPRejectsTierNotSmaller 不比原图小的 WebP 档不提供（404、不落盘）。
func TestDerivedVariantWebPRejectsTierNotSmaller(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "product", "2026", "12"), 0o755); err != nil {
		t.Fatalf("create dir: %v", err)
	}
	original := encodeLowQualityJPEG(t, 900, 900)
	if err := os.WriteFile(filepath.Join(root, "product", "2026", "12", "poster.jpg"), original, 0o644); err != nil {
		t.Fatalf("write original: %v", err)
	}
	h := New(root)

	target := "/product/2026/12/poster-768.webp"
	recorder := request(t, h, http.MethodGet, target, nil)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("%s status = %d, want 404（不比原图小的档位不提供）", target, recorder.Code)
	}
	if got := recorder.Header().Values("Cache-Control"); len(got) != 0 {
		t.Errorf("404 must not set Cache-Control, got %v", got)
	}
	if _, err := os.Stat(filepath.Join(root, "product", "2026", "12", "poster-768.webp")); err == nil {
		t.Error("dropped webp tier must not be cached on disk")
	}
}

// encodeLowQualityJPEG 生成低质量 JPEG（原图极小，768 档 WebP 反而更大）。
func encodeLowQualityJPEG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{uint8(x % 255), uint8(y % 255), uint8((x * y) % 255), 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 5}); err != nil {
		t.Fatalf("encode low quality jpeg: %v", err)
	}
	return buf.Bytes()
}

// encodeAlphaPNG 生成一张带透明通道的 PNG（1200×900）。
func encodeAlphaPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x % 255), uint8(y % 255), uint8((x * y) % 255), 128})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode alpha png: %v", err)
	}
	return buf.Bytes()
}

// TestDerivedVariantWebPRejectsAlphaOriginal 带透明通道的 PNG 不提供 WebP 档（404），PNG 档照旧可用。
func TestDerivedVariantWebPRejectsAlphaOriginal(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "product"), 0o755); err != nil {
		t.Fatalf("create dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "product", "alpha.png"), encodeAlphaPNG(t, 1200, 900), 0o644); err != nil {
		t.Fatalf("write original: %v", err)
	}
	h := New(root)

	webpRecorder := request(t, h, http.MethodGet, "/product/alpha-480.webp", nil)
	if webpRecorder.Code != http.StatusNotFound {
		t.Fatalf("alpha png webp tier status = %d, want 404", webpRecorder.Code)
	}
	if _, err := os.Stat(filepath.Join(root, "product", "alpha-480.webp")); err == nil {
		t.Error("alpha png webp tier must not be cached on disk")
	}

	pngRecorder := request(t, h, http.MethodGet, "/product/alpha-480.png", nil)
	if pngRecorder.Code != http.StatusOK {
		t.Fatalf("alpha png legacy png tier status = %d, want 200", pngRecorder.Code)
	}
	if got := pngRecorder.Header().Get("Content-Type"); got != "image/png" {
		t.Errorf("legacy png Content-Type = %q, want image/png", got)
	}
}

// TestDerivedVariantWebPCachedTierNotSmallerStillRejected 已落盘的 .webp 档若 ≥ 原图，
// 仍要按原图（按 .webp 后缀解析 png/jpg/jpeg 源）比较并 404。
func TestDerivedVariantWebPCachedTierNotSmallerStillRejected(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "product"), 0o755); err != nil {
		t.Fatalf("create dir: %v", err)
	}
	original := encodePNG(t, 1200, 900)
	if err := os.WriteFile(filepath.Join(root, "product", "big.png"), original, 0o644); err != nil {
		t.Fatalf("write original: %v", err)
	}
	cached := bytes.Repeat([]byte("x"), len(original)+1)
	if err := os.WriteFile(filepath.Join(root, "product", "big-480.webp"), cached, 0o644); err != nil {
		t.Fatalf("write cached tier: %v", err)
	}
	h := New(root)

	recorder := request(t, h, http.MethodGet, "/product/big-480.webp", nil)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("oversized cached webp tier status = %d, want 404", recorder.Code)
	}
}

// TestDerivedVariantWebPNeedsOriginal 没有原图时只有 .webp 也没有档位。
func TestDerivedVariantWebPNeedsOriginal(t *testing.T) {
	h := newImageHandler(t, nil)

	recorder := request(t, h, http.MethodGet, "/product/2026/12/missing-480.webp", nil)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}
}

// TestDerivedVariantWebPTierOfTier .webp 档同样不允许从档位派生档位。
func TestDerivedVariantWebPTierOfTier(t *testing.T) {
	h := newImageHandler(t, map[string][]byte{"a-480.png": encodePNG(t, 1200, 900)})

	recorder := request(t, h, http.MethodGet, "/product/2026/12/a-480-960.webp", nil)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}
}

// TestDerivedVariantServesTierFromNumericTailUUID 末段全数字的 UUID 原图（item 1053）：
// 「532600630868」会被 ParseTierStem 误判成 -<width> 档位主干，守卫必须再校验
// IsCanonicalWidth，否则原图的所有派生档都被 404。
func TestDerivedVariantServesTierFromNumericTailUUID(t *testing.T) {
	const original = "ea19d667-d2b5-48dd-a3a1-532600630868.png"
	h := newImageHandler(t, map[string][]byte{original: encodePNG(t, 1200, 900)})

	target := "/product/2026/12/ea19d667-d2b5-48dd-a3a1-532600630868-240.webp"
	recorder := request(t, h, http.MethodGet, target, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("%s status = %d, want 200（数字尾 UUID 原图的派生档不能被误判成档位而 404）", target, recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); got != "image/webp" {
		t.Errorf("Content-Type = %q, want image/webp", got)
	}
	assertWebPContainer(t, recorder.Body.Bytes())
	if got := imageWidth(t, recorder.Body.Bytes()); got != 240 {
		t.Errorf("width = %d, want 240", got)
	}

	// 落盘缓存后第二次走 tierNotSmallerThanOriginal 路径，必须同样 200。
	second := request(t, h, http.MethodGet, target, nil)
	if second.Code != http.StatusOK {
		t.Fatalf("cached %s status = %d, want 200", target, second.Code)
	}
}

// TestDerivedVariantServesTierFromLetterTailUUID 对照组（item 1053）：
// 末段含字母的 UUID 本来就不会被 ParseTierStem 判成档位，回归保证不受修复影响。
func TestDerivedVariantServesTierFromLetterTailUUID(t *testing.T) {
	const original = "ea19d667-d2b5-48dd-a3a1-53260063ab.png"
	h := newImageHandler(t, map[string][]byte{original: encodePNG(t, 1200, 900)})

	target := "/product/2026/12/ea19d667-d2b5-48dd-a3a1-53260063ab-240.webp"
	recorder := request(t, h, http.MethodGet, target, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("%s status = %d, want 200", target, recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); got != "image/webp" {
		t.Errorf("Content-Type = %q, want image/webp", got)
	}
	assertWebPContainer(t, recorder.Body.Bytes())
}

// TestDerivedVariantNumericTailUUIDKeepsLegacyPNGTier 数字尾 UUID 原图的 -480.png 档同样补派生（PNG 编码）。
func TestDerivedVariantNumericTailUUIDKeepsLegacyPNGTier(t *testing.T) {
	const original = "ea19d667-d2b5-48dd-a3a1-532600630868.png"
	h := newImageHandler(t, map[string][]byte{original: encodePNG(t, 1200, 900)})

	target := "/product/2026/12/ea19d667-d2b5-48dd-a3a1-532600630868-480.png"
	recorder := request(t, h, http.MethodGet, target, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("%s status = %d, want 200", target, recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); got != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", got)
	}
	if got := imageWidth(t, recorder.Body.Bytes()); got != 480 {
		t.Errorf("width = %d, want 480", got)
	}
}

// TestDerivedVariantNumericTailUUIDTierNotSmallerStillRejected 数字尾 UUID 原图的档位
// 落盘缓存后，tierNotSmallerThanOriginal 的守卫同样必须补 IsCanonicalWidth：
// 缓存档不比原图小时仍然 404（与非 UUID 原图行为一致）。
func TestDerivedVariantNumericTailUUIDTierNotSmallerStillRejected(t *testing.T) {
	const original = "ea19d667-d2b5-48dd-a3a1-532600630868.png"
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "product", "2026", "12"), 0o755); err != nil {
		t.Fatalf("create dir: %v", err)
	}
	// 原图用小尺寸调色板 PNG，保证派生档比原图大。
	if err := os.WriteFile(filepath.Join(root, "product", "2026", "12", original), encodePalettePNG(t, 64), 0o644); err != nil {
		t.Fatalf("write original: %v", err)
	}
	// 手工落盘一个比原图大的假档位缓存，走 tierNotSmallerThanOriginal。
	tierName := "ea19d667-d2b5-48dd-a3a1-532600630868-240.webp"
	if err := os.WriteFile(filepath.Join(root, "product", "2026", "12", tierName), make([]byte, 4096), 0o644); err != nil {
		t.Fatalf("write tier cache: %v", err)
	}
	h := New(root)

	recorder := request(t, h, http.MethodGet, "/product/2026/12/"+tierName, nil)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404（档位不比原图小，与非 UUID 原图行为一致）", recorder.Code)
	}
}

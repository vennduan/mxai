package application

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dujiao-next/internal/modules/upload/contract"
	"github.com/dujiao-next/internal/shared/imagevariant"
)

type memoryStore struct {
	data []byte
}

func (s *memoryStore) Save(input contract.StoreInput) (string, error) {
	data, err := io.ReadAll(input.Source)
	if err != nil {
		return "", err
	}
	// 只在没有派生档位时记录原图内容；有档位时 data 会被后写入的档位覆盖，
	// 现有用例都断言原图，因此只记录不带 `-<宽度>.<ext>` 后缀的文件。
	if !isVariantFilename(input.Filename) {
		s.data = data
	}
	return "/uploads/" + input.Scene + "/" + input.Year + "/" + input.Month + "/" + input.Filename, nil
}

func (s *memoryStore) Remove(string) error { return nil }

func isVariantFilename(name string) bool {
	for _, width := range imagevariant.Widths {
		if strings.Contains(name, fmt.Sprintf("-%d.", width)) {
			return true
		}
	}
	return false
}

func TestUploadServiceSaveFileAllowsArchiveForTelegramScene(t *testing.T) {
	policy := Policy{
		MaxSize:           10 * 1024 * 1024,
		AllowedTypes:      []string{"image/jpeg", "image/png"},
		AllowedExtensions: []string{".jpg", ".png"},
	}
	store := &memoryStore{}
	service := NewService(policy, store)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "demo.zip")
	if err != nil {
		t.Fatalf("create form file failed: %v", err)
	}
	if _, err := part.Write([]byte("fake zip content")); err != nil {
		t.Fatalf("write form content failed: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer failed: %v", err)
	}

	reader := multipart.NewReader(&body, writer.Boundary())
	form, err := reader.ReadForm(1024 * 1024)
	if err != nil {
		t.Fatalf("read form failed: %v", err)
	}
	files := form.File["file"]
	if len(files) != 1 {
		t.Fatalf("expected one file, got %d", len(files))
	}

	result, err := service.SaveFileWithMeta(files[0], "telegram")
	if err != nil {
		t.Fatalf("save file failed: %v", err)
	}
	savedPath := result.URL
	if filepath.Ext(savedPath) != ".zip" {
		t.Fatalf("expected .zip saved path, got %s", savedPath)
	}
	if string(store.data) != "fake zip content" {
		t.Fatalf("stored content got %q", store.data)
	}
}

func TestUploadServiceSaveFileSVG(t *testing.T) {
	policy := Policy{
		MaxSize:           10 * 1024 * 1024,
		AllowedTypes:      []string{"image/jpeg", "image/png", "image/svg+xml"},
		AllowedExtensions: []string{".jpg", ".png", ".svg"},
	}
	store := &memoryStore{}
	svc := NewService(policy, store)

	safeSVG := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><circle cx="50" cy="50" r="40" fill="red"/></svg>`

	t.Run("safe SVG upload succeeds", func(t *testing.T) {
		fh := createMultipartFile(t, "icon.svg", []byte(safeSVG))
		result, err := svc.SaveFileWithMeta(fh, "common")
		if err != nil {
			t.Fatalf("expected success, got error: %v", err)
		}
		path := result.URL
		if filepath.Ext(path) != ".svg" {
			t.Fatalf("expected .svg extension, got %s", path)
		}
		if string(store.data) != safeSVG {
			t.Fatalf("stored SVG mismatch: %q", store.data)
		}
	})

	t.Run("SVG with script tag is rejected", func(t *testing.T) {
		malicious := `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`
		fh := createMultipartFile(t, "bad.svg", []byte(malicious))
		_, err := svc.SaveFileWithMeta(fh, "common")
		if err == nil {
			t.Fatal("expected error for SVG with script tag")
		}
		if !strings.Contains(err.Error(), "<script>") {
			t.Fatalf("unexpected error message: %v", err)
		}
	})

	t.Run("SVG with event handler is rejected", func(t *testing.T) {
		malicious := `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"><circle cx="50" cy="50" r="40"/></svg>`
		fh := createMultipartFile(t, "bad2.svg", []byte(malicious))
		_, err := svc.SaveFileWithMeta(fh, "common")
		if err == nil {
			t.Fatal("expected error for SVG with event handler")
		}
		if !strings.Contains(err.Error(), "onload") {
			t.Fatalf("unexpected error message: %v", err)
		}
	})

	t.Run("SVG with javascript protocol is rejected", func(t *testing.T) {
		malicious := `<svg xmlns="http://www.w3.org/2000/svg"><a href="javascript:alert(1)"><circle cx="50" cy="50" r="40"/></a></svg>`
		fh := createMultipartFile(t, "bad3.svg", []byte(malicious))
		_, err := svc.SaveFileWithMeta(fh, "common")
		if err == nil {
			t.Fatal("expected error for SVG with javascript protocol")
		}
	})

	t.Run("SVG with foreignObject is rejected", func(t *testing.T) {
		malicious := `<svg xmlns="http://www.w3.org/2000/svg"><foreignObject><body xmlns="http://www.w3.org/1999/xhtml"><div>hello</div></body></foreignObject></svg>`
		fh := createMultipartFile(t, "bad4.svg", []byte(malicious))
		_, err := svc.SaveFileWithMeta(fh, "common")
		if err == nil {
			t.Fatal("expected error for SVG with foreignObject")
		}
	})

	t.Run("SVG with XML declaration", func(t *testing.T) {
		xmlSVG := `<?xml version="1.0" encoding="UTF-8"?><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><rect width="100" height="100" fill="blue"/></svg>`
		fh := createMultipartFile(t, "xml.svg", []byte(xmlSVG))
		result, err := svc.SaveFileWithMeta(fh, "common")
		if err != nil {
			t.Fatalf("expected success, got error: %v", err)
		}
		path := result.URL
		if filepath.Ext(path) != ".svg" {
			t.Fatalf("expected .svg extension, got %s", path)
		}
	})
}

func TestIsSVGContent(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		expect bool
	}{
		{"svg tag", `<svg xmlns="http://www.w3.org/2000/svg"></svg>`, true},
		{"xml declaration", `<?xml version="1.0"?><svg></svg>`, true},
		{"not svg", `<html><body></body></html>`, false},
		{"plain text", `hello world`, false},
		{"empty", ``, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isSVGContent([]byte(tt.input))
			if got != tt.expect {
				t.Errorf("isSVGContent(%q) = %v, want %v", tt.input, got, tt.expect)
			}
		})
	}
}

func TestValidateSVGSafety(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"safe svg", `<svg xmlns="http://www.w3.org/2000/svg"><circle cx="50" cy="50" r="40"/></svg>`, false},
		{"script tag", `<svg><script>alert(1)</script></svg>`, true},
		{"onclick", `<svg onclick="alert(1)"></svg>`, true},
		{"javascript href", `<svg><a href="javascript:void(0)"></a></svg>`, true},
		{"data uri html", `<svg><image href="data:text/html,<h1>hi</h1>"/></svg>`, true},
		{"foreignObject", `<svg><foreignObject></foreignObject></svg>`, true},
		{"onload tab before equals", "<svg xmlns=\"http://www.w3.org/2000/svg\" onload\t=\"alert(1)\"></svg>", true},
		{"onload newline before equals", "<svg onload\n=\"alert(1)\"></svg>", true},
		{"onload double space", `<svg onload  ="alert(1)"></svg>`, true},
		{"unlisted event attr onbegin", `<svg><set attributeName="x" onbegin="alert(1)"/></svg>`, true},
		{"entity encoded javascript", `<svg><a href="&#106;avascript:alert(1)"></a></svg>`, true},
		{"xlink href javascript", `<svg xmlns:xlink="http://www.w3.org/1999/xlink"><a xlink:href="javascript:alert(1)"></a></svg>`, true},
		{"xml-stylesheet pi", `<?xml-stylesheet href="http://evil/x.css"?><svg></svg>`, true},
		{"entity declaration", `<!DOCTYPE svg [<!ENTITY x "y">]><svg>&x;</svg>`, true},
		{"malformed xml", `<svg onload="alert(1)"`, true},
		{"safe with doctype and style", `<?xml version="1.0"?><!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd"><svg xmlns="http://www.w3.org/2000/svg"><style>.a{fill:red}</style><rect class="a" width="10" height="10"/></svg>`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateSVGSafety([]byte(tt.input))
			if (err != nil) != tt.wantErr {
				t.Errorf("validateSVGSafety() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// createMultipartFile 辅助函数：创建模拟的 multipart 文件
func createMultipartFile(t *testing.T, filename string, content []byte) *multipart.FileHeader {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create form file failed: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write form content failed: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer failed: %v", err)
	}
	reader := multipart.NewReader(&body, writer.Boundary())
	form, err := reader.ReadForm(1024 * 1024)
	if err != nil {
		t.Fatalf("read form failed: %v", err)
	}
	files := form.File["file"]
	if len(files) != 1 {
		t.Fatalf("expected one file, got %d", len(files))
	}
	return files[0]
}

// recordingStore 记录本测试写入/删除的文件，用于验证回滚后目录无残留。
// 挂在内存里，不落真实磁盘：断言的是「相对原图与各档位文件名」的集合。
type recordingStore struct {
	mu       sync.Mutex
	files    map[string]int
	failOn   func(filename string) bool
	removed  []string
	savedCnt int
}

func newRecordingStore() *recordingStore {
	return &recordingStore{files: make(map[string]int)}
}

func (s *recordingStore) Save(input contract.StoreInput) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failOn != nil && s.failOn(input.Filename) {
		return "", fmt.Errorf("simulated write failure: %s", input.Filename)
	}
	data, err := ioReadAll(input)
	if err != nil {
		return "", err
	}
	s.files[input.Filename] = len(data)
	s.savedCnt++
	return "/uploads/" + input.Scene + "/" + input.Year + "/" + input.Month + "/" + input.Filename, nil
}

func (s *recordingStore) Remove(publicURL string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := publicURL[strings.LastIndex(publicURL, "/")+1:]
	delete(s.files, name)
	s.removed = append(s.removed, name)
	return nil
}

func (s *recordingStore) remaining() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := make([]string, 0, len(s.files))
	for name := range s.files {
		names = append(names, name)
	}
	return names
}

func ioReadAll(input contract.StoreInput) ([]byte, error) {
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(input.Source); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// noisyImage 生成一张照片型噪声图，避免纯色导致 JPEG 体积失真。
func noisyImage(t *testing.T, width, height int) image.Image {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	seed := uint32(2463534242)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			seed ^= seed << 13
			seed ^= seed >> 17
			seed ^= seed << 5
			n := uint8(seed & 0x3f)
			img.Set(x, y, color.RGBA{
				R: uint8(x*120/width) + n,
				G: uint8(y*90/height) + n,
				B: uint8((x+y)*60/(width+height)) + n,
				A: 255,
			})
		}
	}
	return img
}

func encodeJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func jpegPolicy() Policy {
	return Policy{
		MaxSize:           20 * 1024 * 1024,
		AllowedTypes:      []string{"image/jpeg", "image/png"},
		AllowedExtensions: []string{".jpg", ".jpeg", ".png"},
		MaxWidth:          4096,
		MaxHeight:         4096,
	}
}

// widthsBelow 返回档位目录里小于 sourceWidth 的宽度：
// 上传期只派生比原图窄的档位（派生不放大），其余留给请求期补派生。
func widthsBelow(sourceWidth int) []int {
	widths := make([]int, 0, len(imagevariant.Widths))
	for _, width := range imagevariant.Widths {
		if width < sourceWidth {
			widths = append(widths, width)
		}
	}
	return widths
}

// TestGenerateVariantsWritesAllTiers 正常路径：既有 JPEG 档与 WebP 档都写出来，且原图保留。
func TestGenerateVariantsWritesAllTiers(t *testing.T) {
	store := newRecordingStore()
	svc := NewService(jpegPolicy(), store)
	data := encodeJPEG(t, noisyImage(t, 2400, 1800))
	fh := createMultipartFile(t, "photo.jpg", data)

	result, err := svc.SaveFileWithMeta(fh, "product")
	if err != nil {
		t.Fatalf("upload failed: %v", err)
	}
	wantWidths := widthsBelow(2400)
	if len(result.Variants) != len(wantWidths)*2 {
		t.Fatalf("expected %d variants (JPEG + WebP), got %d: %+v", len(wantWidths)*2, len(result.Variants), result.Variants)
	}
	for i, width := range wantWidths {
		legacy := result.Variants[i]
		if legacy.Width != width {
			t.Errorf("variant[%d] width = %d, want %d", i, legacy.Width, width)
		}
		if legacy.Format != "jpeg" {
			t.Errorf("variant[%d] format = %q, want jpeg", i, legacy.Format)
		}
		if !strings.HasSuffix(legacy.URL, fmt.Sprintf("-%d.jpg", width)) {
			t.Errorf("variant[%d] url = %q, want -%d.jpg suffix", i, legacy.URL, width)
		}
		if legacy.Bytes <= 0 {
			t.Errorf("variant[%d] bytes = %d, want > 0", i, legacy.Bytes)
		}

		webp := result.Variants[len(wantWidths)+i]
		if webp.Width != width {
			t.Errorf("webp variant[%d] width = %d, want %d", i, webp.Width, width)
		}
		if webp.Format != "webp" {
			t.Errorf("webp variant[%d] format = %q, want webp", i, webp.Format)
		}
		if !strings.HasSuffix(webp.URL, fmt.Sprintf("-%d.webp", width)) {
			t.Errorf("webp variant[%d] url = %q, want -%d.webp suffix", i, webp.URL, width)
		}
		if webp.Bytes <= 0 {
			t.Errorf("webp variant[%d] bytes = %d, want > 0", i, webp.Bytes)
		}
	}
	if remaining := store.remaining(); len(remaining) != len(wantWidths)*2+1 { // 原图 + 两套档位
		t.Fatalf("expected %d files (original + %d variants), got %d: %v", len(wantWidths)*2+1, len(wantWidths)*2, len(remaining), remaining)
	}
}

// TestThirdVariantFailureRollsBackEverything 第三档写失败时，前两档与原图都必须删掉。
// 这是玉环明确要求「真回滚」的回归测试。
func TestThirdVariantFailureRollsBackEverything(t *testing.T) {
	store := newRecordingStore()
	store.failOn = func(filename string) bool { return strings.Contains(filename, "-1600.") }
	svc := NewService(jpegPolicy(), store)
	data := encodeJPEG(t, noisyImage(t, 2400, 1800))
	fh := createMultipartFile(t, "photo.jpg", data)

	result, err := svc.SaveFileWithMeta(fh, "product")
	if err == nil {
		t.Fatalf("expected upload to fail when third variant cannot be written, got %+v", result)
	}
	if remaining := store.remaining(); len(remaining) != 0 {
		t.Fatalf("rollback must leave no files, got %d: %v", len(remaining), remaining)
	}
}

// TestVariantProcessingTimeoutLeavesNoFiles 超时路径同样不能留残留。
// 通过把超时预算替换成极短值模拟（派生解码不可中断，但回滚必须发生）。
func TestVariantProcessingTimeoutLeavesNoFiles(t *testing.T) {
	store := newRecordingStore()
	svc := NewService(jpegPolicy(), store)
	svc.processingTimeout = 1 * time.Nanosecond
	defer func() { svc.processingTimeout = variantProcessingTimeout }()

	data := encodeJPEG(t, noisyImage(t, 2400, 1800))
	fh := createMultipartFile(t, "photo.jpg", data)

	result, err := svc.SaveFileWithMeta(fh, "product")
	if err == nil {
		t.Fatalf("expected timeout error, got result %+v", result)
	}
	if _, ok := err.(*contract.ProcessingTimeoutError); !ok {
		t.Fatalf("expected ProcessingTimeoutError, got %T: %v", err, err)
	}
	// 超时后收尾 goroutine 异步清理，给它一点时间。
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(store.remaining()) == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout must leave no files, got %v", store.remaining())
}

// TestPNGSourceKeepsPNGFormat 不透明 .png 源保留既有 PNG 档（后缀不变），并额外产出 WebP 档。
func TestPNGSourceKeepsPNGFormat(t *testing.T) {
	store := newRecordingStore()
	svc := NewService(jpegPolicy(), store)
	data := encodePNG(t, noisyImage(t, 1200, 900))
	fh := createMultipartFile(t, "logo.png", data)

	result, err := svc.SaveFileWithMeta(fh, "common")
	if err != nil {
		t.Fatalf("upload failed: %v", err)
	}
	wantWidths := widthsBelow(1200)
	if len(result.Variants) != len(wantWidths)*2 {
		t.Fatalf("expected %d variants (PNG + WebP), got %d", len(wantWidths)*2, len(result.Variants))
	}
	for i, variant := range result.Variants {
		if i < len(wantWidths) {
			if variant.Format != "png" || !strings.HasSuffix(variant.URL, fmt.Sprintf("-%d.png", variant.Width)) {
				t.Errorf("png source legacy variant = %+v, want png with -{width}.png", variant)
			}
			continue
		}
		if variant.Format != "webp" || !strings.HasSuffix(variant.URL, fmt.Sprintf("-%d.webp", variant.Width)) {
			t.Errorf("png source webp variant = %+v, want webp with -{width}.webp", variant)
		}
	}
}

// TestPNGSourceWithAlphaSkipsWebPTiers 带透明通道的 PNG 只保留既有 PNG 档，不额外产出 WebP 档。
func TestPNGSourceWithAlphaSkipsWebPTiers(t *testing.T) {
	store := newRecordingStore()
	svc := NewService(jpegPolicy(), store)
	img := image.NewRGBA(image.Rect(0, 0, 1200, 900))
	for y := 0; y < 900; y++ {
		for x := 0; x < 1200; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x % 255), uint8(y % 255), uint8((x * y) % 255), 128})
		}
	}
	data := encodePNG(t, img)
	fh := createMultipartFile(t, "alpha.png", data)

	result, err := svc.SaveFileWithMeta(fh, "common")
	if err != nil {
		t.Fatalf("upload failed: %v", err)
	}
	if len(result.Variants) == 0 {
		t.Fatal("alpha png: expected legacy PNG variants")
	}
	for _, variant := range result.Variants {
		if variant.Format != "png" {
			t.Errorf("alpha png variant format = %q, want png", variant.Format)
		}
		if filepath.Ext(variant.URL) != ".png" {
			t.Errorf("alpha png variant url = %q, want .png", variant.URL)
		}
	}
}

// TestVariantInvariantAcrossSourceFormats 钉住不变量：
//   - 既有 PNG/JPEG 档：档位扩展名 == 原图扩展名；
//   - WebP 档（不透明源）：固定 <base>-<width>.webp，数量与既有档位一致；
//   - 不可派生格式（webp/gif）：不产出任何档位。
//
// 表驱动覆盖 jpg/jpeg/png/webp/gif，断言每行的档位数与后缀。
func TestVariantInvariantAcrossSourceFormats(t *testing.T) {
	type expected struct {
		sourceExt   string
		wantCount   int    // 既有档位数；-1 表示按原图宽度推算
		wantExt     string // 既有档位后缀（含点）
		wantOrigExt string // 原图 URL 后缀（含点）
		wantWebP    bool   // 是否有 WebP 档（不透明可派生源为 true）
	}

	cases := []struct {
		name        string
		filename    string
		data        []byte
		sourceWidth int // 原图宽度：上传期只派生比它窄的档位
		want        expected
	}{
		{
			name:        "jpg",
			filename:    "photo.jpg",
			data:        encodeJPEG(t, noisyImage(t, 2400, 1800)),
			sourceWidth: 2400,
			want:        expected{"jpg", -1, ".jpg", ".jpg", true},
		},
		{
			name:        "jpeg normalized to jpg",
			filename:    "photo.jpeg",
			data:        encodeJPEG(t, noisyImage(t, 2400, 1800)),
			sourceWidth: 2400,
			want:        expected{"jpeg", -1, ".jpg", ".jpg", true},
		},
		{
			name:        "png",
			filename:    "logo.png",
			data:        encodePNG(t, noisyImage(t, 1200, 900)),
			sourceWidth: 1200,
			want:        expected{"png", -1, ".png", ".png", true},
		},
		{
			name:     "webp skipped",
			filename: "shot.webp",
			data:     webpFixture500(t),
			want:     expected{"webp", 0, "", ".webp", false},
		},
		{
			name:     "gif skipped",
			filename: "anim.gif",
			data:     gifFixture1x1(t),
			want:     expected{"gif", 0, "", ".gif", false},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := newRecordingStore()
			svc := NewService(Policy{
				MaxSize:           20 * 1024 * 1024,
				AllowedTypes:      []string{"image/jpeg", "image/png", "image/webp", "image/gif"},
				AllowedExtensions: []string{".jpg", ".jpeg", ".png", ".webp", ".gif"},
				MaxWidth:          4096,
				MaxHeight:         4096,
			}, store)

			result, err := svc.SaveFileWithMeta(createMultipartFile(t, tc.filename, tc.data), "product")
			if err != nil {
				t.Fatalf("upload %s failed: %v", tc.filename, err)
			}
			if got := filepath.Ext(result.URL); got != tc.want.wantOrigExt {
				t.Errorf("original URL ext = %q, want %q (url=%s)", got, tc.want.wantOrigExt, result.URL)
			}
			wantCount := tc.want.wantCount
			if wantCount < 0 {
				// 派生档位集合随目录变化：按原图宽度推算，避免把目录写死在用例里。
				wantCount = len(widthsBelow(tc.sourceWidth))
			}
			wantTotal := wantCount
			if tc.want.wantWebP {
				wantTotal = wantCount * 2
			}
			if len(result.Variants) != wantTotal {
				t.Fatalf("variants = %d, want %d: %+v", len(result.Variants), wantTotal, result.Variants)
			}
			for i, variant := range result.Variants {
				if i < wantCount {
					if ext := filepath.Ext(variant.URL); ext != tc.want.wantExt {
						t.Errorf("legacy variant %d URL ext = %q, want %q", variant.Width, ext, tc.want.wantExt)
					}
					if variant.Format == "webp" {
						t.Errorf("legacy variant %d must not be webp", variant.Width)
					}
					continue
				}
				if variant.Format != "webp" || filepath.Ext(variant.URL) != ".webp" {
					t.Errorf("webp variant = %+v, want format webp with .webp suffix", variant)
				}
			}
		})
	}
}

// 测试夹具：500×400 纯色 WebP（Pillow 生成，quality=50，488 字节）。
// 以 base64 内联，避免往仓库塞二进制文件。宽度 >= 480，能通过上传的尺寸校验，
// 从而验证「派生集合拦下 WebP」而不是「尺寸校验挡掉」。
const webpFixture500Base64 = "" +
	"UklGRuABAABXRUJQVlA4INQBAADwLgCdASr0AZABPtFosVMoJiSioAgBABoJaW7hd2EawaAAwwi5OQ99" +
	"snIe+2TkPfbJyI+E0Y3N+worY99D94DfYIszych77ZOQ99snIe+2TkPfbJyHvtk5D32ych77ZOQ99snI" +
	"e+2TkPfbKBl4uTkPfbJyHvtk5D32ych77ZOQ99snIe+2TkPfbJyHvtk5D32ych77cy/T2ych77ZOQ99s" +
	"nIe+2TkPfbJyHvtk5D32ych77ZOQ99snIe+2TkPgP0u14uTkPfbJyHvtk5D32ych77ZOQ99snIe+2TkP" +
	"fbJyHvtk5D32yciIHk5D32ych77ZOQ99snIe+2TkPfbJyHvtk5D32ych77ZOQ99snIe+2TnERcnIe+2T" +
	"kPfbJyHvtk5D32ych77ZOQ99snIe+2TkPfbJyHvtk5D32zGWntk5D32ych77ZOQ99snIe+2TkPfbJyHv" +
	"tk5D32ych77ZOQ99snIe/AEA99snIe+2TkPfbJyHvtk5D32ych77ZOQ99YAA/v1l/87ds+d1L+k+Te5T" +
	"vfHlcLHlcLHlcLHlcLHlcLHlcLHlcLHV9MBGBJwAQBBilOBAEGKU4EAQYpTgQBBilOBAEGKU4EAQYpTg" +
	"QBBilOBAAAA="

func webpFixture500(t *testing.T) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(webpFixture500Base64)
	if err != nil {
		t.Fatalf("decode webp fixture: %v", err)
	}
	return data
}

// 测试夹具：1×1 透明 GIF（base64）。
const gifFixture1x1Base64 = "R0lGODlhAQABAIAAAAAAAP///yH5BAAAAAAALAAAAAABAAEAAAICRAEAOw=="

func gifFixture1x1(t *testing.T) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(gifFixture1x1Base64)
	if err != nil {
		t.Fatalf("decode gif fixture: %v", err)
	}
	return data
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

	body := append([]byte("IHDR"), ihdr...)
	length := make([]byte, 4)
	binary.BigEndian.PutUint32(length, uint32(len(ihdr)))
	buf.Write(length)
	buf.Write(body)
	crc := make([]byte, 4)
	binary.BigEndian.PutUint32(crc, crc32.ChecksumIEEE(body))
	buf.Write(crc)
	return buf.Bytes()
}

// TestUploadSkipsVariantsWhenPixelBudgetExceeded 上传期与请求期共用同一像素上限
// （item 862）：超大图上传**不算失败**，只是不派生档位；
// 请求期补派生遇到同样的上限会回原图字节（200），前端不会断图。
func TestUploadSkipsVariantsWhenPixelBudgetExceeded(t *testing.T) {
	store := newRecordingStore()
	svc := NewService(Policy{
		MaxSize:           20 * 1024 * 1024,
		AllowedTypes:      []string{"image/png"},
		AllowedExtensions: []string{".png"},
		// 不限宽高：默认策略（4096×4096）恰好还在像素预算内，
		// 这里放开策略才能触发「上传期也超预算」的场景。
		MaxWidth:  0,
		MaxHeight: 0,
	}, store)
	fh := createMultipartFile(t, "huge.png", craftPNGHeader(t, 12000, 9000))

	result, err := svc.SaveFileWithMeta(fh, "common")
	if err != nil {
		t.Fatalf("超像素上限的上传不应失败: %v", err)
	}
	if len(result.Variants) != 0 {
		t.Fatalf("超像素上限时不得派生档位, got %d: %+v", len(result.Variants), result.Variants)
	}
	if remaining := store.remaining(); len(remaining) != 1 { // 只剩原图
		t.Fatalf("expected only the original file, got %v", remaining)
	}
}

// wavPayload 构造一个最小的 RIFF/WAVE 头，http.DetectContentType 对它返回 "audio/wave"。
func wavPayload() []byte {
	data := make([]byte, 44)
	copy(data[0:4], "RIFF")
	binary.LittleEndian.PutUint32(data[4:8], uint32(len(data)-8))
	copy(data[8:12], "WAVE")
	copy(data[12:16], "fmt ")
	binary.LittleEndian.PutUint32(data[16:20], 16) // fmt chunk size
	copy(data[20:22], "pcm")
	copy(data[22:24], "WAVE")
	return data
}

// TestUploadServiceTelegramSceneAcceptsWav telegram 场景的 .wav 扩展名在白名单内，
// 但 http.DetectContentType 对 RIFF/WAVE 返回的是 "audio/wave"（不是 audio/wav / audio/x-wav），
// 改动前会被 MIME 白名单误拒。
func TestUploadServiceTelegramSceneAcceptsWav(t *testing.T) {
	policy := Policy{MaxSize: 10 * 1024 * 1024}
	store := newRecordingStore()
	svc := NewService(policy, store)

	fh := createMultipartFile(t, "voice.wav", wavPayload())
	result, err := svc.SaveFileWithMeta(fh, "telegram")
	if err != nil {
		t.Fatalf("telegram .wav upload should be accepted, got %v", err)
	}
	if result.MimeType != "audio/wave" {
		t.Fatalf("expected detected mime audio/wave, got %q", result.MimeType)
	}
	if !strings.HasSuffix(result.URL, ".wav") {
		t.Fatalf("expected .wav stored path, got %s", result.URL)
	}
	if len(store.remaining()) == 0 {
		t.Fatal("expected file written to store")
	}
}

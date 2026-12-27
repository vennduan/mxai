package varianttable

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/dujiao-next/internal/shared/imagevariant"
)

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

func write(t *testing.T, root, name string, data []byte) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(full, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

// 新上传（不透明源 → WebP 档）：表里列出磁盘上真实存在的 WebP 档，按宽度升序；
// 缺失档不预测（上传期已经把能派生的都写了）。
func TestTableListsOnDiskWebPTiers(t *testing.T) {
	root := t.TempDir()
	original := encodePNG(t, 900, 900)
	write(t, root, "product/2026/12/uuid.png", original)
	write(t, root, "product/2026/12/uuid-64.webp", []byte("w64"))
	write(t, root, "product/2026/12/uuid-480.webp", []byte("w480"))
	// 不比原图大的陈旧档：不列入（线上 handler 会 404）。
	write(t, root, "product/2026/12/uuid-640.webp", make([]byte, len(original)+10))

	p := New(root)
	got := p.ImageVariants([]string{"/uploads/product/2026/12/uuid.png"})
	refs := got["/uploads/product/2026/12/uuid.png"]
	if len(refs) != 2 {
		t.Fatalf("refs = %+v, want 2 webp tiers", refs)
	}
	if refs[0].Width != 64 || refs[0].URL != "/uploads/product/2026/12/uuid-64.webp" || refs[0].Format != imagevariant.FormatWEBP {
		t.Errorf("refs[0] = %+v", refs[0])
	}
	if refs[1].Width != 480 || refs[1].URL != "/uploads/product/2026/12/uuid-480.webp" {
		t.Errorf("refs[1] = %+v", refs[1])
	}
}

// 含 alpha 的新上传（磁盘上是 PNG 档）：表里给出 PNG 格式。
func TestTableListsPNGTiersForAlphaUpload(t *testing.T) {
	root := t.TempDir()
	write(t, root, "product/2026/12/alpha.png", encodePNG(t, 900, 900))
	write(t, root, "product/2026/12/alpha-240.png", []byte("p240"))
	write(t, root, "product/2026/12/alpha-480.png", []byte("p480"))

	got := New(root).ImageVariants([]string{"/uploads/product/2026/12/alpha.png"})
	refs := got["/uploads/product/2026/12/alpha.png"]
	// 无 WebP 档 + PNG 扩展名：按「小于原图宽度」铺满 11 档（64..768），格式 png，
	// 缺档由请求期按 .png 扩展名补派生（含 alpha 源默认就是 PNG）。
	if len(refs) != 11 {
		t.Fatalf("refs = %+v, want 11 png tiers", refs)
	}
	for _, ref := range refs {
		if ref.Format != imagevariant.FormatPNG {
			t.Errorf("format = %q, want png", ref.Format)
		}
		if filepath.Ext(ref.URL) != ".png" {
			t.Errorf("url = %q, want .png suffix", ref.URL)
		}
		if ref.Width >= 900 {
			t.Errorf("width %d must not be >= original width 900", ref.Width)
		}
	}
}

// 存量图（无 WebP 档：磁盘上只有旧后缀档位或没有档位）：表里是旧后缀 URL，
// 宽度铺满「小于原图宽度」的档位目录，格式按原图扩展名。
func TestTablePredictsLegacyTiersWhenNoWebP(t *testing.T) {
	root := t.TempDir()
	write(t, root, "product/2026/12/old.png", encodePNG(t, 900, 900))
	write(t, root, "product/2026/12/old-240.png", []byte("old240"))

	got := New(root).ImageVariants([]string{"/uploads/product/2026/12/old.png"})
	refs := got["/uploads/product/2026/12/old.png"]
	if len(refs) == 0 {
		t.Fatal("expected legacy table entries")
	}
	widths := make([]int, 0, len(refs))
	for i, ref := range refs {
		widths = append(widths, ref.Width)
		if i > 0 && ref.Width <= refs[i-1].Width {
			t.Errorf("refs must be sorted ascending by width: %+v", refs)
		}
		if ref.Width >= 900 {
			t.Errorf("width %d must not be >= original width 900 (derived would be rejected)", ref.Width)
		}
		if ref.Format != imagevariant.FormatPNG {
			t.Errorf("width %d format = %q, want png", ref.Width, ref.Format)
		}
		if want := "/uploads/product/2026/12/old-" + strconv.Itoa(ref.Width) + ".png"; ref.URL != want {
			t.Errorf("width %d url = %q, want %q", ref.Width, ref.URL, want)
		}
	}
	if len(widths) != 11 { // 900px 原图：64..768 共 11 档
		t.Errorf("widths = %v, want 11 widths below 900", widths)
	}
}

// 不可派生格式、外部 URL、不存在的原图：不出现在表里。
func TestTableSkipsNonDerivableAndMissingImages(t *testing.T) {
	root := t.TempDir()
	write(t, root, "product/2026/12/shot.webp", []byte("webp"))
	write(t, root, "product/2026/12/g.png", encodePNG(t, 100, 100))

	got := New(root).ImageVariants([]string{
		"/uploads/product/2026/12/shot.webp",
		"https://cdn.example.com/x.png",
		"/uploads/product/2026/12/missing.png",
		"/uploads/product/2026/12/g.png",
	})
	if _, exists := got["/uploads/product/2026/12/shot.webp"]; exists {
		t.Error("webp source must not get a variant table")
	}
	if _, exists := got["https://cdn.example.com/x.png"]; exists {
		t.Error("external url must not get a variant table")
	}
	if _, exists := got["/uploads/product/2026/12/missing.png"]; exists {
		t.Error("missing original must not get a variant table")
	}
	refs := got["/uploads/product/2026/12/g.png"]
	// 100px 原图：只有 64/96 两档窄于原图。
	if len(refs) != 2 || refs[0].Width != 64 || refs[1].Width != 96 {
		t.Errorf("100px original table = %+v, want 64 and 96 tiers", refs)
	}
}

// JPEG 存量图：表里是 .jpg 旧后缀、jpeg 格式。
func TestTableLegacyJPEGFormat(t *testing.T) {
	root := t.TempDir()
	write(t, root, "product/2026/12/p.jpg", encodeJPEG(t, 400, 300))

	got := New(root).ImageVariants([]string{"/uploads/product/2026/12/p.jpg"})
	refs := got["/uploads/product/2026/12/p.jpg"]
	if len(refs) == 0 {
		t.Fatal("expected legacy jpeg entries")
	}
	for _, ref := range refs {
		if ref.Format != imagevariant.FormatJPEG {
			t.Errorf("format = %q, want jpeg", ref.Format)
		}
		if filepath.Ext(ref.URL) != ".jpg" {
			t.Errorf("url = %q, want .jpg legacy suffix", ref.URL)
		}
	}
}

// 新上传同时落盘 WebP 档与既有 PNG/JPEG 档时，档位表优先列 WebP 档且不重复列旧后缀档。
func TestTablePrefersWebPWhenBothFormatsExist(t *testing.T) {
	root := t.TempDir()
	write(t, root, "product/2026/12/uuid.png", encodePNG(t, 900, 900))
	write(t, root, "product/2026/12/uuid-64.webp", []byte("w64"))
	write(t, root, "product/2026/12/uuid-64.png", []byte("p64"))
	write(t, root, "product/2026/12/uuid-480.webp", []byte("w480"))
	write(t, root, "product/2026/12/uuid-480.png", []byte("p480"))

	got := New(root).ImageVariants([]string{"/uploads/product/2026/12/uuid.png"})
	refs := got["/uploads/product/2026/12/uuid.png"]
	if len(refs) != 2 {
		t.Fatalf("refs = %+v, want 2 webp tiers (legacy png hidden)", refs)
	}
	for i, width := range []int{64, 480} {
		if refs[i].Width != width || refs[i].Format != imagevariant.FormatWEBP {
			t.Errorf("refs[%d] = %+v, want width %d webp", i, refs[i], width)
		}
		if filepath.Ext(refs[i].URL) != ".webp" {
			t.Errorf("refs[%d].URL = %q, want .webp", i, refs[i].URL)
		}
	}
}

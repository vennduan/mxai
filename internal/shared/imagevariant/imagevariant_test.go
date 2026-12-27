package imagevariant

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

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

// encodePalettePNG 生成一张**调色板**PNG（4 色硬边）。
//
// 调色板 PNG 极小（每像素 1 字节 + 4 色表），而档位派生会重新编码成真彩色，
// 于是「派生后的档位比原图还大」——正是「不比原图小就不提供」要覆盖的场景。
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

// encodePosterPNG 生成一张「海报状」真彩色 PNG：纯色底 + 硬边圆 + 硬边色块。
//
// 这种图派生后常常**不比原图小**：降采样的抗锯齿边缘带来更多颜色，
// PNG 编码后的体积反而变大——正是「不比原图小就不提供」要覆盖的场景。
func encodePosterPNG(t *testing.T, size int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			pixel := color.RGBA{18, 26, 42, 255}
			if x+2*y < size {
				pixel = color.RGBA{30, 36, 50, 255}
			}
			dx, dy := x-size/2, y-size/3
			if dx*dx+dy*dy <= (size/3)*(size/3) {
				pixel = color.RGBA{58, 66, 82, 255}
			}
			// 模拟文字：几段硬边横条。
			block := (y / (size / 12)) % 3
			if block == 1 && x > size/8 && x < size*7/8 {
				pixel = color.RGBA{222, 226, 232, 255}
			}
			img.SetRGBA(x, y, pixel)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func decodeWidth(t *testing.T, data []byte) int {
	t.Helper()
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode image: %v", err)
	}
	return decoded.Bounds().Dx()
}

func TestParseTierName(t *testing.T) {
	base, width, ext, ok := ParseTierName("uuid-480.jpg")
	if !ok || base != "uuid" || width != 480 || ext != ".jpg" {
		t.Fatalf("ParseTierName = %q/%d/%q/%v", base, width, ext, ok)
	}
	for _, name := range []string{"uuid.jpg", "uuid-.jpg", "uuid-abc.jpg", "-480.jpg", "uuid-480.", "uuid-0.jpg", "uuid-480"} {
		if _, _, _, ok := ParseTierName(name); ok {
			t.Errorf("ParseTierName(%q) must not parse as a tier", name)
		}
	}
}

func TestParseTierStem(t *testing.T) {
	if _, width, ok := ParseTierStem("uuid-480"); !ok || width != 480 {
		t.Fatalf("ParseTierStem(uuid-480) = %d/%v", width, ok)
	}
	if _, _, ok := ParseTierStem("uuid"); ok {
		t.Error("ParseTierStem(uuid) must not parse as a tier")
	}
}

func TestTierFilenameRoundTrip(t *testing.T) {
	name := TierFilename("uuid", ".jpg", 960)
	base, width, ext, ok := ParseTierName(name)
	if !ok || base != "uuid" || width != 960 || ext != ".jpg" {
		t.Fatalf("round trip failed: %q -> %q/%d/%q", name, base, width, ext)
	}
}

// TestDerivedTierNames 校验「原图名 → 全部档位名」的反推：命名必须与上传期 / 请求期派生完全一致，
// 否则软删清理会漏删或误删。档位名规则：
//   - 既有档位：<base>-<width><原图扩展名>；
//   - WebP 档：<base>-<width>.webp（与源格式解耦，png/jpg 源都会产出）。
func TestDerivedTierNames(t *testing.T) {
	// 可派生原图：返回全部 Widths 档位名（既有 + WebP），且每个都能被 ParseTierName 反解回同一 base/ext。
	for _, ext := range []string{".jpg", ".jpeg", ".png"} {
		got := DerivedTierNames("uuid" + ext)
		if len(got) != len(Widths)*2 {
			t.Fatalf("DerivedTierNames(uuid%s) = %d names, want %d", ext, len(got), len(Widths)*2)
		}
		// 顺序：每个宽度先 .webp，再既有后缀（与 TierExtensionsForSource 一致）。
		for i := 0; i < len(Widths); i++ {
			webpName := got[i*2]
			if webpName != WebPTierFilename("uuid", Widths[i]) {
				t.Fatalf("webp name[%d] = %q, want %q", i, webpName, WebPTierFilename("uuid", Widths[i]))
			}
			if base, width, parsedExt, ok := ParseTierName(webpName); !ok || base != "uuid" || width != Widths[i] || parsedExt != ".webp" {
				t.Fatalf("ParseTierName(%q) round trip = %q/%d/%q/%v", webpName, base, width, parsedExt, ok)
			}
			legacyName := got[i*2+1]
			if legacyName != TierFilename("uuid", ext, Widths[i]) {
				t.Fatalf("legacy name[%d] = %q, want %q", i, legacyName, TierFilename("uuid", ext, Widths[i]))
			}
			if base, width, parsedExt, ok := ParseTierName(legacyName); !ok || base != "uuid" || width != Widths[i] || parsedExt != ext {
				t.Fatalf("ParseTierName(%q) round trip = %q/%d/%q/%v", legacyName, base, width, parsedExt, ok)
			}
		}
	}

	// 不可派生 / 非原图形态：一律返回 nil，避免误算出根本不存在的档位名。
	for _, name := range []string{
		"uuid.webp",        // 不派生的格式
		"uuid.gif",         // 不派生的格式
		"uuid.svg",         // 不派生的格式
		"uuid",             // 无扩展名
		"uuid.",            // 空扩展名
		".jpg",             // 空 base
		"uuid-480.jpg",     // 本身就是档位：不允许档位派生档位
		"uuid-480.webp",    // WebP 档本身就是档位
		"a/b/uuid-960.png", // 档位名（带目录前缀，base 段仍是 …-960）
	} {
		if names := DerivedTierNames(name); names != nil {
			t.Errorf("DerivedTierNames(%q) = %v, want nil", name, names)
		}
	}
}

// TestDerivedTierNamesIgnoresNumericUUIDFalseTier 末段是数字但不是档位目录宽度的原图（如 UUID 尾数）
// 必须照常返回档位名，不能被误判成「档位」而返回 nil（否则该商品档位清不掉，退化成旧行为）。
func TestDerivedTierNamesIgnoresNumericUUIDFalseTier(t *testing.T) {
	names := DerivedTierNames("6f1c-1a2b-446655440000.jpg")
	if len(names) != len(Widths)*2 {
		t.Fatalf("numeric-tail UUID must still derive tiers, got %d", len(names))
	}
}

// TestWebPTierHelpers 校验 WebP 档命名、格式扩展名与原图扩展名映射。
func TestWebPTierHelpers(t *testing.T) {
	if got := WebPTierFilename("uuid", 480); got != "uuid-480.webp" {
		t.Fatalf("WebPTierFilename = %q, want uuid-480.webp", got)
	}
	if got := TierFilenameForTier("uuid", ".png", 480, FormatWEBP); got != "uuid-480.webp" {
		t.Fatalf("TierFilenameForTier(webp) = %q, want uuid-480.webp", got)
	}
	if got := TierFilenameForTier("uuid", ".png", 480, FormatPNG); got != "uuid-480.png" {
		t.Fatalf("TierFilenameForTier(png) = %q, want uuid-480.png", got)
	}
	if got := TierFilenameForTier("uuid", ".jpg", 480, FormatJPEG); got != "uuid-480.jpg" {
		t.Fatalf("TierFilenameForTier(jpeg) = %q, want uuid-480.jpg", got)
	}
	if got := ExtensionForFormat(FormatWEBP); got != "webp" {
		t.Fatalf("ExtensionForFormat(webp) = %q, want webp", got)
	}

	if got := SourceExtensionsForTier(".webp"); len(got) != 3 || got[0] != ".png" || got[1] != ".jpg" || got[2] != ".jpeg" {
		t.Fatalf("SourceExtensionsForTier(.webp) = %v", got)
	}
	if got := SourceExtensionsForTier(".PNG"); len(got) != 3 || got[0] != ".png" || got[1] != ".jpg" || got[2] != ".jpeg" {
		t.Fatalf("SourceExtensionsForTier(.PNG) = %v", got)
	}
	if got := SourceExtensionsForTier(".gif"); got != nil {
		t.Fatalf("SourceExtensionsForTier(.gif) = %v, want nil", got)
	}
	if got := TierExtensionsForSource(".png"); len(got) != 2 || got[0] != ".webp" || got[1] != ".png" {
		t.Fatalf("TierExtensionsForSource(.png) = %v", got)
	}
	if got := TierExtensionsForSource(".gif"); got != nil {
		t.Fatalf("TierExtensionsForSource(.gif) = %v, want nil", got)
	}
	if format, ok := FormatForExtension(".webp"); !ok || format != FormatWEBP {
		t.Fatalf("FormatForExtension(.webp) = %q/%v", format, ok)
	}
	if format, ok := FormatForExtension(".JPEG"); !ok || format != FormatJPEG {
		t.Fatalf("FormatForExtension(.JPEG) = %q/%v", format, ok)
	}
	if _, ok := FormatForExtension(".gif"); ok {
		t.Fatal("FormatForExtension(.gif) must fail")
	}
}

// encodeAlphaPNG 生成一张带半透明像素的 PNG（size×size）。
func encodeAlphaPNG(t *testing.T, size int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			alpha := uint8(255)
			if x < size/2 {
				alpha = 128
			}
			img.SetRGBA(x, y, color.RGBA{uint8(x % 255), uint8(y % 255), uint8((x * y) % 255), alpha})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode alpha png: %v", err)
	}
	return buf.Bytes()
}

func assertWebPBytes(t *testing.T, data []byte) {
	t.Helper()
	if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		t.Fatalf("output is not a WEBP container: % x", data[:min(len(data), 16)])
	}
}

// TestDeriveWebPTiersOpaquePNG 不透明 PNG 源生成 WebP 档：格式、宽度、体积规则。
func TestDeriveWebPTiersOpaquePNG(t *testing.T) {
	original := encodePosterPNG(t, 900)

	tiers, err := DeriveWebPTiers(context.Background(), original, ".png")
	if err != nil {
		t.Fatalf("derive webp tiers: %v", err)
	}
	if len(tiers) == 0 {
		t.Fatal("expected webp tiers for an opaque png")
	}
	for _, tier := range tiers {
		if tier.Format != FormatWEBP {
			t.Errorf("tier %d format = %q, want webp", tier.Width, tier.Format)
		}
		if !IsCanonicalWidth(tier.Width) || tier.Width >= 900 {
			t.Errorf("tier width %d invalid for 900px original", tier.Width)
		}
		if len(tier.Data) >= len(original) {
			t.Errorf("webp tier %d bytes = %d, must be smaller than original %d", tier.Width, len(tier.Data), len(original))
		}
		assertWebPBytes(t, tier.Data)
		if got := decodeWidth(t, tier.Data); got != tier.Width {
			t.Errorf("webp tier width = %d, want %d", got, tier.Width)
		}
	}
}

// TestDeriveWebPTiersSkipsAlphaPNG 带透明通道的 PNG 不生成 WebP 档（保留既有 PNG 档）。
func TestDeriveWebPTiersSkipsAlphaPNG(t *testing.T) {
	original := encodeAlphaPNG(t, 900)
	tiers, err := DeriveWebPTiers(context.Background(), original, ".png")
	if err != nil {
		t.Fatalf("derive webp tiers: %v", err)
	}
	if len(tiers) != 0 {
		t.Fatalf("alpha png must not derive webp tiers, got %d", len(tiers))
	}

	_, err = RenderWebPTier(original, ".png", 480)
	if !errors.Is(err, ErrAlphaNotSupported) {
		t.Fatalf("RenderWebPTier(alpha) err = %v, want ErrAlphaNotSupported", err)
	}
}

// TestDeriveWebPTiersSkipsWiderTiers 上传期派生不放大：更宽档位留给请求期按 not-smaller 拒绝。
func TestDeriveWebPTiersSkipsWiderTiers(t *testing.T) {
	const originalWidth = 1200
	tiers, err := DeriveWebPTiers(context.Background(), encodeJPEG(t, originalWidth, 900), ".jpg")
	if err != nil {
		t.Fatalf("derive webp tiers: %v", err)
	}
	if len(tiers) == 0 {
		t.Fatal("expected webp tiers")
	}
	for _, tier := range tiers {
		if tier.Width >= originalWidth {
			t.Errorf("tier %d must not be derived (no upscaling)", tier.Width)
		}
		if tier.Format != FormatWEBP {
			t.Errorf("tier format = %q, want webp", tier.Format)
		}
	}
}

// TestRenderWebPTierScalesDown 请求期单档渲染：宽度正确、格式为 WebP。
func TestRenderWebPTierScalesDown(t *testing.T) {
	tier, err := RenderWebPTier(encodeJPEG(t, 1200, 900), ".jpg", 960)
	if err != nil {
		t.Fatalf("render webp tier: %v", err)
	}
	if tier.Format != FormatWEBP {
		t.Errorf("format = %q, want webp", tier.Format)
	}
	assertWebPBytes(t, tier.Data)
	if got := decodeWidth(t, tier.Data); got != 960 {
		t.Errorf("width = %d, want 960", got)
	}
}

// TestRenderWebPTierNeverUpscales 不放大：目标宽度不小于原图宽度时 ErrTierNotSmaller。
func TestRenderWebPTierNeverUpscales(t *testing.T) {
	_, err := RenderWebPTier(encodeJPEG(t, 400, 300), ".jpg", 1600)
	if !errors.Is(err, ErrTierNotSmaller) {
		t.Fatalf("err = %v, want ErrTierNotSmaller", err)
	}
}

// encodeLowQualityJPEG 生成一张低质量 JPEG：原图本身很小，
// 768 档 WebP 反而更大，用于覆盖「派生结果不比原图小就不提供」规则。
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

// TestRenderWebPTierRejectsNotSmaller 派生结果不比原图小：WebP 档同样不提供，且 DeriveWebPTiers 不落盘该档。
func TestRenderWebPTierRejectsNotSmaller(t *testing.T) {
	original := encodeLowQualityJPEG(t, 900, 900)
	_, err := RenderWebPTier(original, ".jpg", 768)
	if !errors.Is(err, ErrTierNotSmaller) {
		t.Fatalf("err = %v, want ErrTierNotSmaller", err)
	}

	tiers, err := DeriveWebPTiers(context.Background(), original, ".jpg")
	if err != nil {
		t.Fatalf("derive webp tiers: %v", err)
	}
	for _, tier := range tiers {
		if len(tier.Data) >= len(original) {
			t.Errorf("tier %d bytes = %d must be smaller than original %d", tier.Width, len(tier.Data), len(original))
		}
	}
	for _, tier := range tiers {
		if tier.Width == 768 || tier.Width == 640 || tier.Width == 480 {
			t.Errorf("tier %d must be dropped (not smaller than original)", tier.Width)
		}
	}
}

// TestRenderTierNeverUpscales 目标宽度超过原图宽度时不放大，也不提供该档
// （item 509 决定一）：这种档位与原图等大，按「不比原图小就不提供」回 404。
func TestRenderTierNeverUpscales(t *testing.T) {
	original := encodeJPEG(t, 400, 300)

	_, err := RenderTier(original, ".jpg", 1600)
	if !errors.Is(err, ErrTierNotSmaller) {
		t.Fatalf("render tier err = %v, want ErrTierNotSmaller", err)
	}
}

// TestRenderTierRejectsTierNotSmaller 派生结果不比原图小的档位不提供（item 509 决定一）。
//
// 反面证据：把 RenderTier 里的 tierIsSmaller 判断去掉 ⇒ 本用例红。
func TestRenderTierRejectsTierNotSmaller(t *testing.T) {
	original := encodePalettePNG(t, 900)

	_, err := RenderTier(original, ".png", 640)
	if !errors.Is(err, ErrTierNotSmaller) {
		t.Fatalf("render tier err = %v, want ErrTierNotSmaller", err)
	}
}

// TestDeriveTiersDropsNotSmallerTiers 上传期派生：不比原图小的档位不落盘。
//
// 反面证据：把 DeriveTiers 里的 tierIsSmaller 判断去掉 ⇒ 本用例红。
func TestDeriveTiersDropsNotSmallerTiers(t *testing.T) {
	// 调色板 PNG：原图极小，宽档派生后反而更大 ⇒ 宽档一律不落盘。
	original := encodePalettePNG(t, 900)

	tiers, err := DeriveTiers(context.Background(), original, ".png")
	if err != nil {
		t.Fatalf("derive tiers: %v", err)
	}

	kept := map[int]bool{}
	for _, tier := range tiers {
		kept[tier.Width] = true
		if len(tier.Data) >= len(original) {
			t.Errorf("tier %d bytes = %d, must be smaller than original %d", tier.Width, len(tier.Data), len(original))
		}
	}

	// 判定口径与请求期一致：RenderTier 说不提供的档位，DeriveTiers 也不该落盘。
	dropped := 0
	for _, width := range Widths {
		_, err := RenderTier(original, ".png", width)
		if !errors.Is(err, ErrTierNotSmaller) {
			continue
		}
		dropped++
		if kept[width] {
			t.Errorf("tier %d must be dropped (not smaller than original)", width)
		}
	}
	if dropped == 0 {
		t.Fatal("expected at least one tier to be dropped for a palette png")
	}
	if len(tiers) == 0 {
		t.Fatal("expected the narrow tiers to be kept")
	}
}

// TestDeriveTiersKeepsSmallerTiers 反面：比原图小的档位照常派生。
func TestDeriveTiersKeepsSmallerTiers(t *testing.T) {
	original := encodePosterPNG(t, 900)

	tiers, err := DeriveTiers(context.Background(), original, ".png")
	if err != nil {
		t.Fatalf("derive tiers: %v", err)
	}
	if len(tiers) == 0 {
		t.Fatal("expected some tiers for a poster png")
	}
	for _, tier := range tiers {
		if len(tier.Data) >= len(original) {
			t.Errorf("tier %d bytes = %d, must be smaller than original %d", tier.Width, len(tier.Data), len(original))
		}
	}
}

// TestRenderTierScalesDown 目标宽度小于原图时按比例缩小。
func TestRenderTierScalesDown(t *testing.T) {
	tier, err := RenderTier(encodeJPEG(t, 1200, 900), ".jpg", 960)
	if err != nil {
		t.Fatalf("render tier: %v", err)
	}
	if got := decodeWidth(t, tier.Data); got != 960 {
		t.Errorf("tier width = %d, want 960", got)
	}
}

// TestDeriveTiersSkipsWiderTiers 上传期派生不放大：更宽的档位留给请求期补派生。
func TestDeriveTiersSkipsWiderTiers(t *testing.T) {
	const originalWidth = 1200
	tiers, err := DeriveTiers(context.Background(), encodeJPEG(t, originalWidth, 900), ".jpg")
	if err != nil {
		t.Fatalf("derive tiers: %v", err)
	}

	var want []int
	for _, width := range Widths {
		if width < originalWidth {
			want = append(want, width)
		}
	}
	if len(tiers) != len(want) {
		t.Fatalf("tiers = %d, want %d (all catalog widths below %d): %+v", len(tiers), len(want), originalWidth, tiers)
	}
	for i, tier := range tiers {
		if tier.Width != want[i] {
			t.Errorf("tier[%d].Width = %d, want %d", i, tier.Width, want[i])
		}
		if tier.Width >= originalWidth {
			t.Errorf("tier %d must not be derived (no upscaling)", tier.Width)
		}
	}
}

// TestCatalogCoversDisplayWidths 档位目录要覆盖前台真实的展示宽度 × DPR。
//
// 判据（item 509）：浏览器挑到的档位宽度 ≈ CSS 像素 × DPR。
// 这里把前台的展示宽度与 DPR 列出来，断言浏览器按「不小于需求的最小档位」
// 选出来的宽度不超过需求的 1.5 倍（相邻档位比值 ≤ 1.5 的必然结果）。
func TestCatalogCoversDisplayWidths(t *testing.T) {
	cases := []struct {
		name      string
		cssWidth  int
		dpr       int
		wantWidth int
	}{
		{name: "列表缩略图 44px @1x", cssWidth: 44, dpr: 1, wantWidth: 64},
		{name: "列表缩略图 44px @2x", cssWidth: 44, dpr: 2, wantWidth: 96},
		{name: "列表缩略图 64px @1x", cssWidth: 64, dpr: 1, wantWidth: 64},
		{name: "列表缩略图 64px @2x", cssWidth: 64, dpr: 2, wantWidth: 128},
		{name: "列表缩略图 64px @3x", cssWidth: 64, dpr: 3, wantWidth: 192},
		{name: "商品卡封面 225px @1x", cssWidth: 225, dpr: 1, wantWidth: 240},
		{name: "商品卡封面 225px @2x", cssWidth: 225, dpr: 2, wantWidth: 480},
		{name: "商品卡封面 225px @3x", cssWidth: 225, dpr: 3, wantWidth: 768},
		{name: "详情页主图 560px @1x", cssWidth: 560, dpr: 1, wantWidth: 640},
		{name: "详情页主图 560px @2x", cssWidth: 560, dpr: 2, wantWidth: 1280},
		{name: "详情页主图 560px @3x", cssWidth: 560, dpr: 3, wantWidth: 1600},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			needed := tc.cssWidth * tc.dpr
			picked := 0
			for _, width := range Widths {
				if width >= needed {
					picked = width
					break
				}
			}
			overshoot := false
			if picked == 0 {
				// 需求超过最大档位：只能取最大档（派生不放大）。
				picked = Widths[len(Widths)-1]
				overshoot = true
			}
			if picked != tc.wantWidth {
				t.Errorf("picked tier = %d, want %d", picked, tc.wantWidth)
			}
			if !overshoot && float64(picked) > 1.5*float64(needed) {
				t.Errorf("picked tier %d exceeds 1.5x the needed %dpx", picked, needed)
			}
			if !IsCanonicalWidth(picked) {
				t.Errorf("picked tier %d must be canonical", picked)
			}
		})
	}
}

// TestCatalogRatiosBounded 档位目录的相邻比值必须够密，
// 否则浏览器挑到的档位宽度会离「CSS 像素 × DPR」太远。
func TestCatalogRatiosBounded(t *testing.T) {
	for index := 1; index < len(Widths); index++ {
		ratio := float64(Widths[index]) / float64(Widths[index-1])
		if ratio > 1.5 {
			t.Errorf("ratio %d/%d = %.2f exceeds 1.5", Widths[index], Widths[index-1], ratio)
		}
	}
}

// TestCatalogIsSortedAndUnique 档位目录本身的不变式。
func TestCatalogIsSortedAndUnique(t *testing.T) {
	if len(Widths) == 0 {
		t.Fatal("catalog must not be empty")
	}
	for index, width := range Widths {
		if width <= 0 {
			t.Fatalf("Widths[%d] = %d, want > 0", index, width)
		}
		if index > 0 && width <= Widths[index-1] {
			t.Fatalf("Widths must be strictly ascending, got %v", Widths)
		}
		if !IsCanonicalWidth(width) {
			t.Fatalf("IsCanonicalWidth(%d) must be true", width)
		}
	}
	if IsCanonicalWidth(0) || IsCanonicalWidth(2000) {
		t.Error("widths outside the catalog must not be canonical")
	}
}

var (
	variantURLPattern   = regexp.MustCompile(`getImageVariantUrl\([^)]*?,\s*(\d+)\s*\)`)
	srcSetPattern       = regexp.MustCompile(`getImageSrcSet\([^)]*?,\s*\[([^\]]*)\]`)
	imageWidthsPattern  = regexp.MustCompile(`IMAGE_VARIANT_WIDTHS\s*=\s*\[([^\]]*)\]`)
	numberListExtractor = regexp.MustCompile(`\d+`)
)

// TestFrontendRequestsOnlyCatalogWidths 守住「档位集合只有后端一个事实源」。
//
// 前端镜像了后端的档位目录（前端要按宽度拼档位地址）。这份镜像一旦漂移，
// 前端就会去请求后端不会派生的宽度，重新出现必然 404 的请求。
// 交换验证：把「档位集合来源」与「详情页请求档位」对调（例如前端改成请求 2000），
// 这条测试会红。
func TestFrontendRequestsOnlyCatalogWidths(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	sourceRoot := filepath.Join(root, "frontend", "user", "src")
	if _, err := os.Stat(sourceRoot); err != nil {
		t.Skipf("frontend sources not available: %v", err)
	}

	requested := map[int][]string{}
	err := filepath.WalkDir(sourceRoot, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".ts") && !strings.HasSuffix(path, ".vue") {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		source := string(content)
		relative, _ := filepath.Rel(root, path)
		for _, match := range variantURLPattern.FindAllStringSubmatch(source, -1) {
			width, _ := strconv.Atoi(match[1])
			requested[width] = append(requested[width], relative)
		}
		for _, pattern := range []*regexp.Regexp{srcSetPattern, imageWidthsPattern} {
			for _, match := range pattern.FindAllStringSubmatch(source, -1) {
				for _, number := range numberListExtractor.FindAllString(match[1], -1) {
					width, _ := strconv.Atoi(number)
					requested[width] = append(requested[width], relative)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("scan frontend sources: %v", err)
	}

	if len(requested) == 0 {
		t.Fatal("no frontend image variant request found; the scan is broken")
	}
	for width, sources := range requested {
		t.Logf("frontend requests width %d (%s)", width, strings.Join(sources, ", "))
	}
	for width, sources := range requested {
		if !IsCanonicalWidth(width) {
			t.Errorf("%s requests width %d, which is outside the backend catalog %v", strings.Join(sources, ", "), width, Widths)
		}
	}
}

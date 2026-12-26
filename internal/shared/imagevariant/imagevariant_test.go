package imagevariant

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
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

// TestRenderTierNeverUpscales 目标宽度超过原图宽度时用原图本身，不放大。
func TestRenderTierNeverUpscales(t *testing.T) {
	original := encodeJPEG(t, 400, 300)

	tier, err := RenderTier(original, ".jpg", 1600)
	if err != nil {
		t.Fatalf("render tier: %v", err)
	}
	if !bytes.Equal(tier.Data, original) {
		t.Error("tier wider than original must reuse the original bytes")
	}
	if tier.Width != 1600 {
		t.Errorf("tier width = %d, want 1600", tier.Width)
	}
	if tier.Format != FormatJPEG {
		t.Errorf("tier format = %q, want jpeg", tier.Format)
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

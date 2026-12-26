package imagevariant

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"testing"
)

// newRGBA 造一张指定尺寸、指定颜色的 RGBA 图。
func newRGBA(width, height int, fill color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, fill)
		}
	}
	return img
}

// TestScaleAreaAverageAveragesSourcePixels 面积平均：目标像素 = 覆盖区域内源像素的平均值。
func TestScaleAreaAverageAveragesSourcePixels(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 2, 2))
	src.SetRGBA(0, 0, color.RGBA{0, 0, 0, 255})
	src.SetRGBA(1, 0, color.RGBA{100, 100, 100, 255})
	src.SetRGBA(0, 1, color.RGBA{200, 200, 200, 255})
	src.SetRGBA(1, 1, color.RGBA{255, 255, 255, 255})

	scaled := scaleAreaAverage(src, 1, 1)
	if got := scaled.RGBAAt(0, 0); got.R != 139 || got.G != 139 || got.B != 139 {
		t.Errorf("1x1 = %v, want each channel 139 (average of 0/100/200/255)", got)
	}
}

// TestScaleAreaAverageBlendsPartialCoverage 非整数比例时按覆盖面积加权，
// 不能简单丢像素（那样会丢内容）或取最近邻（那样会混叠）。
func TestScaleAreaAverageBlendsPartialCoverage(t *testing.T) {
	// 2×1 的图缩到 1×1：两个源像素各占一半 → 结果是两者均值的一半和。
	src := image.NewRGBA(image.Rect(0, 0, 2, 1))
	src.SetRGBA(0, 0, color.RGBA{0, 0, 0, 255})
	src.SetRGBA(1, 0, color.RGBA{200, 0, 0, 255})

	scaled := scaleAreaAverage(src, 1, 1)
	if got := scaled.RGBAAt(0, 0).R; got != 100 {
		t.Errorf("1x1 red = %d, want 100 (average of 0 and 200)", got)
	}
}

// TestScaleAreaAverageKeepsFlatImageFlat 纯色图缩放后仍是纯色（不能出现插值噪声）。
func TestScaleAreaAverageKeepsFlatImageFlat(t *testing.T) {
	src := newRGBA(64, 64, color.RGBA{12, 34, 56, 255})

	scaled := scaleAreaAverage(src, 16, 16)
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			if got := scaled.RGBAAt(x, y); got.R != 12 || got.G != 34 || got.B != 56 || got.A != 255 {
				t.Fatalf("(%d,%d) = %v, want {12 34 56 255}", x, y, got)
			}
		}
	}
}

// TestScaleAreaAveragePreservesAlpha 透明像素按 premultiplied 平均：alpha 不会被抬高。
func TestScaleAreaAveragePreservesAlpha(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 2, 1))
	src.SetRGBA(0, 0, color.RGBA{0, 0, 0, 0})
	src.SetRGBA(1, 0, color.RGBA{255, 255, 255, 255})

	scaled := scaleAreaAverage(src, 1, 1)
	got := scaled.RGBAAt(0, 0)
	if got.A != 127 && got.A != 128 {
		t.Errorf("alpha = %d, want ~128 (half covered)", got.A)
	}
	if got.R > 200 {
		t.Errorf("red = %d, want ~128 (premultiplied average)", got.R)
	}
}

// TestToRGBAConvertsNonRGBA 非 RGBA 的解码结果（YCbCr/NRGBA）也能转成 RGBA。
func TestToRGBAConvertsNonRGBA(t *testing.T) {
	rgba := newRGBA(8, 8, color.RGBA{10, 20, 30, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, rgba); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	decoded, _, err := image.Decode(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}

	converted := toRGBA(decoded)
	if converted.Rect.Dx() != 8 || converted.Rect.Dy() != 8 {
		t.Fatalf("converted size = %v, want 8x8", converted.Rect)
	}
	if got := converted.RGBAAt(4, 4); got.R != 10 || got.G != 20 || got.B != 30 || got.A != 255 {
		t.Errorf("converted pixel = %v, want {10 20 30 255}", got)
	}
}

// TestSmallTierIsSmallerThanOriginal 小档位必须比原图小：
// 档位存在的意义就是省流量，缩放后字节反而变大说明缩放/编码出了问题。
func TestSmallTierIsSmallerThanOriginal(t *testing.T) {
	// 一张有大面积纯色 + 少量细节的图（商品图常见形态）。
	img := image.NewRGBA(image.Rect(0, 0, 900, 900))
	for y := 0; y < 900; y++ {
		for x := 0; x < 900; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x % 7 * 30), uint8(y % 5 * 40), 40, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	original := buf.Bytes()

	tiers, err := DeriveTiers(context.Background(), original, ".png")
	if err != nil {
		t.Fatalf("derive tiers: %v", err)
	}
	if len(tiers) == 0 {
		t.Fatal("expected tiers for a 900px png")
	}
	for _, tier := range tiers {
		if len(tier.Data) >= len(original) {
			t.Errorf("tier %d bytes = %d, must be smaller than original %d", tier.Width, len(tier.Data), len(original))
		}
	}
}

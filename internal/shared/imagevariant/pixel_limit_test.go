package imagevariant

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"strings"
	"testing"
)

// craftPNGHeader 生成一个只有 PNG 签名与 IHDR 块的字节流：
// 宽高可以任意指定（模拟「小文件大尺寸」的超大图），
// 但没有 IDAT 像素数据，因此 image.Decode 一定失败，
// 只有 image.DecodeConfig（只读图片头）能读出宽高。
//
// 这正是「上限判断必须发生在解码之前」可被测试的前提：
// 如果实现先解码再判上限，这个样本会先以「解码失败」告终，
// 而不是以 ErrPixelLimitExceeded 告终。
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

// encodeJPEGBytes 生成指定宽高的真实 JPEG（可以被完整解码）。
func encodeJPEGBytes(t *testing.T, width, height int) []byte {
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

// TestMaxDecodablePixelBudgetMatchesMemoryBudget 上限常量必须与内存算式自洽：
// 像素上限 × 每像素字节数 × 中间产物系数 == 内存上限。
func TestMaxDecodablePixelBudgetMatchesMemoryBudget(t *testing.T) {
	estimate := int64(MaxDecodablePixels) * decodeBytesPerPixel * decodeMemoryFactor
	if estimate != int64(MaxDecodeMemoryBytes) {
		t.Fatalf("pixel budget estimate = %d bytes, want %d", estimate, int64(MaxDecodeMemoryBytes))
	}
	if int64(MaxDecodablePixels) != 4096*4096 {
		t.Fatalf("MaxDecodablePixels = %d, want 4096*4096 (与默认上传策略 max_width/max_height 对齐)", int64(MaxDecodablePixels))
	}
}

// TestCheckDecodableAllowsSmallImage 小图（480×480）预算内：允许解码。
func TestCheckDecodableAllowsSmallImage(t *testing.T) {
	if err := CheckDecodable(encodeJPEGBytes(t, 480, 480)); err != nil {
		t.Fatalf("CheckDecodable(480x480) = %v, want nil", err)
	}
}

// TestCheckDecodableAllowsLargeImageWithinBudget 正常大图（4000×3000 = 12MP）
// 在预算内：允许解码（4000*3000 = 12,000,000 ≤ 16,777,216）。
func TestCheckDecodableAllowsLargeImageWithinBudget(t *testing.T) {
	if err := CheckDecodable(encodeJPEGBytes(t, 4000, 3000)); err != nil {
		t.Fatalf("CheckDecodable(4000x3000) = %v, want nil", err)
	}
}

// TestCheckDecodableRejectsOversizedPixelBudget 超大图（12000×9000 = 108MP）
// 预算外：必须拒绝，且错误是 ErrPixelLimitExceeded。
func TestCheckDecodableRejectsOversizedPixelBudget(t *testing.T) {
	err := CheckDecodable(craftPNGHeader(t, 12000, 9000))
	if !errors.Is(err, ErrPixelLimitExceeded) {
		t.Fatalf("CheckDecodable(12000x9000) = %v, want ErrPixelLimitExceeded", err)
	}
	if !strings.Contains(err.Error(), "12000x9000") {
		t.Errorf("error must mention dimensions, got %v", err)
	}
}

// TestRenderTierRejectsOversizedBeforeDecode 反面证据（item 862）：
// 上限判断必须发生在 image.Decode 之前。
//
// 样本是一张「头声明 12000×9000、但没有像素数据」的 PNG：
// 若实现先解码再判上限，得到的会是解码错误而不是 ErrPixelLimitExceeded。
// 因此删掉上限判断、或把上限判断挪到解码之后，这条测试都会红。
func TestRenderTierRejectsOversizedBeforeDecode(t *testing.T) {
	data := craftPNGHeader(t, 12000, 9000)

	_, err := RenderTier(data, ".png", 480)
	if !errors.Is(err, ErrPixelLimitExceeded) {
		t.Fatalf("RenderTier error = %v, want ErrPixelLimitExceeded (必须先判上限再解码)", err)
	}
	if strings.Contains(err.Error(), "解码图片失败") {
		t.Errorf("error must not be a decode failure, got %v", err)
	}
}

// TestDeriveTiersRejectsOversizedBeforeDecode 上传期派生同样必须先判上限。
func TestDeriveTiersRejectsOversizedBeforeDecode(t *testing.T) {
	data := craftPNGHeader(t, 12000, 9000)

	_, err := DeriveTiers(context.Background(), data, ".png")
	if !errors.Is(err, ErrPixelLimitExceeded) {
		t.Fatalf("DeriveTiers error = %v, want ErrPixelLimitExceeded (必须先判上限再解码)", err)
	}
}

// TestRenderTierDecodesImageWithinPixelBudget 正常大图（4000×3000）在预算内：
// 正常进入解码路径并按目标宽度缩放。
func TestRenderTierDecodesImageWithinPixelBudget(t *testing.T) {
	tier, err := RenderTier(encodeJPEGBytes(t, 4000, 3000), ".jpg", 480)
	if err != nil {
		t.Fatalf("RenderTier(4000x3000) error = %v", err)
	}
	if got := decodeWidth(t, tier.Data); got != 480 {
		t.Errorf("tier width = %d, want 480", got)
	}
}

// TestRenderTierRejectsCorruptImage 损坏/非图片：报解析错误（不是超限错误），
// 调用方据此回 404，而不是把它误当成「超限 → 回原图字节」。
func TestRenderTierRejectsCorruptImage(t *testing.T) {
	for _, data := range [][]byte{
		[]byte("not-an-image"),
		encodeJPEGBytes(t, 64, 64)[:20], // 截断的 JPEG：头可读，完整解码会失败
	} {
		_, err := RenderTier(data, ".jpg", 480)
		if err == nil {
			t.Fatal("RenderTier must fail on corrupt image")
		}
		if errors.Is(err, ErrPixelLimitExceeded) {
			t.Errorf("corrupt image must not report pixel limit, got %v", err)
		}
	}
}

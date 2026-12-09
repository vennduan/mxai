package application

// 缩略档位派生：把上传的原图按固定宽度缩小并编码。
// 只依赖标准库与仓库已有的 golang.org/x/image（纯 Go，无 cgo）。
// 不使用 WebP 编码：x/image 只有 WebP 解码器，没有编码器。

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"strings"

	xdraw "golang.org/x/image/draw"

	_ "golang.org/x/image/webp"
)

// variantWidths 是派生档位的目标宽度，升序；宽于原图的档位会被跳过（不放大）。
var variantWidths = []int{480, 960, 1600}

const variantJPEGQuality = 82

const (
	variantFormatJPEG = "jpeg"
	variantFormatPNG  = "png"
)

// derivedVariant 是内存中已编码完成的档位。
type derivedVariant struct {
	Width  int
	Data   []byte
	Format string
}

// isDerivableImage 判断该 MIME 是否适合生成静止帧档位。
// 前端 utils/image.ts 的 getImageVariantUrl 按后缀推导档位地址，推导集合必须与这里一致：
// 只派生 jpg/png，档位后缀才能与原图后缀对上（不会拼出必然 404 的地址）。
//   - GIF 会丢动画，不派生；
//   - WebP 不派生：x/image 只有 WebP 解码器、没有编码器，转成 JPEG 等于降质，
//     与「详情页能放大看清」冲突；
//   - SVG 是矢量，不派生。
func isDerivableImage(mimeType string) bool {
	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "image/jpeg", "image/png":
		return true
	default:
		return false
	}
}

// deriveVariants 解码原图并按 variantWidths 生成档位。
// ctx 在每个档位前检查，取消后立即返回，避免超时后继续消耗 CPU。
func deriveVariants(ctx context.Context, data []byte, sourceExt string) ([]derivedVariant, error) {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("解码图片失败: %w", err)
	}

	bounds := src.Bounds()
	srcWidth, srcHeight := bounds.Dx(), bounds.Dy()
	if srcWidth <= 0 || srcHeight <= 0 {
		return nil, fmt.Errorf("图片尺寸无效: %dx%d", srcWidth, srcHeight)
	}

	format := deriveOutputFormat(src, sourceExt)
	variants := make([]derivedVariant, 0, len(variantWidths))
	for _, width := range variantWidths {
		if err := ctx.Err(); err != nil {
			return variants, err
		}
		if width >= srcWidth {
			continue
		}
		height := int(math.Round(float64(srcHeight) * float64(width) / float64(srcWidth)))
		if height < 1 {
			height = 1
		}

		dst := image.NewRGBA(image.Rect(0, 0, width, height))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, bounds, xdraw.Src, nil)

		var buf bytes.Buffer
		if format == variantFormatPNG {
			err = png.Encode(&buf, dst)
		} else {
			err = jpeg.Encode(&buf, dst, &jpeg.Options{Quality: variantJPEGQuality})
		}
		if err != nil {
			return variants, fmt.Errorf("编码 %dpx 档位失败: %w", width, err)
		}
		variants = append(variants, derivedVariant{Width: width, Data: buf.Bytes(), Format: format})
	}
	return variants, nil
}

// variantExtension 返回档位文件扩展名（不含点）。
func variantExtension(format string) string {
	if format == variantFormatPNG {
		return "png"
	}
	return "jpg"
}

// deriveOutputFormat 决定档位的编码格式。
// 规则必须让前端能从原图 URL 推导出档位 URL（前端不知道 alpha），因此：
//   - .png 源一律输出 PNG（透明像素不丢，档位名可预测为 -480.png）；
//   - 其余源一律输出 JPEG。
//
// 不派生的格式（webp/gif/svg）不会进入这里，见 isDerivableImage。
func deriveOutputFormat(src image.Image, sourceExt string) string {
	ext := strings.ToLower(strings.TrimSpace(sourceExt))
	if ext == ".png" {
		return variantFormatPNG
	}
	if imageHasAlpha(src) {
		return variantFormatPNG
	}
	return variantFormatJPEG
}

// imageHasAlpha 扫描像素判断是否含半透明或全透明像素。
func imageHasAlpha(src image.Image) bool {
	switch src.(type) {
	case *image.NRGBA, *image.NRGBA64, *image.RGBA, *image.RGBA64, *image.Paletted:
	default:
		return false
	}
	bounds := src.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if _, _, _, a := src.At(x, y).RGBA(); a != 0xffff {
				return true
			}
		}
	}
	return false
}

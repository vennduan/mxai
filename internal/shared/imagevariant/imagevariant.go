// Package imagevariant 是商品图「缩略档位」的唯一事实源。
//
// 档位集合（Widths）、档位文件名规则、档位渲染规则都只在这里定义一次：
// 上传期派生（internal/modules/upload）与请求期补派生
// （internal/platform/http/uploadfs）都调用这里的函数，两边不会各写一份推导逻辑。
//
// 关键不变式：**只要原图可派生（jpg/png），请求目录内的任一档位都必须返回 200**。
// 档位缺失时由请求期补派生（不放大：目标宽度超过原图宽度时用原图本身），
// 因此前端不需要（也无法）判断某个档位是否存在。
package imagevariant

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"path"
	"strconv"
	"strings"

	xdraw "golang.org/x/image/draw"

	_ "golang.org/x/image/webp"
)

// Widths 是后端派生的档位目录（升序）。
//
// 前端只能请求这里的宽度：不在集合内的宽度不会被补派生（返回 404）。
// 前端镜像这份列表的约束由 internal/shared/imagevariant 的契约测试守住。
var Widths = []int{480, 960, 1600}

// JPEGQuality 是派生档位的 JPEG 编码质量。
const JPEGQuality = 82

// 派生档位的编码格式。
const (
	FormatJPEG = "jpeg"
	FormatPNG  = "png"
)

// Tier 是已编码完成的一个档位。
type Tier struct {
	Width  int
	Data   []byte
	Format string
}

// IsCanonicalWidth 判断宽度是否在档位目录内。
func IsCanonicalWidth(width int) bool {
	for _, candidate := range Widths {
		if candidate == width {
			return true
		}
	}
	return false
}

// DerivableExtension 判断扩展名对应的原图是否可派生档位。
// 与 IsDerivableMIME 一致：只派生 jpeg/png。
func DerivableExtension(ext string) bool {
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case ".jpg", ".jpeg", ".png":
		return true
	default:
		return false
	}
}

// IsDerivableMIME 判断该 MIME 是否适合生成静止帧档位。
//
// 前端 utils/image.ts 的 getImageVariantUrl 按后缀推导档位地址，推导集合必须与这里一致：
// 只派生 jpg/png，档位后缀才能与原图后缀对上（不会拼出必然 404 的地址）。
//   - GIF 会丢动画，不派生；
//   - WebP 不派生：x/image 只有 WebP 解码器、没有编码器，转成 JPEG 等于降质，
//     与「详情页能放大看清」冲突；
//   - SVG 是矢量，不派生。
func IsDerivableMIME(mimeType string) bool {
	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "image/jpeg", "image/png":
		return true
	default:
		return false
	}
}

// ParseTierName 解析档位文件名，形如 "<base>-<width>.<ext>"。
//
// 解析成功不代表该档位真的存在，只说明这个名字长得像档位；
// 是否存在由调用方（文件系统）判断。
func ParseTierName(name string) (base string, width int, ext string, ok bool) {
	dot := strings.LastIndex(name, ".")
	if dot <= 0 || dot == len(name)-1 {
		return "", 0, "", false
	}
	ext = name[dot:]
	stem := name[:dot]
	dash := strings.LastIndex(stem, "-")
	if dash <= 0 || dash == len(stem)-1 {
		return "", 0, "", false
	}
	width, err := strconv.Atoi(stem[dash+1:])
	if err != nil || width <= 0 {
		return "", 0, "", false
	}
	return stem[:dash], width, ext, true
}

// ParseTierStem 解析不含扩展名的档位主干（形如 "<base>-<width>"）。
func ParseTierStem(stem string) (base string, width int, ok bool) {
	dash := strings.LastIndex(stem, "-")
	if dash <= 0 || dash == len(stem)-1 {
		return "", 0, false
	}
	width, err := strconv.Atoi(stem[dash+1:])
	if err != nil || width <= 0 {
		return "", 0, false
	}
	return stem[:dash], width, true
}

// TierFilename 按档位命名规则拼出文件名：<base>-<width>.<ext>。
// ext 必须沿用原图扩展名，前端才能从原图 URL 推导出同一个档位地址。
func TierFilename(base, ext string, width int) string {
	return fmt.Sprintf("%s-%d%s", base, width, ext)
}

// DeriveTiers 解码原图并按 Widths 生成档位（上传期使用）。
//
// 目标宽度不小于原图宽度的档位会被跳过：派生不做放大（放大只会糊，不会多信息），
// 跳过的档位由请求期补派生兜底（同样不放大，用原图本身）。
// ctx 在每个档位前检查，取消后立即返回，避免超时后继续消耗 CPU。
func DeriveTiers(ctx context.Context, data []byte, sourceExt string) ([]Tier, error) {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("解码图片失败: %w", err)
	}

	bounds := src.Bounds()
	srcWidth, srcHeight := bounds.Dx(), bounds.Dy()
	if srcWidth <= 0 || srcHeight <= 0 {
		return nil, fmt.Errorf("图片尺寸无效: %dx%d", srcWidth, srcHeight)
	}

	format := outputFormat(src, sourceExt)
	tiers := make([]Tier, 0, len(Widths))
	for _, width := range Widths {
		if err := ctx.Err(); err != nil {
			return tiers, err
		}
		if width >= srcWidth {
			continue
		}
		encoded, err := encodeScaled(src, bounds, srcWidth, srcHeight, width, format)
		if err != nil {
			return tiers, err
		}
		tiers = append(tiers, Tier{Width: width, Data: encoded, Format: format})
	}
	return tiers, nil
}

// RenderTier 为单个宽度渲染档位（请求期补派生使用）。
//
// 不放大：目标宽度不小于原图宽度时直接返回原图字节，
// 保证「请求的档位一定存在」，同时不产生糊掉的放大图。
func RenderTier(data []byte, sourceExt string, width int) (Tier, error) {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return Tier{}, fmt.Errorf("解码图片失败: %w", err)
	}
	bounds := src.Bounds()
	srcWidth, srcHeight := bounds.Dx(), bounds.Dy()
	if srcWidth <= 0 || srcHeight <= 0 {
		return Tier{}, fmt.Errorf("图片尺寸无效: %dx%d", srcWidth, srcHeight)
	}
	format := outputFormat(src, sourceExt)
	if width >= srcWidth {
		return Tier{Width: width, Data: data, Format: format}, nil
	}
	encoded, err := encodeScaled(src, bounds, srcWidth, srcHeight, width, format)
	if err != nil {
		return Tier{}, err
	}
	return Tier{Width: width, Data: encoded, Format: format}, nil
}

// encodeScaled 等比缩放到目标宽度并编码。
func encodeScaled(src image.Image, bounds image.Rectangle, srcWidth, srcHeight, width int, format string) ([]byte, error) {
	height := int(math.Round(float64(srcHeight) * float64(width) / float64(srcWidth)))
	if height < 1 {
		height = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, bounds, xdraw.Src, nil)

	var buf bytes.Buffer
	var err error
	if format == FormatPNG {
		err = png.Encode(&buf, dst)
	} else {
		err = jpeg.Encode(&buf, dst, &jpeg.Options{Quality: JPEGQuality})
	}
	if err != nil {
		return nil, fmt.Errorf("编码 %dpx 档位失败: %w", width, err)
	}
	return buf.Bytes(), nil
}

// outputFormat 决定档位的编码格式。
// 规则必须让前端能从原图 URL 推导出档位 URL（前端不知道 alpha），因此：
//   - .png 源一律输出 PNG（透明像素不丢，档位名可预测为 -480.png）；
//   - 其余源一律输出 JPEG。
//
// 不派生的格式（webp/gif/svg）不会进入这里，见 IsDerivableMIME。
func outputFormat(src image.Image, sourceExt string) string {
	ext := strings.ToLower(strings.TrimSpace(sourceExt))
	if ext == ".png" {
		return FormatPNG
	}
	if imageHasAlpha(src) {
		return FormatPNG
	}
	return FormatJPEG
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

// ExtensionForFormat 返回档位文件扩展名（不含点）。
func ExtensionForFormat(format string) string {
	if format == FormatPNG {
		return "png"
	}
	return "jpg"
}

// IsVariantPath 判断一个 URL 路径是否长得像档位请求。
func IsVariantPath(urlPath string) bool {
	base := path.Base(urlPath)
	_, _, _, ok := ParseTierName(base)
	return ok
}

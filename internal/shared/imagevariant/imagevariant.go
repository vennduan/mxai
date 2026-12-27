// Package imagevariant 是商品图「缩略档位」的唯一事实源。
//
// 档位集合（Widths）、档位文件名规则、档位渲染规则都只在这里定义一次：
// 上传期派生（internal/modules/upload）与请求期补派生
// （internal/platform/http/uploadfs）都调用这里的函数，两边不会各写一份推导逻辑。
//
// 两条不变式：
//
//  1. 请求目录内的档位**要么 200（提供该档），要么 404（该档不存在且不派生）**。
//     缺档由请求期补派生兜底（不放大：目标宽度超过原图宽度时用原图本身）。
//  2. **不比原图小的档位一律不提供**（落盘不写、请求期派生也不返回，返回 404）：
//     档位的意义是省流量，派生出来反而更大就没有存在的意义；
//     否则浏览器会为「更窄的尺寸」挑到反而更大的文件，白白浪费流量。
//     前端因此必须能处理 404：图片加载失败时去掉 srcset、回落原图。
package imagevariant

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"path"
	"strconv"
	"strings"

	_ "golang.org/x/image/webp"
)

// Widths 是后端派生的档位目录（升序）。
//
// 前端只能请求这里的宽度：不在集合内的宽度不会被补派生（返回 404）。
// 前端镜像这份列表的约束由 internal/shared/imagevariant 的契约测试守住。
//
// 档位按「展示宽度 × DPR」铺：相邻两档的比值 ≤ 1.5，浏览器按 DPR 落到哪一档，
// 实际下载的像素宽度都落在 CSS 像素 × DPR 的 ~1.2 倍以内（判据：档位宽度 ≈ CSS 像素 × DPR）。
//
//	用途              CSS 宽   DPR1 → 档位   DPR2 → 档位   DPR3 → 档位
//	列表缩略图          44px    64           96            128
//	详情页缩略图        64px    64           128           192
//	商品卡封面         225px    240          480           768
//	详情页主图         556px    640          1280          1600
var Widths = []int{64, 96, 128, 160, 192, 240, 288, 384, 480, 640, 768, 960, 1280, 1600}

// JPEGQuality 是派生档位的 JPEG 编码质量。
const JPEGQuality = 82

// ErrTierNotSmaller 表示「派生档位不比原图小」，该档不提供（调用方回 404）。
//
// 档位的价值在于「同一张图、更小一点」。派生结果不比原图小，说明这一档没有意义：
// 浏览器按宽度挑档时反而会挑到一个更大的文件，比直接用原图还费流量。
var ErrTierNotSmaller = errors.New("档位不比原图小，不提供该档")

// tierIsSmaller 判断派生档位是否值得提供：必须严格小于原图的字节数。
func tierIsSmaller(tier []byte, original []byte) bool {
	return len(tier) < len(original)
}

// 解码内存上限（唯一事实源）：上传期派生与请求期补派生共用这一套常量。
//
// 为什么限制「解码后的像素总量」而不是只限制文件体积：
// 一张 10MB 的 JPEG 可以是 12000×9000（108MP），image.Decode 会按像素分配整幅位图
// （RGBA8888 约 430MB），并发 2 个补派生就是 860MB，2 核小容器会被 OOM killer 干掉。
// 文件体积上限（上传 10MB / 补派生 32MB）挡不住这种「小文件大尺寸」。
//
// 估算口径：像素数 × 4 字节（RGBA8888）× 2（解码器内部缓冲 + 缩放目标 + 编码缓冲）。
// 上限 128MiB ⇒ 像素上限 16Mi 像素（= 4096×4096，与默认上传策略
// upload.max_width/max_height=4096 对齐：默认策略允许的最大图恰好还在预算内）。
// 请求期补派生并发 2 槽位，峰值估算约 256MiB。
const (
	// decodeBytesPerPixel 是单个像素解码后的字节数（RGBA8888）。
	decodeBytesPerPixel = 4
	// decodeMemoryFactor 覆盖解码中间产物带来的冗余（解码器缓冲 + 缩放目标 + 编码缓冲）。
	decodeMemoryFactor = 2
	// MaxDecodeMemoryBytes 是单次图片解码允许的估算内存上限。
	MaxDecodeMemoryBytes = 128 << 20
	// MaxDecodablePixels 是由 MaxDecodeMemoryBytes 推出的像素总量上限。
	MaxDecodablePixels = MaxDecodeMemoryBytes / (decodeBytesPerPixel * decodeMemoryFactor)
)

// ErrPixelLimitExceeded 表示图片解码后的内存估算超过上限。
//
// 调用方必须把它当成「不要解码」的信号（而不是解码失败）：
// 超限时宁可回原图字节，也不要为了派生一张缩略图把进程内存打爆。
var ErrPixelLimitExceeded = errors.New("图片解码内存超限")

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

// DerivedTierNames 返回某个原图文件名对应的全部档位文件名（只给文件名，不含目录）。
//
// 用途：软删商品时按「原图 → 派生档」反推需要清理的文件名（原图本身保留）。
// 命名与上传期（generateVariants）、请求期（serveDerivedVariant/cacheVariant）完全一致，
// 都用 TierFilename(base, <源扩展名>, width)，因此这里列出的档位名就是磁盘上真实会出现的那些。
//
// 规则：
//   - name 必须形如 "<base>.<ext>"，且 ext 可派生（jpg/jpeg/png）；否则返回 nil。
//     磁盘上档位扩展名 == 原图扩展名（内容格式可能与扩展名不同，但文件名以扩展名为准）。
//   - name 本身是档位（形如 "<base>-<width>.<ext>"）时返回 nil：不允许「档位派生档位」，
//     与请求期 handler 的 ParseTierStem 守卫一致。
//   - 不判断「档位是否真的落盘」（那是文件系统的事）；对不存在的档位执行删除即为空操作。
func DerivedTierNames(name string) []string {
	dot := strings.LastIndex(name, ".")
	if dot <= 0 || dot == len(name)-1 {
		return nil
	}
	ext := name[dot:]
	if !DerivableExtension(ext) {
		return nil
	}
	base := name[:dot]
	// 档位判定与请求期 handler 对齐：主干结尾是「-<档位目录内的宽度>」才算档位。
	// 只看 ParseTierStem 会把末段恰好是全数字的 UUID 原图（如 …-446655440000.jpg）
	// 误判成档位；加上 IsCanonicalWidth 后误判需要末段正好等于某个档位宽度，实际不可能。
	// 误判的后果是「跳过清理、留下孤儿档」，绝不会删错文件。
	if tierBase, width, isTier := ParseTierStem(base); isTier && tierBase != "" && IsCanonicalWidth(width) {
		return nil
	}
	names := make([]string, 0, len(Widths))
	for _, width := range Widths {
		names = append(names, TierFilename(base, ext, width))
	}
	return names
}

// inspectDimensions 只读图片头（不解码像素），返回宽高与像素总量。
//
// 用 image.DecodeConfig 而不是 image.Decode：前者只解析文件头（PNG 的 IHDR /
// JPEG 的 SOF 标记），内存开销是常数级；后者会按像素分配整幅位图。
func inspectDimensions(data []byte) (width, height int, pixels int64, err error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, 0, fmt.Errorf("解析图片头失败: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return 0, 0, 0, fmt.Errorf("图片尺寸无效: %dx%d", cfg.Width, cfg.Height)
	}
	return cfg.Width, cfg.Height, int64(cfg.Width) * int64(cfg.Height), nil
}

// CheckDecodable 判断 data 解码后的内存估算是否在上限内。
//
// 超限返回 ErrPixelLimitExceeded，且本函数**不会**调用 image.Decode：
// 这正是它存在的意义——image.Decode 会在解码瞬间按像素分配几百 MB。
// 调用方应在 image.Decode 之前先问它。
func CheckDecodable(data []byte) error {
	width, height, pixels, err := inspectDimensions(data)
	if err != nil {
		return err
	}
	if pixels > MaxDecodablePixels {
		return fmt.Errorf("%w: %dx%d = %d 像素，估算 %d 字节 > 上限 %d 字节",
			ErrPixelLimitExceeded, width, height, pixels,
			pixels*decodeBytesPerPixel*decodeMemoryFactor, int64(MaxDecodeMemoryBytes))
	}
	return nil
}

// DeriveTiers 解码原图并按 Widths 生成档位（上传期使用）。
//
// 目标宽度不小于原图宽度的档位会被跳过：派生不做放大（放大只会糊，不会多信息），
// 跳过的档位由请求期补派生兜底（同样不放大，用原图本身）。
// ctx 在每个档位前检查，取消后立即返回，避免超时后继续消耗 CPU。
//
// 解码前先做内存预算检查：超限返回 ErrPixelLimitExceeded 且不解码，
// 调用方据此跳过派生（上传本身不算失败）。
func DeriveTiers(ctx context.Context, data []byte, sourceExt string) ([]Tier, error) {
	if err := CheckDecodable(data); err != nil {
		return nil, err
	}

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
		encoded, err := encodeScaled(src, srcWidth, srcHeight, width, format)
		if err != nil {
			return tiers, err
		}
		if !tierIsSmaller(encoded, data) {
			// 不比原图小就不落盘：浏览器为「更窄的尺寸」挑档时不该挑到更大的文件。
			continue
		}
		tiers = append(tiers, Tier{Width: width, Data: encoded, Format: format})
	}
	return tiers, nil
}

// RenderTier 为单个宽度渲染档位（请求期补派生使用）。
//
// 不放大：目标宽度不小于原图宽度时直接返回原图字节，
// 保证「请求的档位一定存在」，同时不产生糊掉的放大图。
//
// 解码前先做内存预算检查：超限返回 ErrPixelLimitExceeded 且不解码，
// 调用方据此回原图字节（200），而不是把进程内存打爆。
func RenderTier(data []byte, sourceExt string, width int) (Tier, error) {
	if err := CheckDecodable(data); err != nil {
		return Tier{}, err
	}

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
		// 不放大：目标宽度不小于原图宽度时用原图本身。
		// 这种档位与原图等大，按「不比原图小就不提供」的规则不提供（ErrTierNotSmaller）。
		return Tier{}, ErrTierNotSmaller
	}
	encoded, err := encodeScaled(src, srcWidth, srcHeight, width, format)
	if err != nil {
		return Tier{}, err
	}
	if !tierIsSmaller(encoded, data) {
		return Tier{}, ErrTierNotSmaller
	}
	return Tier{Width: width, Data: encoded, Format: format}, nil
}

// encodeScaled 等比缩放到目标宽度并编码。
func encodeScaled(src image.Image, srcWidth, srcHeight, width int, format string) ([]byte, error) {
	height := int(math.Round(float64(srcHeight) * float64(width) / float64(srcWidth)))
	if height < 1 {
		height = 1
	}
	dst := scaleImage(src, width, height)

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

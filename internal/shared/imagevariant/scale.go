package imagevariant

import (
	"image"
	"image/draw"

	xdraw "golang.org/x/image/draw"
)

// UseAreaAverageScaler 是档位缩放算法的**单一开关**（item 509 决定二）。
//
//	true  = 面积平均（box filter）：不混叠，PNG 编码后更小，代价是画面略柔；
//	false = CatmullRom：更锐利，大比例降采样会振铃，PNG 编码后更大。
//
// 要回退到 CatmullRom：把这里改成 false 即可（其余代码不用动）。
const UseAreaAverageScaler = true

// toRGBA 把解码后的图片转成左上角为原点的 *image.RGBA（premultiplied alpha）。
//
// 档位缩放只在 *image.RGBA 上做（见 scaleAreaAverage）：
// PNG 解码结果是 *image.RGBA / *image.NRGBA，JPEG 是 *image.YCbCr，
// 直接按各自的内部表示做面积平均要各写一份，统一转成 RGBA 只需一份实现。
//
// 内存代价：4096×4096 的原图解码后约 67MB，转 RGBA 再多一份 67MB，
// 与解码内存预算（像素数 × 4 字节 × 2）一致，见 MaxDecodeMemoryBytes。
func toRGBA(src image.Image) *image.RGBA {
	bounds := src.Bounds()
	if rgba, ok := src.(*image.RGBA); ok && bounds.Min == (image.Point{}) {
		return rgba
	}
	dst := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(dst, dst.Bounds(), src, bounds.Min, draw.Src)
	return dst
}

// coverage 描述目标像素覆盖到的源像素及其面积权重。
type coverage struct {
	index  int
	weight float64
}

// buildCoverage 计算「第 i 个目标像素」覆盖到的源像素区间及其权重。
//
// 目标像素 i 覆盖源区间 [i*srcSize/dstSize, (i+1)*srcSize/dstSize)，
// 每个源像素按它被覆盖的长度计权重（部分覆盖按比例算），这样得到的才是
// 真正的面积平均，而不是简单丢像素或取最近邻。
func buildCoverage(dstSize, srcSize int) [][]coverage {
	result := make([][]coverage, dstSize)
	for i := 0; i < dstSize; i++ {
		start := float64(i) * float64(srcSize) / float64(dstSize)
		end := float64(i+1) * float64(srcSize) / float64(dstSize)
		first := int(start)
		last := int(end)
		if float64(last) < end {
			last++ // 末端落在像素内部时要算上这一列
		}
		if last > srcSize {
			last = srcSize
		}
		for s := first; s < last; s++ {
			lo, hi := start, end
			if float64(s) > lo {
				lo = float64(s)
			}
			if float64(s+1) < hi {
				hi = float64(s + 1)
			}
			if hi <= lo {
				continue
			}
			result[i] = append(result[i], coverage{index: s, weight: hi - lo})
		}
	}
	return result
}

// scaleAreaAverage 把 src 缩放到 dstW×dstH，采用面积平均（box filter）降采样。
//
// 为什么不用 CatmullRom：核插值在大幅降采样时会在边缘产生振铃（ringing），
// 这些高频噪声会显著抬高 PNG 编码后的体积——同一张 900×900 的商品图缩到 480 宽：
//
//	CatmullRom   → 45370 字节（比 39831 字节的原图还大）
//	面积平均     → 37806 字节
//
// 面积平均同时是降采样更「正确」的做法：每个目标像素取源区域内的平均值，
// 不产生混叠（aliasing），大比例缩小时也不会糊成一团，行为与浏览器自身缩放一致。
//
// 实现按「源行 → 输出行」逐行处理（水平平均只在内存里留一行），
// 因此额外内存只有一行缓冲，不会随原图尺寸膨胀。
func scaleAreaAverage(src *image.RGBA, dstW, dstH int) *image.RGBA {
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	if sw <= 0 || sh <= 0 || dstW <= 0 || dstH <= 0 {
		return dst
	}

	vertical := buildCoverage(dstH, sh)
	horizontal := buildCoverage(dstW, sw)

	rowBuffer := make([]float64, dstW*4) // 当前源行的水平平均
	accumulator := make([]float64, dstW*4)

	for y := 0; y < dstH; y++ {
		rows := vertical[y]
		if len(rows) == 0 {
			continue
		}
		for i := range accumulator {
			accumulator[i] = 0
		}
		total := 0.0
		for _, row := range rows {
			horizontalAverage(src, row.index, horizontal, rowBuffer)
			weight := row.weight
			for i, value := range rowBuffer {
				accumulator[i] += weight * value
			}
			total += weight
		}
		target := dst.Pix[y*dst.Stride:]
		for x := 0; x < dstW; x++ {
			offset := x * 4
			target[offset+0] = clampToByte(accumulator[offset+0] / total)
			target[offset+1] = clampToByte(accumulator[offset+1] / total)
			target[offset+2] = clampToByte(accumulator[offset+2] / total)
			target[offset+3] = clampToByte(accumulator[offset+3] / total)
		}
	}

	return dst
}

// horizontalAverage 计算源图第 row 行在水平方向上的面积平均，结果写进 out。
func horizontalAverage(src *image.RGBA, row int, horizontal [][]coverage, out []float64) {
	for i := range out {
		out[i] = 0
	}
	for x, cols := range horizontal {
		if len(cols) == 0 {
			continue
		}
		var r, g, b, a, total float64
		for _, col := range cols {
			offset := row*src.Stride + col.index*4
			weight := col.weight
			r += weight * float64(src.Pix[offset])
			g += weight * float64(src.Pix[offset+1])
			b += weight * float64(src.Pix[offset+2])
			a += weight * float64(src.Pix[offset+3])
			total += weight
		}
		offset := x * 4
		out[offset+0] = r / total
		out[offset+1] = g / total
		out[offset+2] = b / total
		out[offset+3] = a / total
	}
}

// scaleImage 把 src 缩放到 dstW×dstH，按 UseAreaAverageScaler 选择算法。
func scaleImage(src image.Image, dstW, dstH int) *image.RGBA {
	if !UseAreaAverageScaler {
		// 回退路径：CatmullRom 核插值。
		dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Src, nil)
		return dst
	}
	return scaleAreaAverage(toRGBA(src), dstW, dstH)
}

// clampToByte 把浮点结果收敛到 8 位无符号整数（四舍五入）。
func clampToByte(value float64) uint8 {
	if value <= 0 {
		return 0
	}
	if value >= 255 {
		return 255
	}
	return uint8(value + 0.5)
}

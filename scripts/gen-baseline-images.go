//go:build ignore

// gen-baseline-images 生成 item 509（商品图尺寸适配）验收用的确定性基线图。
//
// 为什么要入仓：W2 实测的 6 张原图已随工作区清理，基线无法复现。
// 这个脚本用固定 seed 生成 6 张 2400×1800 的照片型噪声 JPEG，
// 每张目标落在 252–347KB，与本报告「6 张合计 1766KB」同一量级，
// 让下一个人能复跑出可比的首屏字节基线。
//
// 用法（在仓库根目录）：
//
//	go run ./scripts/gen-baseline-images.go -out /tmp/baseline-images
//
// 输出 6 张图 + 一份清单；把图分别上传/写入商品记录即可复测首屏。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"math/rand"
	"os"
	"path/filepath"
)

const (
	imageWidth  = 2400
	imageHeight = 1800
	imageCount  = 6
	// 每张目标字节，落在实测的 252–347KB 区间且合计正好 1766KB，
	// 复现报告中「首屏 6 张 = 1766KB」的改前基线。
	targetBytes = 1766 * 1024
)

// perImageTargetKB 让 6 张图大小有真实差异，总和固定 1766KB。
var perImageTargetKB = [imageCount]int64{252, 347, 300, 280, 320, 267}

type manifestEntry struct {
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

func main() {
	out := flag.String("out", "baseline-images", "输出目录")
	flag.Parse()

	if err := os.MkdirAll(*out, 0o755); err != nil {
		fail(err)
	}

	entries := make([]manifestEntry, 0, imageCount)
	// 252+347+300+280+320+267 = 1766 KB
	var total int64
	for i := 0; i < imageCount; i++ {
		img := photoLikeNoise(int64(i) + 509)
		name := fmt.Sprintf("product-%d.jpg", i+1)
		path := filepath.Join(*out, name)
		size, err := writeJPEGNear(path, img, perImageTargetKB[i]*1024)
		if err != nil {
			fail(err)
		}
		entries = append(entries, manifestEntry{Name: name, Bytes: size, Width: imageWidth, Height: imageHeight})
		total += size
		fmt.Printf("%-16s %7d bytes  %6.1f KB\n", name, size, float64(size)/1024)
	}
	fmt.Printf("合计 %d bytes  %.1f KB（目标约 %d KB）\n", total, float64(total)/1024, targetBytes/1024)

	body, _ := json.MarshalIndent(entries, "", "  ")
	manifest := filepath.Join(*out, "manifest.json")
	if err := os.WriteFile(manifest, body, 0o644); err != nil {
		fail(err)
	}
	fmt.Printf("清单已写入 %s\n", manifest)
}

// photoLikeNoise 生成照片型噪声：低频渐变 + 多层噪声，模拟真实商品图，
// 而不是纯色（纯色 JPEG 会小一两个数量级，基线没有意义）。
func photoLikeNoise(seed int64) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, imageWidth, imageHeight))
	rng := rand.New(rand.NewSource(seed))
	for y := 0; y < imageHeight; y++ {
		for x := 0; x < imageWidth; x++ {
			fx := float64(x) / imageWidth
			fy := float64(y) / imageHeight
			base := 60 + 120*fx + 40*math.Sin(fy*9)
			noise := float64(rng.Intn(24) - 12)
			r := clamp(base + noise)
			g := clamp(base*0.82 + noise)
			b := clamp(base*0.64 + noise)
			img.Set(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}

func clamp(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// writeJPEGNear 线性扫描 JPEG 质量，选最接近目标字节的一档，保证每次跑出的体积可复现。
func writeJPEGNear(path string, img image.Image, target int64) (int64, error) {
	bestQuality, bestDiff := 85, int64(math.MaxInt64)
	for quality := 40; quality <= 95; quality++ {
		size, err := encodeSize(img, quality)
		if err != nil {
			return 0, err
		}
		if diff := abs(size - target); diff < bestDiff {
			bestDiff, bestQuality = diff, quality
		}
	}

	f, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: bestQuality}); err != nil {
		return 0, err
	}
	stat, err := f.Stat()
	if err != nil {
		return 0, err
	}
	return stat.Size(), nil
}

func encodeSize(img image.Image, quality int) (int64, error) {
	var buf countingWriter
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return 0, err
	}
	return buf.n, nil
}

type countingWriter struct{ n int64 }

func (w *countingWriter) Write(p []byte) (int, error) {
	w.n += int64(len(p))
	return len(p), nil
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "gen-baseline-images:", err)
	os.Exit(1)
}

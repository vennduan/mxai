//go:build ignore

// estimate-image-variant-sizes 离线估算「商品图各档位」的体积（只读，不写任何文件）。
//
// 用途：
//   - item 983 的量化证据：不透明 PNG 若改出 JPEG 档，各档位大概多少字节；
//   - 存量补档位前的体积预估：跑 backfill-image-variants.go -dry-run 之前先看总量。
//
// 派生实现完全复用仓库里的 internal/shared/imagevariant（面积平均缩放 + PNG/JPEG 编码），
// 因此这里的数字就是「真去派生会写出的字节数」，不是估算公式。
//
// 用法（在仓库根目录）：
//
//	go run ./scripts/estimate-image-variant-sizes.go -dir uploads
//	go run ./scripts/estimate-image-variant-sizes.go -dir uploads -json sizes.json
//
// 只读：只读原图，不写文件、不改任何商品数据。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dujiao-next/internal/shared/imagevariant"
)

type perImage struct {
	File    string         `json:"file"`
	Bytes   int            `json:"bytes"`
	PNG     map[string]int `json:"png"`
	JPEG    map[string]int `json:"jpeg"`
	Skipped map[string]int `json:"skipped"`
}

func main() {
	dir := flag.String("dir", "uploads", "图片目录（原图只读）")
	jsonOut := flag.String("json", "", "把逐图逐档结果写入 JSON 文件")
	flag.Parse()

	entries, err := os.ReadDir(*dir)
	if err != nil {
		fail("读取目录失败: %v", err)
	}

	results := make([]perImage, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if !imagevariant.DerivableExtension(ext) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(*dir, entry.Name()))
		if err != nil {
			fail("读取 %s 失败: %v", entry.Name(), err)
		}
		item := perImage{
			File:    entry.Name(),
			Bytes:   len(data),
			PNG:     map[string]int{},
			JPEG:    map[string]int{},
			Skipped: map[string]int{},
		}
		for _, width := range imagevariant.Widths {
			key := fmt.Sprint(width)
			// 按原图后缀派生 = 现行规则。
			if tier, err := imagevariant.RenderTier(data, ext, width); err == nil {
				item.PNG[key] = len(tier.Data)
			}
			// 按 JPEG 派生 = item 983 的假设（不透明 PNG 若出 JPEG 档）。
			if tier, err := imagevariant.RenderTier(data, ".jpg", width); err == nil {
				item.JPEG[key] = len(tier.Data)
			} else {
				item.Skipped[key] = 1
			}
		}
		results = append(results, item)
	}
	sort.Slice(results, func(i, j int) bool { return results[i].File < results[j].File })

	fmt.Printf("图片 %d 张（目录 %s）\n", len(results), *dir)
	fmt.Printf("%-42s %8s  %s\n", "文件", "原图字节", "各档字节（PNG 规则 / JPEG 假设）")
	for _, item := range results {
		fmt.Printf("%-42s %8d", item.File, item.Bytes)
		for _, width := range imagevariant.Widths {
			key := fmt.Sprint(width)
			png := "-"
			if size, ok := item.PNG[key]; ok {
				png = fmt.Sprintf("%d", size)
			}
			jpeg := "-"
			if size, ok := item.JPEG[key]; ok {
				jpeg = fmt.Sprintf("%d", size)
			}
			fmt.Printf(" %s/%s", png, jpeg)
		}
		fmt.Println()
	}

	if *jsonOut != "" {
		payload, err := json.MarshalIndent(results, "", "  ")
		if err != nil {
			fail("写 JSON 失败: %v", err)
		}
		if err := os.WriteFile(*jsonOut, payload, 0o644); err != nil {
			fail("写 JSON 失败: %v", err)
		}
		fmt.Printf("逐图逐档结果已写入 %s\n", *jsonOut)
	}
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}

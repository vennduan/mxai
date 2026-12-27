//go:build ignore

// backfill-image-variants 为「存量商品图只有原图、没有档位」的 uploads 目录补齐档位文件。
//
// 这是 item 509（商品图尺寸适配）的存量收口工具：档位在上传期派生，
// 本规则之前上传的存量图只有一张原图，线上第一次访问才现算（慢、吃 CPU）。
// 提前补齐，线上直接命中文件。
//
// 用法（在仓库根目录）：
//
//	go run ./scripts/backfill-image-variants.go -dir uploads -dry-run
//	go run ./scripts/backfill-image-variants.go -dir uploads
//
// 硬约束（由 internal/platform/imagevariant/backfill 保证）：
//   - 绝不删改原图，只写 "<base>-<width>.<ext>"；
//   - 幂等：档位已存在且比原图小就跳过，不覆盖；
//   - 失败不留半套：一张图的档位写失败就删掉本次为它新增的全部档位。
//
// 三类结果：
//   - 新增：目录里没有的档位；
//   - 重生成：已存在但不比原图小的**陈旧档位**（旧实现留下的，线上永远 404）；
//   - 陈旧（不处理）：已存在、不比原图小，且当前实现也派生不出更小版本（典型是 960/1600 这类放大档）。
//
// 只读原图、不碰商品数据；请在本地副本或备份后的 uploads 目录上先跑 -dry-run。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/dujiao-next/internal/platform/imagevariant/backfill"
)

func main() {
	dir := flag.String("dir", "uploads", "uploads 目录（原图只读）")
	dryRun := flag.Bool("dry-run", false, "只列计划，不写任何文件")
	timeout := flag.Duration("timeout", 60*time.Second, "单张原图的派生预算")
	quiet := flag.Bool("quiet", false, "只输出汇总，不打印逐条明细")
	jsonOut := flag.String("json", "", "把逐图逐档明细写入 JSON 文件")
	flag.Parse()

	if _, err := os.Stat(*dir); err != nil {
		fail("读取目录失败: %v", err)
	}

	opts := backfill.Options{
		DryRun:  *dryRun,
		Timeout: *timeout,
	}
	if !*quiet {
		opts.Log = func(format string, args ...any) {
			fmt.Printf(format+"\n", args...)
		}
	}

	report, err := backfill.Run(*dir, opts)
	if err != nil {
		fail("补档位失败: %v", err)
	}

	mode := "写入"
	if *dryRun {
		mode = "计划"
	}
	fmt.Printf("\n== 汇总（%s）==\n", mode)
	fmt.Printf(
		"原图 %d 张：新增 %d（%.2f MB），重生成 %d（%.2f MB），跳过 %d，陈旧 %d，失败 %d\n",
		report.Files,
		report.Added, float64(report.AddedBytes)/(1024*1024),
		report.Updated, float64(report.UpdatedBytes)/(1024*1024),
		report.Skipped, report.Stale, report.Failed,
	)
	for _, result := range report.Results {
		if result.Err != nil && len(result.Failed) == 0 {
			fmt.Printf("跳过 %s：%v\n", result.Original, result.Err)
		}
		if result.FailedErr != nil {
			fmt.Printf("失败 %s：%v\n", result.Original, result.FailedErr)
		}
	}

	if *jsonOut != "" {
		payload := struct {
			Mode    string
			Summary backfill.Report
			Files   []fileDetail
		}{Mode: mode, Summary: report}
		for _, result := range report.Results {
			payload.Files = append(payload.Files, fileDetail{
				Original: result.Original,
				Added:    result.Added,
				Updated:  result.Updated,
				Skipped:  result.Skipped,
				Stale:    result.Stale,
				Failed:   result.Failed,
			})
		}
		data, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			fail("写 JSON 失败: %v", err)
		}
		if err := os.WriteFile(*jsonOut, data, 0o644); err != nil {
			fail("写 JSON 失败: %v", err)
		}
		fmt.Printf("逐图逐档明细已写入 %s\n", *jsonOut)
	}

	if report.Failed > 0 {
		os.Exit(1)
	}
}

// fileDetail 是逐图逐档的明细（JSON 输出用）。
type fileDetail struct {
	Original string   `json:"original"`
	Added    []string `json:"added"`
	Updated  []string `json:"updated"`
	Skipped  []string `json:"skipped"`
	Stale    []string `json:"stale"`
	Failed   []string `json:"failed"`
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}

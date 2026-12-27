// Package backfill 为「存量商品图只有原图、没有档位」的目录补齐档位文件。
//
// 为什么需要它：档位在上传期派生（internal/modules/upload/application/service.go），
// 存量图是在该机制之前上传的，只有一张原图。前端会按 srcset 请求档位，
// 档位缺失时后端要等请求期补派生（internal/platform/http/uploadfs/handler.go），
// 第一次访问才现算：慢、吃 CPU，且受补派生并发槽位限制。
// 提前把档位写好，线上第一次访问就是直接命中文件。
//
// 与线上 handler 的关系（internal/platform/http/uploadfs/handler.go）：
//
//   - 档位**不存在**时，handler 会补派生：派生出来比原图小就 200，否则 404（规则正确拒）；
//   - 档位**存在但 ≥ 原图**时，handler 先 Open 成功，直接 404（陈旧文件 shadow 掉补派生）。
//
// 本工具的「重生成」类针对第二种：用当前实现重写一个更小的档位，把 shadow 解开。
// 执行它会写 uploads 目录（= 生产存储），因此**默认只 dry-run**。
//
// 三条硬约束（工具本身必须保证，不能依赖调用方自觉）：
//
//  1. **绝不删改原图**：只写 "<base>-<width>.<ext>"，不碰 "<base>.<ext>"。
//  2. **幂等**：同尺寸同格式的档位已存在就跳过，不重复写、不覆盖。
//  3. **失败不留半套**：一张原图的档位只要有一个写失败，就删掉本次为它新增的
//     所有档位文件，绝不留下「有 480 没有 960」的半套（浏览器会挑到半套里的
//     那一档，看起来正常，实际是残缺状态）。
//
// 档位宽度集合、命名规则、渲染规则全部来自 internal/shared/imagevariant，
// 本包不重复定义任何一份（避免两处推导逻辑漂移）。
//
// **零网络**：本包只做本地文件读写，不 import 任何网络包，也不拼 URL。
// 这一点很关键：生产上请求一个**不存在**的档位 URL 会被应用惰性物化
// （internal/platform/http/uploadfs/handler.go 的 serveDerivedVariant → cacheVariant），
// 也就是「探测档位 URL」其实会写生产盘。dry-run 必须是纯离线计算，
// 因此本包连 net/http 都不 import（有测试守住）。
package backfill

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/dujiao-next/internal/shared/imagevariant"
)

// 默认单张原图的派生预算。超时按失败处理（并清理该图已写入的档位）。
const defaultTimeout = 60 * time.Second

// Options 控制补档位的行为。
type Options struct {
	// DryRun 为 true 时只列出计划，不写任何文件。
	DryRun bool

	// Timeout 是单张原图的派生预算，默认 60s。
	Timeout time.Duration

	// Write 决定档位字节怎么落盘，默认原子写（临时文件 + rename）。
	// 测试用它注入失败，验证「失败不留半套」。
	Write func(path string, data []byte) error

	// Log 用于输出逐条明细（CLI 用 stdout 打印）。nil 时不输出。
	Log func(format string, args ...any)
}

// FileResult 是单张原图的补档位结果。
type FileResult struct {
	// Original 是原图相对 root 的路径。
	Original string
	// Added 是本次新增的档位相对路径。
	Added []string
	// Updated 是被重生成的陈旧档位相对路径。
	//
	// 这些档位已存在但不比原图小（线上会被 handler 的 tierNotSmallerThanOriginal 判 404），
	// 即「陈旧文件 shadow 掉补派生」的那一类；当前实现能派生出更小版本时才会出现在这里。
	Updated []string
	// Skipped 是已存在且有效（比原图小）而跳过的档位相对路径。
	Skipped []string
	// Stale 是已存在但不比原图小、且当前实现也派生不出更小版本的档位相对路径。
	// 这批档位在线上永远 404（前端会回落原图），只能人工删除或换实现重生成。
	Stale []string
	// AddedBytes/UpdatedBytes 是新增与重生成档位的字节数合计。
	AddedBytes   int64
	UpdatedBytes int64
	// Failed 是失败的档位相对路径（同时 FailedErr 说明原因）。
	Failed []string
	// FailedErr 是失败原因。
	FailedErr error
	// Err 是整张原图级别的错误（读图失败、解码失败、超时等）。
	Err error
}

// Report 是整次补档位的汇总。
type Report struct {
	// Files 是扫描到的原图数量。
	Files int
	// Results 是逐张原图的明细。
	Results []FileResult
	// Added/Updated/Skipped/Stale/Failed 是档位级别的计数。
	Added   int
	Updated int
	Skipped int
	Stale   int
	Failed  int
	// AddedBytes/UpdatedBytes 是本次新增与重生成的档位总字节。
	AddedBytes   int64
	UpdatedBytes int64
}

// Run 扫描 root（递归），为每张原图补齐缺失的档位。
//
// 只处理 uploads 目录下由上传流程写入的图片（jpg/jpeg/png）。
// 非可派生格式（webp/gif/svg）与非上传目录的文件原样跳过。
func Run(root string, opts Options) (Report, error) {
	if opts.Timeout <= 0 {
		opts.Timeout = defaultTimeout
	}
	if opts.Write == nil {
		opts.Write = atomicWrite
	}
	if opts.Log == nil {
		opts.Log = func(string, ...any) {}
	}

	// 工具只读本地目录：不接受 URL（生产档位 URL 是**惰性物化**的，
	// 请求一个不存在的档位会让应用现场生成并落盘，见 uploadfs/handler.go 的 serveDerivedVariant）。
	if strings.Contains(root, "://") {
		return Report{}, fmt.Errorf("只接受本地目录，不接受 URL（生产档位 URL 请求会触发惰性物化写盘）: %s", root)
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return Report{}, err
	}
	info, err := os.Stat(absRoot)
	if err != nil {
		return Report{}, fmt.Errorf("读取 uploads 目录失败: %w", err)
	}
	if !info.IsDir() {
		return Report{}, fmt.Errorf("uploads 路径不是目录: %s", absRoot)
	}

	var report Report
	err = filepath.Walk(absRoot, func(filePath string, info fs.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() {
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		rel, relErr := filepath.Rel(absRoot, filePath)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)

		ext := strings.ToLower(filepath.Ext(filePath))
		if !imagevariant.DerivableExtension(ext) {
			return nil
		}
		// 档位文件本身不再派生档位（原图 → 档位，一层就够）。
		if isTierFile(filePath) {
			return nil
		}

		result := backfillOne(filePath, rel, ext, opts)
		report.Files++
		report.Added += len(result.Added)
		report.Updated += len(result.Updated)
		report.Skipped += len(result.Skipped)
		report.Stale += len(result.Stale)
		report.Failed += len(result.Failed)
		report.AddedBytes += result.AddedBytes
		report.UpdatedBytes += result.UpdatedBytes
		report.Results = append(report.Results, result)
		return nil
	})
	if err != nil {
		return report, err
	}
	return report, nil
}

// backfillOne 为单张原图补档位。
func backfillOne(filePath, rel, ext string, opts Options) FileResult {
	result := FileResult{Original: rel}

	original, err := os.ReadFile(filePath)
	if err != nil {
		result.Err = err
		opts.Log("失败 %s: %v", rel, err)
		return result
	}
	originalSize := int64(len(original))

	base := strings.TrimSuffix(filepath.Base(filePath), filepath.Ext(filePath))
	dir := filepath.Dir(filePath)
	relDir := filepath.ToSlash(filepath.Dir(rel))

	ctx, cancel := context.WithTimeout(context.Background(), opts.Timeout)
	defer cancel()

	tiers, err := imagevariant.DeriveTiers(ctx, original, ext)
	if err != nil {
		if errors.Is(err, imagevariant.ErrPixelLimitExceeded) {
			// 与上传期一致：超限不算失败，跳过派生即可（请求期会回原图字节）。
			result.Err = err
			opts.Log("跳过 %s: %v", rel, err)
			return result
		}
		result.Err = err
		result.Failed = append(result.Failed, rel)
		opts.Log("失败 %s: %v", rel, err)
		return result
	}

	// 先盘点已经存在的档位：比原图小的有效，不比原图小的陈旧（线上永远 404）。
	existing := map[int]int64{}
	for _, width := range imagevariant.Widths {
		name := imagevariant.TierFilename(base, ext, width)
		info, statErr := os.Stat(filepath.Join(dir, name))
		if statErr != nil {
			continue
		}
		existing[width] = info.Size()
	}

	// 本次新增的文件列表：失败时整体删除（不留半套）。
	//
	// 只删「本次新建」的文件：被重生成的陈旧档位本身已经不可用（线上永远 404），
	// 换成当前实现派生的版本只会更好，即使后续档位失败也保留它。
	created := make([]string, 0, len(tiers))
	cleanup := func() {
		for _, createdPath := range created {
			_ = os.Remove(createdPath)
		}
		// 新增的档位已被删除，不能算作「已补齐」。
		result.Added = nil
	}

	for _, tier := range tiers {
		name := imagevariant.TierFilename(base, ext, tier.Width)
		target := filepath.Join(dir, name)
		relTarget := path.Join(relDir, name)

		if size, ok := existing[tier.Width]; ok {
			if size < originalSize {
				// 幂等：已存在且有效（比原图小），跳过，绝不覆盖。
				result.Skipped = append(result.Skipped, relTarget)
				opts.Log("跳过 %s（已存在，%d 字节 < 原图 %d 字节）", relTarget, size, originalSize)
				continue
			}
			// 陈旧档位：旧实现留下的、比原图还大的派生结果，线上会被 handler 判 404。
			// 用当前实现重生成（当前实现派生的这档比原图小，否则不会进计划）。
			if opts.DryRun {
				result.Updated = append(result.Updated, relTarget)
				result.UpdatedBytes += int64(len(tier.Data))
				opts.Log("计划重生成 %s（陈旧档位 %d 字节 ≥ 原图 %d 字节 → 新 %d 字节）", relTarget, size, originalSize, len(tier.Data))
				continue
			}
			opts.Log("重生成 %s（陈旧档位 %d 字节 ≥ 原图 %d 字节 → 新 %d 字节）", relTarget, size, originalSize, len(tier.Data))
		} else if _, statErr := os.Stat(target); statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
			result.Failed = append(result.Failed, relTarget)
			result.FailedErr = statErr
			opts.Log("失败 %s: %v", relTarget, statErr)
			cleanup()
			return result
		} else if opts.DryRun {
			result.Added = append(result.Added, relTarget)
			result.AddedBytes += int64(len(tier.Data))
			opts.Log("计划 %s（%d 字节）", relTarget, len(tier.Data))
			continue
		}

		if err := opts.Write(target, tier.Data); err != nil {
			result.Failed = append(result.Failed, relTarget)
			result.FailedErr = err
			opts.Log("失败 %s: %v", relTarget, err)
			cleanup()
			return result
		}
		// 写完校验：文件确实落盘、宽度正确、且不比原图小（否则线上会被 handler 判 404）。
		if err := verifyTier(target, tier.Width, originalSize); err != nil {
			result.Failed = append(result.Failed, relTarget)
			result.FailedErr = err
			opts.Log("失败 %s: %v", relTarget, err)
			_ = os.Remove(target)
			cleanup()
			return result
		}

		if _, existed := existing[tier.Width]; existed {
			result.Updated = append(result.Updated, relTarget)
			result.UpdatedBytes += int64(len(tier.Data))
		} else {
			created = append(created, target)
			result.Added = append(result.Added, relTarget)
			result.AddedBytes += int64(len(tier.Data))
		}
		opts.Log("新增 %s（%d 字节）", relTarget, len(tier.Data))
	}

	// 陈旧档位里「当前实现也派生不出更小版本」的（典型：960/1600 这类放大档），
	// 线上永远 404（前端回落原图），本次只报告、不删除。
	planned := make(map[int]bool, len(tiers))
	for _, tier := range tiers {
		planned[tier.Width] = true
	}
	for width, size := range existing {
		if size < originalSize || planned[width] {
			continue
		}
		name := imagevariant.TierFilename(base, ext, width)
		relTarget := path.Join(relDir, name)
		result.Stale = append(result.Stale, relTarget)
		opts.Log("陈旧 %s（%d 字节 ≥ 原图 %d 字节，且当前实现派生不出更小版本 → 线上 404）", relTarget, size, originalSize)
	}
	sort.Strings(result.Stale)

	return result
}

// verifyTier 校验落盘的档位：能解析出图片头、宽度正确、且不比原图小。
func verifyTier(path string, wantWidth int, originalSize int64) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("档位落盘后打不开: %w", err)
	}
	defer file.Close()

	cfg, _, err := image.DecodeConfig(file)
	if err != nil {
		return fmt.Errorf("档位落盘后无法解析: %w", err)
	}
	if cfg.Width != wantWidth {
		return fmt.Errorf("档位宽度不符: 期望 %d，实际 %d", wantWidth, cfg.Width)
	}
	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("档位落盘后无法读取大小: %w", err)
	}
	if info.Size() >= originalSize {
		return fmt.Errorf("档位不比原图小（%d >= %d），线上会被判 404", info.Size(), originalSize)
	}
	return nil
}

// isTierFile 判断文件是不是档位文件（形如 "<base>-<width>.<ext>"，width 在档位目录内）。
//
// 判据只有一条：主干末尾的宽度落在后端档位目录内。
// 嵌套名（"x-64-128.jpg"）也算档位文件：后端明确「只允许从原图派生档位」，
// 对这种名字请求期补派生会直接 404，工具同样不许拿它当原图再派生一层。
//
// 上传文件名是 UUID（末段 12 位十六进制），不可能恰好等于某个档位宽度，
// 因此这条判据不会误伤原图。
func isTierFile(path string) bool {
	stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	_, width, ok := imagevariant.ParseTierStem(stem)
	if !ok {
		return false
	}
	return imagevariant.IsCanonicalWidth(width)
}

// atomicWrite 原子落盘：先写同目录临时文件，再 rename，避免并发读到半截文件。
func atomicWrite(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".backfill-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		_ = os.Remove(tempName)
		return err
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempName)
		return err
	}
	if err := os.Rename(tempName, path); err != nil {
		_ = os.Remove(tempName)
		return err
	}
	return nil
}

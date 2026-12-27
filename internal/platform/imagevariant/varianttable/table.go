// Package varianttable 为公开商品接口生成「显式档位表」（item 983 方案 A）。
//
// 背景：WebP 档的扩展名（-<width>.webp）不再等于原图扩展名（<base>.png/.jpg），
// 前端不能再靠「原图 URL 后缀替换」推导档位地址，必须由后端显式给出每档的
// {width, url, format}。
//
// 表从文件系统即时生成，不改数据库、不加表（档位是派生物）：
//
//   - 新上传（磁盘上有 .webp 档）：列出真实存在且比原图小的 WebP 档；
//   - 含 alpha 的新上传（磁盘上是 .png 档，无 .webp）：列出真实存在的 PNG 档；
//   - 存量图（磁盘上只有旧规则的 -<width>.<原图扩展名> 档，或还没有档位）：
//     列出旧后缀 URL（format 取原图扩展名），与旧前端后缀推导的结果完全一致，
//     缺失宽度由请求期按扩展名编码兜底（ErrTierNotSmaller 仍会 404，前端回落原图）。
//
// 只读：本包只 stat/readdir 原图目录与原图文件头，不写盘、不发网络请求。
package varianttable

import (
	"fmt"
	"image"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	_ "image/jpeg"
	_ "image/png"

	"github.com/dujiao-next/internal/shared/imagevariant"
)

// uploadsMarker 是公开上传 URL 的固定前缀。
const uploadsMarker = "/uploads/"

// Provider 按 uploads 根目录即时生成档位表。
type Provider struct {
	root string
}

// New 返回服务 root（uploads 目录磁盘路径）的 Provider。
func New(root string) *Provider {
	return &Provider{root: root}
}

// ImageVariants 为一批商品图 URL 生成显式档位表。
//
// 返回的 map 以传入的图片 URL（原样）为键，值为按宽度升序的档位列表；
// 没有可用档位的图（不可派生格式、外部 URL、文件缺失）不出现在 map 里，
// 前端据此回落到旧的后缀推导逻辑。
func (p *Provider) ImageVariants(images []string) map[string][]imagevariant.VariantRef {
	if p == nil || p.root == "" || len(images) == 0 {
		return nil
	}

	// 按目录批量 readdir：一次商品列表请求只扫每个目录一遍，而不是逐图逐档 stat。
	dirEntries := map[string]map[string]int64{}
	loadDir := func(relativeDir string) (map[string]int64, bool) {
		if cached, ok := dirEntries[relativeDir]; ok {
			return cached, cached != nil
		}
		diskDir, err := p.resolveDir(relativeDir)
		if err != nil {
			dirEntries[relativeDir] = nil
			return nil, false
		}
		entries, err := os.ReadDir(diskDir)
		if err != nil {
			dirEntries[relativeDir] = nil
			return nil, false
		}
		sizes := make(map[string]int64, len(entries))
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			info, err := entry.Info()
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			sizes[entry.Name()] = info.Size()
		}
		dirEntries[relativeDir] = sizes
		return sizes, true
	}

	table := make(map[string][]imagevariant.VariantRef)
	for _, rawURL := range images {
		normalized, ok := normalizeUploadURL(rawURL)
		if !ok {
			continue
		}
		relativePath := strings.TrimPrefix(normalized, uploadsMarker)
		relativeDir := path.Dir(relativePath)
		base := path.Base(relativePath)
		dot := strings.LastIndex(base, ".")
		if dot <= 0 {
			continue
		}
		sourceExt := strings.ToLower(base[dot:])
		if !imagevariant.DerivableExtension(sourceExt) {
			continue
		}
		stem := base[:dot]

		sizes, ok := loadDir(relativeDir)
		if !ok {
			continue
		}
		origSize, exists := sizes[base]
		if !exists || origSize <= 0 {
			continue
		}

		urlDir := strings.TrimSuffix(uploadsMarker, "/")
		if relativeDir != "." && relativeDir != "" {
			urlDir += "/" + relativeDir
		}
		refs := make([]imagevariant.VariantRef, 0, len(imagevariant.Widths))
		covered := make(map[int]bool, len(imagevariant.Widths))
		hasWebP := false
		hasLargeLegacy := map[int]bool{}

		for _, width := range imagevariant.Widths {
			for _, tierExt := range imagevariant.TierExtensionsForSource(sourceExt) {
				name := imagevariant.TierFilename(stem, tierExt, width)
				size, present := sizes[name]
				if !present {
					continue
				}
				if size >= origSize {
					// 磁盘上有陈旧档位（不比原图小），线上会被 handler 判 404：
					// 不列入档位表，也不再为这一档预测。
					hasLargeLegacy[width] = true
					continue
				}
				format, okFormat := imagevariant.FormatForExtension(tierExt)
				if !okFormat {
					continue
				}
				refs = append(refs, imagevariant.VariantRef{
					Width:  width,
					URL:    urlDir + "/" + name,
					Format: format,
				})
				covered[width] = true
				if format == imagevariant.FormatWEBP {
					hasWebP = true
				}
				break
			}
		}

		// 存量图（没有 WebP 档）：补齐旧后缀 URL，保持与旧前端后缀推导一致的形态。
		// 新上传（有 WebP 档）不预测缺失档：上传期已经把能派生的档都写了，
		// 缺的就是不放大/不比原图小，预测只会制造必然 404 的请求。
		if !hasWebP {
			if srcWidth, ok := p.originalWidth(relativePath); ok {
				legacyFormat, okFormat := imagevariant.FormatForExtension(sourceExt)
				if okFormat {
					for _, width := range imagevariant.Widths {
						if covered[width] || hasLargeLegacy[width] || width >= srcWidth {
							continue
						}
						name := imagevariant.TierFilename(stem, sourceExt, width)
						refs = append(refs, imagevariant.VariantRef{
							Width:  width,
							URL:    urlDir + "/" + name,
							Format: legacyFormat,
						})
					}
				}
			}
		}

		if len(refs) == 0 {
			continue
		}
		sort.Slice(refs, func(i, j int) bool { return refs[i].Width < refs[j].Width })
		table[rawURL] = refs
	}
	if len(table) == 0 {
		return nil
	}
	return table
}

// normalizeUploadURL 只认本站 /uploads/ 相对路径，返回去掉 query 后的路径。
func normalizeUploadURL(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if index := strings.IndexAny(trimmed, "?#"); index >= 0 {
		trimmed = trimmed[:index]
	}
	if !strings.HasPrefix(trimmed, uploadsMarker) {
		return "", false
	}
	return trimmed, true
}

// originalWidth 只读原图文件头取像素宽度（不解码像素）。
func (p *Provider) originalWidth(relativePath string) (int, bool) {
	diskPath, err := p.resolvePath(relativePath)
	if err != nil {
		return 0, false
	}
	file, err := os.Open(diskPath)
	if err != nil {
		return 0, false
	}
	defer file.Close()
	cfg, _, err := image.DecodeConfig(file)
	if err != nil || cfg.Width <= 0 {
		return 0, false
	}
	return cfg.Width, true
}

// resolveDir 把 /uploads/ 下的相对目录解析成 root 内的磁盘路径，越界一律拒绝。
func (p *Provider) resolveDir(relativeDir string) (string, error) {
	if relativeDir == "." || relativeDir == "" {
		return filepath.Abs(p.root)
	}
	return p.resolvePath(relativeDir)
}

// resolvePath 把 /uploads/ 下的相对路径解析成 root 内的磁盘路径，越界一律拒绝。
func (p *Provider) resolvePath(relativePath string) (string, error) {
	rootAbsolute, err := filepath.Abs(p.root)
	if err != nil {
		return "", err
	}
	target := filepath.Join(rootAbsolute, filepath.FromSlash(path.Clean("/"+relativePath)))
	if !strings.HasPrefix(target, rootAbsolute+string(os.PathSeparator)) {
		return "", fmt.Errorf("variant table path escapes root: %q", relativePath)
	}
	return target, nil
}

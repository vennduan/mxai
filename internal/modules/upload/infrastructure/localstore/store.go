package localstore

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/dujiao-next/internal/modules/upload/contract"
	"github.com/dujiao-next/internal/shared/imagevariant"
)

// Store 将上传文件写入本地 uploads 目录。
type Store struct {
	root string
}

var (
	_ contract.Store              = (*Store)(nil)
	_ contract.DerivedTierCleaner = (*Store)(nil)
)

// New 创建本地文件存储适配器。
func New(root string) *Store {
	if root == "" {
		panic("upload local store: root is empty")
	}
	return &Store{root: root}
}

// Save 保存文件并返回公开访问 URL。
func (s *Store) Save(input contract.StoreInput) (string, error) {
	directory := filepath.Join(s.root, input.Scene, input.Year, input.Month)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(directory, input.Filename)
	destination, err := os.Create(path)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(destination, input.Source); err != nil {
		_ = destination.Close()
		return "", err
	}
	if err := destination.Close(); err != nil {
		return "", err
	}
	return fmt.Sprintf("/uploads/%s/%s/%s/%s", input.Scene, input.Year, input.Month, input.Filename), nil
}

// resolve 把公开 URL（/uploads/...）解析成落在 root 内的绝对路径。
// 只做路径运算、不碰文件系统：非法（空）或越界（`..` 穿出 root）都返回错误。
// Remove / Stat / CleanDerivedTiers 共用这一份穿越防护，避免规则各写一遍。
func (s *Store) resolve(publicURL string) (string, error) {
	relative := strings.TrimPrefix(strings.TrimSpace(publicURL), "/")
	relative = strings.TrimPrefix(relative, "uploads/")
	if relative == "" {
		return "", fmt.Errorf("invalid upload path: %q", publicURL)
	}
	rootAbsolute, err := filepath.Abs(s.root)
	if err != nil {
		return "", err
	}
	target := filepath.Join(rootAbsolute, filepath.FromSlash(relative))
	cleanTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	if cleanTarget != rootAbsolute && !strings.HasPrefix(cleanTarget, rootAbsolute+string(os.PathSeparator)) {
		return "", fmt.Errorf("upload path escapes root: %q", publicURL)
	}
	return cleanTarget, nil
}

// Remove 按公开 URL（/uploads/...）删除文件，用于派生档位生成失败时的回滚。
// 只允许删除 root 下的文件（穿越防护见 resolve）。文件不存在视为成功（幂等）。
func (s *Store) Remove(publicURL string) error {
	target, err := s.resolve(publicURL)
	if err != nil {
		return err
	}
	if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// CleanDerivedTiers 删除这批原图各自的派生档位文件，原图保留（契约见 contract.DerivedTierCleaner）。
//
// 三段式，尽量做到「要么该商品档位全清、要么一个不删」：
//  1. 计划阶段：对每个原图 URL 用 imagevariant.DerivedTierNames 反推档位名，拼出档位 URL，
//     全部过一遍 resolve 做穿越/非法校验；任一目标非法即整体报错，不碰文件系统。
//  2. 探测阶段：对每个档位目标 stat。os.ErrNotExist 记为「已清理」（幂等），
//     其它 stat 错误（父目录不可达等）在任何删除发生前就整体报错。
//     dry-run 到此为止：只返回「实际存在、将要删除」的档位 URL，不删除。
//  3. 删除阶段：只删探测阶段确认存在的档位，os.ErrNotExist 幂等跳过，其它错误如实返回。
//
// 档位 URL 与原图同目录、同扩展名，仅文件名多出 `-<width>`（见 imagevariant.TierFilename），
// 因此只会命中本商品这批原图自己的档位，不会波及其它商品或原图。
// 删除阶段前已把非法/目录错误挡在探测阶段，剩下的 mid-way I/O 失败（如只读卷）极少，
// 届时已删部分不回滚（POSIX 多文件删除无原子性），但不会误删原图或其它商品。
func (s *Store) CleanDerivedTiers(originalURLs []string, dryRun bool) ([]string, error) {
	type plan struct {
		url    string
		target string
	}
	plans := make([]plan, 0, len(originalURLs)*len(imagevariant.Widths))
	seen := make(map[string]struct{})
	for _, originalURL := range originalURLs {
		normalized, ok := normalizeOriginalURL(originalURL)
		if !ok {
			continue
		}
		dir := path.Dir(normalized) // /uploads/<scene>/<year>/<month>
		for _, tierName := range imagevariant.DerivedTierNames(path.Base(normalized)) {
			tierURL := dir + "/" + tierName
			if _, dup := seen[tierURL]; dup {
				continue
			}
			target, err := s.resolve(tierURL)
			if err != nil {
				return nil, err
			}
			seen[tierURL] = struct{}{}
			plans = append(plans, plan{url: tierURL, target: target})
		}
	}

	// 探测：确认哪些档位真实存在（dry-run 报告与删除阶段共用这份结果）。
	existing := make([]plan, 0, len(plans))
	for _, p := range plans {
		ok, err := s.statTarget(p.target)
		if err != nil {
			return nil, err
		}
		if ok {
			existing = append(existing, p)
		}
	}

	targets := make([]string, 0, len(existing))
	if dryRun {
		for _, p := range existing {
			targets = append(targets, p.url)
		}
		return targets, nil
	}

	for _, p := range existing {
		if err := os.Remove(p.target); err != nil && !os.IsNotExist(err) {
			return targets, err
		}
		targets = append(targets, p.url)
	}
	return targets, nil
}

// statTarget 对已解析的绝对路径做存在性探测（不再走 resolve，避免重复校验）。
func (s *Store) statTarget(target string) (bool, error) {
	_, err := os.Stat(target)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

// normalizeOriginalURL 把商品图片 URL 归一成 /uploads/... 形态，供拼档位 URL。
// 非 /uploads/ 前缀（外链、绝对域名、空串）不是本模块管理的文件，返回 ok=false 跳过。
func normalizeOriginalURL(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	// 只接受站内 /uploads/ 相对路径；带 scheme/host 的绝对地址跳过（不在本 root 下）。
	if !strings.HasPrefix(trimmed, "/uploads/") {
		return "", false
	}
	return path.Clean(trimmed), true
}

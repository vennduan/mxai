package localstore

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/dujiao-next/internal/modules/upload/contract"
)

// Store 将上传文件写入本地 uploads 目录。
type Store struct {
	root string
}

var _ contract.Store = (*Store)(nil)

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

// Remove 按公开 URL（/uploads/...）删除文件，用于派生档位生成失败时的回滚。
// 只允许删除 root 下的文件：先把 URL 解析成相对路径，再校验解析后的绝对路径仍落在 root 内，
// 防止 `..` 之类的路径穿越删到 uploads 之外。
func (s *Store) Remove(publicURL string) error {
	relative := strings.TrimPrefix(strings.TrimSpace(publicURL), "/")
	relative = strings.TrimPrefix(relative, "uploads/")
	if relative == "" {
		return fmt.Errorf("invalid upload path: %q", publicURL)
	}
	rootAbsolute, err := filepath.Abs(s.root)
	if err != nil {
		return err
	}
	target := filepath.Join(rootAbsolute, filepath.FromSlash(relative))
	cleanTarget, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	if cleanTarget != rootAbsolute && !strings.HasPrefix(cleanTarget, rootAbsolute+string(os.PathSeparator)) {
		return fmt.Errorf("upload path escapes root: %q", publicURL)
	}
	if err := os.Remove(cleanTarget); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

package localstore

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dujiao-next/internal/modules/upload/contract"
	"github.com/dujiao-next/internal/shared/imagevariant"
)

func TestStoreSavesFileUnderConfiguredRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "uploads")
	store := New(root)
	url, err := store.Save(contract.StoreInput{
		Source:   bytes.NewBufferString("asset-content"),
		Scene:    "common",
		Year:     "2026",
		Month:    "07",
		Filename: "asset.txt",
	})
	if err != nil {
		t.Fatalf("save failed: %v", err)
	}
	if url != "/uploads/common/2026/07/asset.txt" {
		t.Fatalf("public URL got %q", url)
	}
	data, err := os.ReadFile(filepath.Join(root, "common", "2026", "07", "asset.txt"))
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	if string(data) != "asset-content" {
		t.Fatalf("saved content got %q", data)
	}
}

// writeTierFixture 在 root 下的原图目录里造出「原图 + 指定宽度的若干档位」文件，
// 返回原图 URL 与各文件的磁盘路径，供清理用例断言。
func writeTierFixture(t *testing.T, root, originalName string, widths []int) (string, map[string]string) {
	t.Helper()
	dir := filepath.Join(root, "product", "2026", "12")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir fixture dir: %v", err)
	}
	paths := map[string]string{}
	write := func(name string) {
		full := filepath.Join(dir, name)
		if err := os.WriteFile(full, []byte("x-"+name), 0o644); err != nil {
			t.Fatalf("write fixture %s: %v", name, err)
		}
		paths[name] = full
	}
	write(originalName)
	base := strings.TrimSuffix(originalName, filepath.Ext(originalName))
	ext := filepath.Ext(originalName)
	for _, width := range widths {
		write(imagevariant.TierFilename(base, ext, width))
	}
	return "/uploads/product/2026/12/" + originalName, paths
}

// TestCleanDerivedTiersRemovesTiersKeepsOriginal 校验清理只删档位、保留原图，且只删本批原图的档位。
func TestCleanDerivedTiersRemovesTiersKeepsOriginal(t *testing.T) {
	root := filepath.Join(t.TempDir(), "uploads")
	store := New(root)

	// 商品 A：orig + 480 + 960 三个档位真实存在。
	urlA, pathsA := writeTierFixture(t, root, "aaa.jpg", []int{480, 960})
	// 商品 B：同目录另一张图的档位，绝不能被 A 的清理波及。
	urlB, pathsB := writeTierFixture(t, root, "bbb.jpg", []int{480, 960})
	_ = urlB

	targets, err := store.CleanDerivedTiers([]string{urlA}, false)
	if err != nil {
		t.Fatalf("clean failed: %v", err)
	}
	// 返回的应是 A 的档位 URL（同目录同扩展名，仅多出 -<width>）。
	if len(targets) != 2 {
		t.Fatalf("targets = %v, want 2 tiers of A", targets)
	}
	for _, target := range targets {
		if !strings.HasPrefix(target, "/uploads/product/2026/12/") {
			t.Errorf("target %q not under expected dir", target)
		}
		if !strings.Contains(filepath.Base(target), "-") {
			t.Errorf("target %q looks like an original, not a tier", target)
		}
	}
	// A 的档位删除、原图保留。
	for _, width := range []int{480, 960} {
		name := imagevariant.TierFilename("aaa", ".jpg", width)
		if _, err := os.Stat(pathsA[name]); !os.IsNotExist(err) {
			t.Errorf("tier %s still exists after clean", name)
		}
	}
	if _, err := os.Stat(pathsA["aaa.jpg"]); err != nil {
		t.Errorf("original aaa.jpg must be kept, stat err: %v", err)
	}
	// B 完全不受影响（原图 + 两个档位都在）。
	for _, name := range []string{"bbb.jpg", "bbb-480.jpg", "bbb-960.jpg"} {
		if _, err := os.Stat(pathsB[name]); err != nil {
			t.Errorf("unrelated file %s must be untouched, stat err: %v", name, err)
		}
	}
}

// TestCleanDerivedTiersIdempotent 重复清理不报错，第二次为空操作。
func TestCleanDerivedTiersIdempotent(t *testing.T) {
	root := filepath.Join(t.TempDir(), "uploads")
	store := New(root)
	url, paths := writeTierFixture(t, root, "aaa.png", []int{64, 128})

	first, err := store.CleanDerivedTiers([]string{url}, false)
	if err != nil {
		t.Fatalf("first clean failed: %v", err)
	}
	if len(first) != 2 {
		t.Fatalf("first clean targets = %v, want 2", first)
	}
	// 再来一次：档位已不存在，必须无错、返回空。
	second, err := store.CleanDerivedTiers([]string{url}, false)
	if err != nil {
		t.Fatalf("second clean must not error on missing tiers, got: %v", err)
	}
	if len(second) != 0 {
		t.Fatalf("second clean targets = %v, want empty", second)
	}
	// 原图仍在。
	if _, err := os.Stat(paths["aaa.png"]); err != nil {
		t.Fatalf("original must survive repeat clean: %v", err)
	}
}

// TestCleanDerivedTiersDryRunNoWrites dry-run 只报告存在的档位、绝不落盘删除。
func TestCleanDerivedTiersDryRunNoWrites(t *testing.T) {
	root := filepath.Join(t.TempDir(), "uploads")
	store := New(root)
	url, paths := writeTierFixture(t, root, "aaa.jpg", []int{480, 960})

	targets, err := store.CleanDerivedTiers([]string{url}, true)
	if err != nil {
		t.Fatalf("dry-run failed: %v", err)
	}
	if len(targets) != 2 {
		t.Fatalf("dry-run targets = %v, want 2", targets)
	}
	// dry-run 后所有文件（原图 + 档位）都必须还在。
	for _, name := range []string{"aaa.jpg", "aaa-480.jpg", "aaa-960.jpg"} {
		if _, err := os.Stat(paths[name]); err != nil {
			t.Errorf("dry-run must not delete %s, stat err: %v", name, err)
		}
	}
}

// TestCleanDerivedTiersNoTiersIsEmpty 只有原图、没有任何档位时为空操作。
func TestCleanDerivedTiersNoTiersIsEmpty(t *testing.T) {
	root := filepath.Join(t.TempDir(), "uploads")
	store := New(root)
	url, paths := writeTierFixture(t, root, "solo.jpg", nil) // 无档位

	targets, err := store.CleanDerivedTiers([]string{url}, false)
	if err != nil {
		t.Fatalf("no-tier clean failed: %v", err)
	}
	if len(targets) != 0 {
		t.Fatalf("no-tier clean targets = %v, want empty", targets)
	}
	if _, err := os.Stat(paths["solo.jpg"]); err != nil {
		t.Fatalf("original must be kept when no tiers exist: %v", err)
	}
}

// TestCleanDerivedTiersSkipsExternalURLs 外链 / 非 /uploads 前缀 / 空串都跳过，不报错也不动文件。
func TestCleanDerivedTiersSkipsExternalURLs(t *testing.T) {
	root := filepath.Join(t.TempDir(), "uploads")
	store := New(root)
	targets, err := store.CleanDerivedTiers([]string{
		"https://cdn.example.com/img/a-480.jpg",
		"/other/path/a.jpg",
		"",
		"   ",
	}, false)
	if err != nil {
		t.Fatalf("external URLs must be skipped, got error: %v", err)
	}
	if len(targets) != 0 {
		t.Fatalf("external URLs produced targets: %v", targets)
	}
}

// TestCleanDerivedTiersRejectsTraversal 目录穿越防护：原图 URL 用 .. 尝试穿出 root 时，
// 既可能报错（resolve 挡住），也绝不能删到 root 之外的文件。这里造一个 root 之外的同名档位，
// 断言它安然无恙。
func TestCleanDerivedTiersRejectsTraversal(t *testing.T) {
	root := filepath.Join(t.TempDir(), "uploads")
	store := New(root)
	// root 之外（父目录）放一个同名档位文件，确认它不会被删。
	outside := filepath.Join(filepath.Dir(root), "secret-480.jpg")
	if err := os.WriteFile(outside, []byte("do-not-delete"), 0o644); err != nil {
		t.Fatalf("write outside file: %v", err)
	}

	// 两个穿越变体：一个被 path.Clean 归一，一个把 .. 交给 resolve 拦截。
	for _, url := range []string{"/uploads/../../secret.jpg", "/uploads/x/../../secret.jpg"} {
		_, _ = store.CleanDerivedTiers([]string{url}, false) // 报错与否都不影响下面的断言
		if _, err := os.Stat(outside); err != nil {
			t.Fatalf("traversal URL %q must not delete file outside root: %v", url, err)
		}
	}
}

// TestCleanDerivedTiersRemovesWebPTiers WebP 档（<base>-<w>.webp，与源后缀不同）也要一并清理。
func TestCleanDerivedTiersRemovesWebPTiers(t *testing.T) {
	root := filepath.Join(t.TempDir(), "uploads")
	store := New(root)
	dir := filepath.Join(root, "product", "2026", "12")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir fixture dir: %v", err)
	}
	names := []string{"aaa.png", "aaa-480.png", "aaa-480.webp", "aaa-960.webp"}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x-"+name), 0o644); err != nil {
			t.Fatalf("write fixture %s: %v", name, err)
		}
	}

	targets, err := store.CleanDerivedTiers([]string{"/uploads/product/2026/12/aaa.png"}, false)
	if err != nil {
		t.Fatalf("clean failed: %v", err)
	}
	if len(targets) != 3 {
		t.Fatalf("targets = %v, want 3 tiers (png + webp)", targets)
	}
	for _, name := range []string{"aaa-480.png", "aaa-480.webp", "aaa-960.webp"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("tier %s still exists after clean", name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "aaa.png")); err != nil {
		t.Errorf("original aaa.png must be kept, stat err: %v", err)
	}
}

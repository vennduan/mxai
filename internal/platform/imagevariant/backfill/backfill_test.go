package backfill

import (
	"bytes"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// encodeJPEG 生成指定宽高的 JPEG（渐变，保证缩放后仍比原图小且可解码）。
func encodeJPEG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{uint8(x % 255), uint8(y % 255), uint8((x * y) % 255), 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

// encodePNG 生成指定宽高的真彩色 PNG。
func encodePNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{uint8(x % 255), uint8(y % 255), uint8((x * y) % 255), 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func writeFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

func listDir(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return names
}

// 场景：存量图只有原图，补齐后应新增全部可派生档位，且原图不被改动。
func TestBackfillAddsMissingTiers(t *testing.T) {
	dir := t.TempDir()
	original := encodeJPEG(t, 600, 600)
	writeFile(t, dir, "uuid.jpg", original)

	report, err := Run(dir, Options{})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.Files != 1 {
		t.Fatalf("期望扫描到 1 张原图，实际 %d", report.Files)
	}
	if report.Added == 0 {
		t.Fatal("期望补出档位，实际新增 0 个")
	}
	if report.Failed != 0 {
		t.Fatalf("期望 0 个失败，实际 %d", report.Failed)
	}

	// 档位宽度必须都来自后端档位目录，且小于原图宽度。
	for _, rel := range report.Results[0].Added {
		name := filepath.Base(rel)
		width := tierWidth(t, name)
		if width == 0 || width >= 600 {
			t.Fatalf("档位 %s 的宽度 %d 不合法", name, width)
		}
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("档位 %s 未落盘: %v", name, err)
		}
	}

	// 原图必须原封不动。
	got, err := os.ReadFile(filepath.Join(dir, "uuid.jpg"))
	if err != nil {
		t.Fatalf("read original: %v", err)
	}
	if !bytes.Equal(got, original) {
		t.Fatal("原图被改动了")
	}
}

// 场景：档位已存在时必须跳过（幂等），既不重写也不覆盖。
func TestBackfillIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "uuid.jpg", encodeJPEG(t, 600, 600))

	first, err := Run(dir, Options{})
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if first.Added == 0 {
		t.Fatal("首次补档位应新增文件")
	}

	before := map[string][]byte{}
	for _, name := range listDir(t, dir) {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		before[name] = data
	}

	second, err := Run(dir, Options{})
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if second.Added != 0 {
		t.Fatalf("第二次运行不应新增文件，实际新增 %d 个", second.Added)
	}
	if second.Skipped == 0 {
		t.Fatal("第二次运行应全部跳过")
	}
	for _, name := range listDir(t, dir) {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if !bytes.Equal(data, before[name]) {
			t.Fatalf("文件 %s 被覆盖了", name)
		}
	}
}

// 场景：写到一半失败时，本次新增的档位必须全部清理，不留半套。
func TestBackfillCleansUpOnFailure(t *testing.T) {
	dir := t.TempDir()
	original := encodeJPEG(t, 600, 600)
	writeFile(t, dir, "uuid.jpg", original)

	calls := 0
	failing := func(path string, data []byte) error {
		calls++
		if calls == 2 {
			return errors.New("模拟磁盘写失败")
		}
		return atomicWrite(path, data)
	}

	report, err := Run(dir, Options{Write: failing})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.Failed == 0 {
		t.Fatal("期望记录到失败")
	}
	names := listDir(t, dir)
	if len(names) != 1 || names[0] != "uuid.jpg" {
		t.Fatalf("失败后目录残留了半套档位: %v", names)
	}
	for _, result := range report.Results {
		if len(result.Added) != 0 {
			t.Fatalf("失败后不应留下已补齐的记录: %v", result.Added)
		}
	}
}

// 场景：dry-run 只列计划，不写任何文件。
func TestBackfillDryRunWritesNothing(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "uuid.png", encodePNG(t, 600, 600))

	report, err := Run(dir, Options{DryRun: true})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.Added == 0 {
		t.Fatal("dry-run 应列出计划新增的档位")
	}
	names := listDir(t, dir)
	if len(names) != 1 || names[0] != "uuid.png" {
		t.Fatalf("dry-run 写入了文件: %v", names)
	}
}

// 场景：损坏的原图必须记为失败，且不留下任何文件。
func TestBackfillCorruptOriginalFails(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "broken.jpg", []byte("not an image"))

	report, err := Run(dir, Options{})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.Failed == 0 {
		t.Fatal("损坏原图应记为失败")
	}
	names := listDir(t, dir)
	if len(names) != 1 || names[0] != "broken.jpg" {
		t.Fatalf("失败后目录状态异常: %v", names)
	}
}

// 场景：档位文件本身不能再被派生（原图 → 档位只有一层）。
func TestBackfillSkipsExistingTierFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "uuid.jpg", encodeJPEG(t, 600, 600))
	if _, err := Run(dir, Options{}); err != nil {
		t.Fatalf("run: %v", err)
	}

	report, err := Run(dir, Options{})
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	// 只有原图被处理：档位文件不能再当原图派生一层（否则会出现 uuid-480-240.jpg 这种叠档）。
	if report.Files != 1 {
		t.Fatalf("期望只处理 1 张原图，实际 %d", report.Files)
	}
	for _, result := range report.Results {
		if strings.Contains(result.Original, "-480.") || strings.Contains(result.Original, "-768.") {
			t.Fatalf("档位文件被当成原图再次处理: %s", result.Original)
		}
	}
	// 目录里不能出现叠档（<base>-<width>-<width>）。
	for _, name := range listDir(t, dir) {
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		if strings.Count(stem, "-") > 1 && tierWidth(t, name) != 0 {
			parts := strings.Split(stem, "-")
			if len(parts) > 1 {
				last := parts[len(parts)-1]
				prev := parts[len(parts)-2]
				if last != "" && prev != "" && isDigits(last) && isDigits(prev) {
					t.Fatalf("出现叠档文件: %s", name)
				}
			}
		}
	}
}

// isDigits 判断字符串是否全为数字。
func isDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// tierWidth 从 "<base>-<width>.<ext>" 中取出宽度。
func tierWidth(t *testing.T, name string) int {
	t.Helper()
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	idx := strings.LastIndex(stem, "-")
	if idx < 0 {
		t.Fatalf("档位名缺少宽度: %s", name)
	}
	var width int
	if _, err := fmt.Sscanf(stem[idx+1:], "%d", &width); err != nil {
		t.Fatalf("档位名宽度无法解析: %s", name)
	}
	return width
}

// 场景：陈旧档位（已存在但不比原图小，线上永远 404）必须被识别出来。
func TestBackfillReportsStaleTiers(t *testing.T) {
	dir := t.TempDir()
	original := encodeJPEG(t, 600, 600)
	writeFile(t, dir, "uuid.jpg", original)
	// 1600 是放大档，当前实现派生不出（不比原图小）→ 只报告、不处理。
	writeFile(t, dir, "uuid-1600.jpg", original)

	report, err := Run(dir, Options{DryRun: true})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.Stale != 1 {
		t.Fatalf("期望识别 1 个陈旧档位，实际 %d", report.Stale)
	}
	if !strings.HasSuffix(report.Results[0].Stale[0], "uuid-1600.jpg") {
		t.Fatalf("陈旧档位路径不对: %v", report.Results[0].Stale)
	}
	// 陈旧档位不能被当成「已存在而跳过」。
	for _, skipped := range report.Results[0].Skipped {
		if strings.Contains(skipped, "-1600.") {
			t.Fatalf("陈旧档位被当成有效档位跳过: %s", skipped)
		}
	}
}

// 场景：陈旧档位（比原图大）在写入模式下必须被当前实现重生成成更小的档位。
func TestBackfillRegeneratesStaleTier(t *testing.T) {
	dir := t.TempDir()
	original := encodeJPEG(t, 600, 600)
	writeFile(t, dir, "uuid.jpg", original)
	stale := writeFile(t, dir, "uuid-240.jpg", original) // 陈旧：比原图还大

	report, err := Run(dir, Options{})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.Updated != 1 {
		t.Fatalf("期望重生成 1 个档位，实际 %d", report.Updated)
	}
	info, err := os.Stat(stale)
	if err != nil {
		t.Fatalf("stat stale tier: %v", err)
	}
	if info.Size() >= int64(len(original)) {
		t.Fatalf("重生成后档位仍不比原图小: %d >= %d", info.Size(), len(original))
	}
	// 重生成后的档位必须仍是合法图片且宽度正确。
	file, err := os.Open(stale)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer file.Close()
	cfg, _, err := image.DecodeConfig(file)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if cfg.Width != 240 {
		t.Fatalf("档位宽度不对: %d", cfg.Width)
	}
}

// 自检：本包必须**零网络依赖**。
//
// 原因：生产上请求一个不存在的档位 URL 会被应用惰性物化（现场生成并落盘），
// 「探测档位 URL」其实会写生产盘。dry-run 必须纯离线，因此这里断言
// 本包不 import 任何网络包，也不 import 业务模块。
func TestBackfillPackageHasNoNetworkDependency(t *testing.T) {
	forbidden := []string{"net", "net/http", "net/url", "net/rpc", "os/exec"}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package dir: %v", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") {
			continue
		}
		source, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), name, source, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, imported := range parsed.Imports {
			path, err := strconv.Unquote(imported.Path.Value)
			if err != nil {
				t.Fatalf("unquote %s: %v", name, err)
			}
			for _, banned := range forbidden {
				if path == banned {
					t.Fatalf("%s 不得 import %s：dry-run 必须是纯离线（档位 URL 请求会触发惰性物化写盘）", name, path)
				}
			}
			if strings.HasPrefix(path, moduleImportPath+"/internal/modules") {
				t.Fatalf("%s 不得 import 业务模块 %s", name, path)
			}
		}
	}
}

// moduleImportPath 是本仓库的 Go module 路径。
const moduleImportPath = "github.com/dujiao-next"

// 场景：工具只接受本地目录，传 URL 必须报错（防止误把生产档位 URL 当输入）。
func TestBackfillRejectsURLRoot(t *testing.T) {
	_, err := Run("https://aisubs.xyz/uploads/product/2026/12", Options{DryRun: true})
	if err == nil {
		t.Fatal("传入 URL 必须报错")
	}
	if !strings.Contains(err.Error(), "惰性物化") {
		t.Fatalf("错误信息应说明惰性物化风险: %v", err)
	}
}

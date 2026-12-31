package architecture

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dujiao-next/internal/buildctx"
)

// intentionallyExcludedTracked 是「仓库里真实存在、但**故意**不进构建上下文」的条目。
// 只有 .github：它是 CI 配置，不参与镜像构建（改动前的 .dockerignore 也排掉它）。
var intentionallyExcludedTracked = []string{
	".github",
	".vscode",
	".idea",
	".dockerignore",
}

// TestDockerignoreKeepsEveryTrackedFile 守住 .dockerignore 的白名单边界：
// 仓库跟踪的每一个文件都必须仍然进构建上下文，否则改一次 .dockerignore
// 就能悄悄让某个源文件/文档/前端资源消失。
func TestDockerignoreKeepsEveryTrackedFile(t *testing.T) {
	repositoryRoot := findRepositoryRoot(t)
	rules := loadDockerignoreRules(t, repositoryRoot)

	tracked := gitTrackedFiles(t, repositoryRoot)
	if len(tracked) == 0 {
		t.Fatalf("git ls-files 在 %s 返回空列表，测试没有意义", repositoryRoot)
	}

	var excluded []string
	for _, path := range tracked {
		if isIntentionallyExcluded(path) {
			continue
		}
		if !rules.Included(path) {
			excluded = append(excluded, path)
		}
	}
	if len(excluded) > 0 {
		t.Errorf("%d 个被 git 跟踪的文件被 .dockerignore 排掉了（构建上下文会缺内容）:\n  %s",
			len(excluded), strings.Join(excluded, "\n  "))
	}
}

// TestDockerignoreExcludesLocalScratch 守住「本地临时目录不进上下文」这一侧：
// 开发机上并行 worker 的 worktree、临时 checkout、运行时数据都不得进上下文。
func TestDockerignoreExcludesLocalScratch(t *testing.T) {
	repositoryRoot := findRepositoryRoot(t)
	rules := loadDockerignoreRules(t, repositoryRoot)

	excluded := []string{
		// 并行 worker 的 worktree（Orca/Claude 开的临时 checkout）
		"mxai-release-1153/internal/app/app.go",
		"mxai-preflight-918-a1e95237/go.mod",
		"hearturchin/go.sum",
		"verify-171/go.mod",
		"epay-audit-848/docs/x.md",
		"deploy-e7912a2/config.yml",
		// Windows 上被截断的目录名
		"ci-image;C/go.mod",
		// 通用临时目录
		"tmp-scratch/main.go",
		"node_modules/left-pad/index.js",
		// 运行时数据与密钥
		"db/dujiao.db",
		"uploads/2026/01/a.png",
		"logs/app.log",
		"config.yml",
		".env",
		".env.production",
		"secrets.json",
		// 构建产物
		"frontend/admin/dist/index.html",
		"frontend/user/dist/index.html",
		"frontend/admin/node_modules/vue/package.json",
		"frontend/user/node_modules/vue/package.json",
		"internal/web/dist/admin/index.html",
		"dist/mxai",
	}
	for _, path := range excluded {
		if rules.Included(path) {
			t.Errorf("%q 应当被 .dockerignore 排除，但它进了构建上下文", path)
		}
	}
}

// TestDockerignoreKeepsRealContent 守住「真实内容仍然进上下文」这一侧，
// 与 TestDockerignoreKeepsEveryTrackedFile 互为反面（这里不依赖 git）。
func TestDockerignoreKeepsRealContent(t *testing.T) {
	repositoryRoot := findRepositoryRoot(t)
	rules := loadDockerignoreRules(t, repositoryRoot)

	included := []string{
		"go.mod",
		"go.sum",
		"Dockerfile",
		"config.yml.example",
		"docker-compose.yml",
		"internal/app/app.go",
		"internal/modules/catalog/domain/product.go",
		"cmd/server/main.go",
		"frontend/admin/package.json",
		"frontend/admin/src/App.vue",
		"frontend/user/pnpm-lock.yaml",
		"scripts/deploy-preflight.sh",
		"scripts/tests/deploy-preflight_test.sh",
		"docs/部署-生产.md",
		"docs/spec/README.md",
		"assets/partners/99cdn.jpg",
		".env.example",
	}
	for _, path := range included {
		if !rules.Included(path) {
			t.Errorf("%q 应当留在构建上下文里，但被 .dockerignore 排掉了", path)
		}
	}
}

func loadDockerignoreRules(t *testing.T, repositoryRoot string) *buildctx.Rules {
	t.Helper()
	rules, err := buildctx.LoadDockerignore(filepath.Join(repositoryRoot, ".dockerignore"))
	if err != nil {
		t.Fatalf("加载 .dockerignore: %v", err)
	}
	return rules
}

func isIntentionallyExcluded(path string) bool {
	for _, name := range intentionallyExcludedTracked {
		if path == name || strings.HasPrefix(path, name+"/") || strings.Contains(path, "/"+name+"/") {
			return true
		}
	}
	return false
}

func gitTrackedFiles(t *testing.T, repositoryRoot string) []string {
	t.Helper()
	cmd := exec.Command("git", "-C", repositoryRoot, "ls-files", "-z")
	output, err := cmd.Output()
	if err != nil {
		t.Skipf("无法执行 git ls-files（跳过）：%v", err)
	}
	var files []string
	for _, path := range strings.Split(string(output), "\x00") {
		if path != "" {
			files = append(files, filepath.ToSlash(path))
		}
	}
	return files
}

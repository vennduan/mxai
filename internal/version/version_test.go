package version

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// .goreleaser.yaml 控制发行到用户手里的两个身份标识：tarball 的名称（project_name 构建到 name_template）
// 与二进制文件（binary）；Dockerfile 把同一个名字写进镜像的启动入口。
// 产品名必须统一为当前部署体 `mxai`；下游任何把自己的名字写回 dujiao-next 的行为，都会让
// 已发布的制品带着上游品牌出货，所以用测试钉死。
const releasedProductName = "mxai"

// thin struct：只取出 `project_name` / builds[0].id+binary / archives[0].ids / release footer，
// 其他键值对（前端的构建 hooks、changelog 分组）不在核验范围内。
type releaseBinaryConfig struct {
	ProjectName string         `yaml:"project_name"`
	Builds      []buildEntry   `yaml:"builds"`
	Archives    []archiveEntry `yaml:"archives"`
	Release     releaseEntry   `yaml:"release"`
}

type buildEntry struct {
	ID     string `yaml:"id"`
	Binary string `yaml:"binary"`
}

type archiveEntry struct {
	IDs []string `yaml:"ids"`
}

type releaseEntry struct {
	Footer string `yaml:"footer"`
}

func TestReleaseArtifactsAreDeployProductName(t *testing.T) {
	t.Parallel()

	repoRoot := filepath.Join("..", "..")
	raw, err := os.ReadFile(filepath.Join(repoRoot, ".goreleaser.yaml"))
	if err != nil {
		t.Fatalf("read .goreleaser.yaml from repo root: %v", err)
	}

	var cfg releaseBinaryConfig
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("parse .goreleaser.yaml: %v", err)
	}

	if cfg.ProjectName != releasedProductName {
		t.Errorf("project_name = %q, want %q（发行包名 = 产品名）", cfg.ProjectName, releasedProductName)
	}
	if len(cfg.Builds) < 1 {
		t.Fatalf("no build entry in .goreleaser.yaml")
	}
	if b := cfg.Builds[0]; b.ID != releasedProductName {
		t.Errorf("build id = %q, want %q（归档时通过 id 关联构建产物）", b.ID, releasedProductName)
	}
	if b := cfg.Builds[0]; b.Binary != releasedProductName {
		t.Errorf("build binary = %q, want %q（输出文件名 = 产品名）", b.Binary, releasedProductName)
	}
	if len(cfg.Archives) < 1 {
		t.Fatalf("no archive entry in .goreleaser.yaml")
	}
	for _, id := range cfg.Archives[0].IDs {
		if id != releasedProductName {
			t.Errorf("archive id = %q, want %q（不把 dujiao-next 构建产物打进包）", id, releasedProductName)
		}
	}
	// 出品说明被写进 release notes 的 footer，不指向已归入上游的文档站。
	if strings.Contains(cfg.Release.Footer, "dujiao-next.com") {
		t.Errorf("release footer docs link still points to upstream: %q", cfg.Release.Footer)
	}
	if strings.Contains(cfg.Release.Footer, "dujiao-next") {
		t.Errorf("release footer includes dujiao-next: %q", cfg.Release.Footer)
	}

	// Dockerfile：从 stage2 的出包名到 stage3 的镜像启动入口，落盘与启动文件名必须是 mxai。
	dockerfilePath := filepath.Join(repoRoot, "Dockerfile")
	dockerfile, err := os.ReadFile(dockerfilePath)
	if err != nil {
		t.Fatalf("read Dockerfile from repo root: %v", err)
	}
	rawFile := string(dockerfile)
	if !strings.Contains(rawFile, "-o /out/mxai") {
		t.Errorf("Dockerfile build output name is not %q", releasedProductName)
	}
	if !strings.Contains(rawFile, `COPY --from=builder /out/mxai /app/mxai`) {
		t.Errorf("Dockerfile stage3 copy target is not %q", releasedProductName)
	}
	if !strings.Contains(rawFile, `CMD ["./mxai"]`) {
		t.Errorf("Dockerfile CMD is not ./%q", releasedProductName)
	}
	if strings.Contains(rawFile, "-o /out/dujiao-next") ||
		strings.Contains(rawFile, `CMD ["./dujiao-next"]`) ||
		strings.Contains(rawFile, "/app/dujiao-next") {
		t.Errorf("Dockerfile still names the artifact dujiao-next")
	}
}

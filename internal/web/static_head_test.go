package web

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
)

// 与 #176 构建期注入的 dist/index.html 同构：静态 title / description 是中性的 zh-CN 兜底。
const staticHeadFixture = `<!doctype html>
<html lang="zh-CN">
  <head>
    <meta charset="UTF-8" />
    <title>Online Store</title>
    <meta name="description" content="专业的在线工作室，为您提供优质的产品和服务。" />
  </head>
  <body>
    <div id="app"></div>
  </body>
</html>
`

const (
	prodSiteName = "AISubs"
	prodDescZhCN = "AISubs 提供 ChatGPT、Claude、Gemini、Grok 等主流 AI 服务的订阅代充、成品账号与 API 额度充值。"
)

func newStaticHeadUserFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte(staticHeadFixture)},
	}
}

type stubBrandProvider struct {
	brand SiteHeadBrand
	err   error
}

func (s *stubBrandProvider) GetSiteHeadBrand() (SiteHeadBrand, error) {
	return s.brand, s.err
}

func getStaticHead(t *testing.T, r *gin.Engine, path string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want 200", path, w.Code)
	}
	return w, w.Body.String()
}

// §S-STATICHEAD J3：配置为生产值（brand.site_name=AISubs / site_description zh-CN）时，
// 原始 HTML 的 title / description 反映站点品牌，不跑 JS 也能抓到。
func TestStaticHead_ProductionBrand(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	provider := &stubBrandProvider{brand: SiteHeadBrand{
		SiteName: prodSiteName,
		SiteDescription: map[string]string{
			"zh-CN": "AI 订阅充值 · AI 账号 · API 额度",
			"en-US": "AI subscriptions, accounts & API credits",
		},
	}}
	if err := RegisterUser(r, newStaticHeadUserFS(), WithSiteHeadBrand(provider)); err != nil {
		t.Fatalf("RegisterUser: %v", err)
	}

	for _, path := range []string{"/", "/index.html", "/products/1"} {
		t.Run(path, func(t *testing.T) {
			w, body := getStaticHead(t, r, path)
			wantTitle := "<title>AISubs</title>"
			wantDesc := `<meta name="description" content="AI 订阅充值 · AI 账号 · API 额度" />`
			if !strings.Contains(body, wantTitle) {
				t.Fatalf("body missing %q:\n%s", wantTitle, body)
			}
			if !strings.Contains(body, wantDesc) {
				t.Fatalf("body missing %q:\n%s", wantDesc, body)
			}
			if strings.Contains(body, "Online Store") || strings.Contains(body, "专业的在线工作室") {
				t.Fatalf("static fallback should be replaced:\n%s", body)
			}
			if got := w.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
				t.Fatalf("Content-Type = %q, want text/html*", got)
			}
			if got := w.Header().Get("Cache-Control"); got != indexCacheControl {
				t.Fatalf("Cache-Control = %q, want %q", got, indexCacheControl)
			}
		})
	}
}

// §S-STATICHEAD J3：改配置后注入值跟着变（同一进程、同一路由）。
func TestStaticHead_FollowsBrandSettingsChange(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	provider := &stubBrandProvider{brand: SiteHeadBrand{
		SiteName:        "BrandA",
		SiteDescription: map[string]string{"zh-CN": "Desc A"},
	}}
	if err := RegisterUser(r, newStaticHeadUserFS(), WithSiteHeadBrand(provider)); err != nil {
		t.Fatalf("RegisterUser: %v", err)
	}

	_, body := getStaticHead(t, r, "/")
	if !strings.Contains(body, "<title>BrandA</title>") || !strings.Contains(body, `content="Desc A"`) {
		t.Fatalf("first render mismatch:\n%s", body)
	}

	provider.brand = SiteHeadBrand{
		SiteName:        "BrandB",
		SiteDescription: map[string]string{"zh-CN": "Desc B"},
	}
	_, body = getStaticHead(t, r, "/")
	if !strings.Contains(body, "<title>BrandB</title>") || !strings.Contains(body, `content="Desc B"`) {
		t.Fatalf("second render did not follow settings change:\n%s", body)
	}
	if strings.Contains(body, "BrandA") || strings.Contains(body, "Desc A") {
		t.Fatalf("stale brand present after change:\n%s", body)
	}
}

// §S-STATICHEAD J3：配置缺省 / 读取失败 / 未注入 provider → 原样返回构建期静态兜底。
func TestStaticHead_FallsBackToStaticDefaults(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name  string
		build func(r *gin.Engine) error
	}{
		{
			name: "no provider",
			build: func(r *gin.Engine) error {
				return RegisterUser(r, newStaticHeadUserFS())
			},
		},
		{
			name: "empty brand",
			build: func(r *gin.Engine) error {
				return RegisterUser(r, newStaticHeadUserFS(), WithSiteHeadBrand(&stubBrandProvider{}))
			},
		},
		{
			name: "provider error",
			build: func(r *gin.Engine) error {
				return RegisterUser(r, newStaticHeadUserFS(), WithSiteHeadBrand(&stubBrandProvider{err: errors.New("boom")}))
			},
		},
		{
			name: "whitespace-only brand",
			build: func(r *gin.Engine) error {
				return RegisterUser(r, newStaticHeadUserFS(), WithSiteHeadBrand(&stubBrandProvider{brand: SiteHeadBrand{
					SiteName:        "   ",
					SiteDescription: map[string]string{"zh-CN": "  "},
				}}))
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := gin.New()
			if err := c.build(r); err != nil {
				t.Fatalf("RegisterUser: %v", err)
			}
			_, body := getStaticHead(t, r, "/")
			if body != staticHeadFixture {
				t.Fatalf("body should be unchanged static fallback:\ngot:\n%s\nwant:\n%s", body, staticHeadFixture)
			}
		})
	}
}

// §S-STATICHEAD J3：配置值做 HTML 转义，不能破坏文档结构或注入标签。
func TestStaticHead_EscapesHTML(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	provider := &stubBrandProvider{brand: SiteHeadBrand{
		SiteName:        `A&B <script>alert("x")</script> 'q'`,
		SiteDescription: map[string]string{"zh-CN": `desc <b>&"quote"</b> $1`},
	}}
	if err := RegisterUser(r, newStaticHeadUserFS(), WithSiteHeadBrand(provider)); err != nil {
		t.Fatalf("RegisterUser: %v", err)
	}

	_, body := getStaticHead(t, r, "/")
	if strings.Contains(body, "<script>alert") || strings.Contains(body, "<b>") {
		t.Fatalf("unescaped markup leaked into head:\n%s", body)
	}
	wantTitle := `<title>A&amp;B &lt;script&gt;alert(&#34;x&#34;)&lt;/script&gt; &#39;q&#39;</title>`
	if !strings.Contains(body, wantTitle) {
		t.Fatalf("body missing escaped title %q:\n%s", wantTitle, body)
	}
	wantDesc := `<meta name="description" content="desc &lt;b&gt;&amp;&#34;quote&#34;&lt;/b&gt; $1" />`
	if !strings.Contains(body, wantDesc) {
		t.Fatalf("body missing escaped description %q:\n%s", wantDesc, body)
	}
	// 原有结构仍完整：只替换标签内容，不重复插入 meta。
	if got := strings.Count(body, `name="description"`); got != 1 {
		t.Fatalf("description meta count = %d, want 1", got)
	}
	if got := strings.Count(body, "<title>"); got != 1 {
		t.Fatalf("title count = %d, want 1", got)
	}
}

// 描述语言选择：优先 zh-CN，其次受支持语言顺序，缺省时单项保留兜底。
func TestStaticHead_DescriptionLocaleSelection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name        string
		brand       SiteHeadBrand
		wantTitle   string
		wantDesc    string
		keepDefault string
	}{
		{
			name: "prefers zh-CN",
			brand: SiteHeadBrand{
				SiteName:        "AISubs",
				SiteDescription: map[string]string{"en-US": "EN desc", "zh-TW": "TW desc", "zh-CN": "CN desc"},
			},
			wantTitle: "<title>AISubs</title>",
			wantDesc:  `content="CN desc"`,
		},
		{
			name: "falls back to en-US when zh-CN empty",
			brand: SiteHeadBrand{
				SiteName:        "AISubs",
				SiteDescription: map[string]string{"zh-CN": "  ", "en-US": "EN desc"},
			},
			wantTitle: "<title>AISubs</title>",
			wantDesc:  `content="EN desc"`,
		},
		{
			name: "title only keeps static description",
			brand: SiteHeadBrand{
				SiteName: "AISubs",
			},
			wantTitle:   "<title>AISubs</title>",
			wantDesc:    `content="专业的在线工作室，为您提供优质的产品和服务。"`,
			keepDefault: "",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := gin.New()
			if err := RegisterUser(r, newStaticHeadUserFS(), WithSiteHeadBrand(&stubBrandProvider{brand: c.brand})); err != nil {
				t.Fatalf("RegisterUser: %v", err)
			}
			_, body := getStaticHead(t, r, "/")
			if !strings.Contains(body, c.wantTitle) {
				t.Fatalf("missing %q:\n%s", c.wantTitle, body)
			}
			if !strings.Contains(body, c.wantDesc) {
				t.Fatalf("missing %q:\n%s", c.wantDesc, body)
			}
		})
	}
}

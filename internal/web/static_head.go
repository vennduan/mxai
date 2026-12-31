package web

import (
	"html"
	"regexp"
	"sort"
	"strings"
)

// SiteHeadBrand 是 user SPA 原始 HTML 静态 head 的品牌来源
// （对应站点配置 brand.site_name / brand.site_description）。
type SiteHeadBrand struct {
	SiteName        string
	SiteDescription map[string]string
}

// SiteHeadBrandProvider 提供静态 head 的品牌信息。
// 实现方应自带缓存，避免每个 index 请求都查库；返回错误或空值时
// 分发层回落到构建期注入的静态兜底（#176），不报错、不返回空标题。
type SiteHeadBrandProvider interface {
	GetSiteHeadBrand() (SiteHeadBrand, error)
}

// UserSPAOption 定制 user SPA 的分发行为。
type UserSPAOption func(*userSPAOptions)

type userSPAOptions struct {
	siteHeadBrand SiteHeadBrandProvider
}

// WithSiteHeadBrand 指定静态 head 的品牌来源（item 1174）。
func WithSiteHeadBrand(provider SiteHeadBrandProvider) UserSPAOption {
	return func(o *userSPAOptions) {
		o.siteHeadBrand = provider
	}
}

var (
	staticTitleTagRe = regexp.MustCompile(`(?is)<title\b[^>]*>.*?</title>`)
	staticDescMetaRe = regexp.MustCompile(`(?is)<meta\b[^>]*\bname\s*=\s*["']description["'][^>]*>`)
)

// 静态 head 描述的多语言优先级：站点默认语言 zh-CN 优先，其次其余受支持语言。
var staticHeadDescriptionLocales = []string{"zh-CN", "zh-TW", "en-US"}

// pickSiteDescription 从 brand.site_description 选一条静态描述。
// 优先 zh-CN（与 #176 兜底语言一致），其次其余受支持语言，最后取任意非空值（按语言键排序，结果稳定）。
func pickSiteDescription(descriptions map[string]string) string {
	if len(descriptions) == 0 {
		return ""
	}
	for _, locale := range staticHeadDescriptionLocales {
		if v := strings.TrimSpace(descriptions[locale]); v != "" {
			return v
		}
	}
	keys := make([]string, 0, len(descriptions))
	for k := range descriptions {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if v := strings.TrimSpace(descriptions[k]); v != "" {
			return v
		}
	}
	return ""
}

// renderStaticHead 把构建期 index.html 的 <title> / meta description 替换为站点品牌配置值。
// - 品牌缺省（或 provider 报错）→ 原样返回构建期静态值，保证不空标题、不 500；
// - 只替换已有标签，不引入第二套文案字面量；
// - 配置值经 HTML 转义，防止 `<`、`&`、引号破坏文档结构。
func renderStaticHead(index []byte, brand SiteHeadBrand, err error) []byte {
	if err != nil {
		return index
	}
	title := strings.TrimSpace(brand.SiteName)
	description := pickSiteDescription(brand.SiteDescription)
	if title == "" && description == "" {
		return index
	}

	out := string(index)
	if title != "" {
		tag := "<title>" + html.EscapeString(title) + "</title>"
		if loc := staticTitleTagRe.FindStringIndex(out); loc != nil {
			out = out[:loc[0]] + tag + out[loc[1]:]
		} else if headEnd := strings.Index(strings.ToLower(out), "</head>"); headEnd >= 0 {
			out = out[:headEnd] + "  " + tag + "\n" + out[headEnd:]
		}
	}
	if description != "" {
		tag := `<meta name="description" content="` + html.EscapeString(description) + `" />`
		if loc := staticDescMetaRe.FindStringIndex(out); loc != nil {
			out = out[:loc[0]] + tag + out[loc[1]:]
		} else if headEnd := strings.Index(strings.ToLower(out), "</head>"); headEnd >= 0 {
			out = out[:headEnd] + "  " + tag + "\n" + out[headEnd:]
		}
	}
	return []byte(out)
}

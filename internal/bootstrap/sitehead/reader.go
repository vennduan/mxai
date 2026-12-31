package sitehead

import (
	"sync"
	"time"

	settingsapp "github.com/dujiao-next/internal/modules/settings/application"
	"github.com/dujiao-next/internal/web"
)

// defaultCacheTTL 与公开配置缓存 TTL（60s）对齐：避免每个 user index 请求都查库；
// 后台修改品牌设置后最迟一个 TTL 生效。读取失败不写缓存，下个请求重试。
const defaultCacheTTL = 60 * time.Second

// Reader 把站点设置里的品牌配置适配为 web.SiteHeadBrandProvider，并做进程内 TTL 缓存。
type Reader struct {
	settings *settingsapp.Service
	ttl      time.Duration
	now      func() time.Time

	mu        sync.Mutex
	hasCache  bool
	expiresAt time.Time
	cached    web.SiteHeadBrand
}

// New 创建静态 head 品牌读取适配器。
func New(settings *settingsapp.Service) *Reader {
	return &Reader{settings: settings, ttl: defaultCacheTTL, now: time.Now}
}

// GetSiteHeadBrand 返回 brand.site_name / brand.site_description。
// 设置服务为空或配置缺省时返回零值（消费方回落到构建期静态兜底）。
func (r *Reader) GetSiteHeadBrand() (web.SiteHeadBrand, error) {
	if r == nil || r.settings == nil {
		return web.SiteHeadBrand{}, nil
	}
	now := r.now()

	r.mu.Lock()
	if r.hasCache && now.Before(r.expiresAt) {
		cached := r.cached
		r.mu.Unlock()
		return cached, nil
	}
	r.mu.Unlock()

	brand, err := r.settings.GetSiteBrand()
	if err != nil {
		return web.SiteHeadBrand{}, err
	}
	result := web.SiteHeadBrand{
		SiteName:        brand.SiteName,
		SiteDescription: brand.SiteDescription,
	}

	r.mu.Lock()
	r.cached = result
	r.hasCache = true
	r.expiresAt = now.Add(r.ttl)
	r.mu.Unlock()
	return result, nil
}

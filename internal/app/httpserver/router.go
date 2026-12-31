package httpserver

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/dujiao-next/internal/app/container"
	"github.com/dujiao-next/internal/app/httpserver/middleware"
	"github.com/dujiao-next/internal/authz"
	adminauthwiring "github.com/dujiao-next/internal/bootstrap/adminauth"
	adminauthzwiring "github.com/dujiao-next/internal/bootstrap/adminauthz"
	adminuserwiring "github.com/dujiao-next/internal/bootstrap/adminuser"
	affiliatebootstrap "github.com/dujiao-next/internal/bootstrap/affiliate"
	catalogproductbootstrap "github.com/dujiao-next/internal/bootstrap/catalogproduct"
	channelwiring "github.com/dujiao-next/internal/bootstrap/channelapi"
	channeluserwiring "github.com/dujiao-next/internal/bootstrap/channeluser"
	fulfillmentwiring "github.com/dujiao-next/internal/bootstrap/fulfillment"
	orderwiring "github.com/dujiao-next/internal/bootstrap/order"
	paymentwiring "github.com/dujiao-next/internal/bootstrap/payment"
	publicconfigwiring "github.com/dujiao-next/internal/bootstrap/publicconfig"
	resellerbootstrap "github.com/dujiao-next/internal/bootstrap/reseller"
	sitehead "github.com/dujiao-next/internal/bootstrap/sitehead"
	upstreamwiring "github.com/dujiao-next/internal/bootstrap/upstreamapi"
	userauthwiring "github.com/dujiao-next/internal/bootstrap/userauth"
	walletbootstrap "github.com/dujiao-next/internal/bootstrap/wallet"
	"github.com/dujiao-next/internal/cache"
	"github.com/dujiao-next/internal/config"
	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/logger"
	apicredentialtransport "github.com/dujiao-next/internal/modules/apicredential/transport/http"
	auditlogtransport "github.com/dujiao-next/internal/modules/auditlog/transport/http"
	captchahttp "github.com/dujiao-next/internal/modules/captcha/transport/http"
	cardsecrettransport "github.com/dujiao-next/internal/modules/cardsecret/transport/http"
	carttransport "github.com/dujiao-next/internal/modules/cart/transport/http"
	categoryhttp "github.com/dujiao-next/internal/modules/catalog/category/transport/http"
	mappinghttp "github.com/dujiao-next/internal/modules/catalog/mapping/transport/http"
	producthttp "github.com/dujiao-next/internal/modules/catalog/product/transport/http"
	contenttransport "github.com/dujiao-next/internal/modules/content/transport/http"
	coupontransport "github.com/dujiao-next/internal/modules/coupon/transport/http"
	dashboardtransport "github.com/dujiao-next/internal/modules/dashboard/transport/http"
	giftcardtransport "github.com/dujiao-next/internal/modules/giftcard/transport/http"
	memberlevelproductadapter "github.com/dujiao-next/internal/modules/memberlevel/infrastructure/productadapter"
	memberleveltransport "github.com/dujiao-next/internal/modules/memberlevel/transport/http"
	notificationtransport "github.com/dujiao-next/internal/modules/notification/transport/http"
	procurementtransport "github.com/dujiao-next/internal/modules/procurement/transport/http"
	promotiontransport "github.com/dujiao-next/internal/modules/promotion/transport/http"
	settingstransport "github.com/dujiao-next/internal/modules/settings/transport/http"
	sitemapbrand "github.com/dujiao-next/internal/modules/sitemap/infrastructure/settingsbrand"
	sitemaptransport "github.com/dujiao-next/internal/modules/sitemap/transport/http"
	telegramchanneltransport "github.com/dujiao-next/internal/modules/telegram/channelbot/transport/http"
	"github.com/dujiao-next/internal/platform/database/gormdb"
	"github.com/dujiao-next/internal/platform/http/uploadfs"
	varianttable "github.com/dujiao-next/internal/platform/imagevariant/varianttable"
	"github.com/dujiao-next/internal/web"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// SetupRouter 初始化路由。
func SetupRouter(cfg *config.Config, c *container.Container) *gin.Engine {
	log := logger.L
	if log == nil {
		log = logger.Init(cfg.Server.Mode, cfg.Log.ToLoggerOptions())
	}
	r := gin.New()
	if err := configureTrustedProxies(r, cfg.Server.TrustedProxies, log); err != nil {
		panic(fmt.Errorf("server.trusted_proxies 配置错误: %w", err))
	}
	captchaVerifier := captchahttp.NewVerifier(c.CaptchaService)

	// 初始化 Handler（按前台/后台分组）
	adminAuthHandlers := adminauthwiring.New(c)
	adminLoginHandler := adminAuthHandlers.Login
	admin2FAHandler := adminAuthHandlers.TwoFA
	adminUser2FAHandler := adminAuthHandlers.UserTwoFA
	adminUserHandler := adminuserwiring.NewHandler(c)
	adminAuthzHandler := adminauthzwiring.NewHandler(c)
	adminFulfillmentHandler := fulfillmentwiring.NewAdminHandler(c)
	orderHandlers := orderwiring.New(c)
	adminOrderHandler := orderHandlers.Admin
	adminOrderRefundHandler := orderHandlers.AdminRefund
	userOrderHandler := orderHandlers.User
	guestOrderHandler := orderHandlers.Guest
	orderPreviewHandler := orderHandlers.Preview
	orderCreateHandler := orderHandlers.Create
	paymentHandlers := paymentwiring.New(c)
	paymentLatestHandler := paymentHandlers.Latest
	paymentWriteHandler := paymentHandlers.Write
	adminPaymentHandler := paymentHandlers.Admin
	adminPaymentChannelHandler := paymentHandlers.AdminChannel
	paymentWebhookHandler := paymentHandlers.Webhook
	paymentCallbackHandler := paymentHandlers.Callback
	paymentEpayRedirectHandler := paymentHandlers.EpayRedirect
	publicConfigHandler := publicconfigwiring.NewHandler(c)
	userCartHandler := carttransport.NewUserHandler(c.CartService)
	channelHandler := channelwiring.NewHandler(c)
	upstreamHandler := upstreamwiring.NewHandler(c)
	publicContentHandler := contenttransport.NewPublicHandler(
		c.ContentPostService,
		c.ContentPostCategoryService,
		c.ContentBannerService,
	)
	publicCatalogHandler := catalogproductbootstrap.NewPublicHTTP(catalogproductbootstrap.PublicHTTPDependencies{
		Products:      c.ProductReadService,
		Hidden:        c.ResellerStore,
		Pricer:        c.ResellerPricingResolver,
		Promotions:    c.PromotionRepo,
		MemberLevels:  c.MemberLevelService,
		Mappings:      c.ProductMappingRepo,
		SKUMappings:   c.SKUMappingRepo,
		RelatedPosts:  c.ContentPostService,
		ImageVariants: varianttable.New("./uploads"),
	})
	publicCategoryHandler := categoryhttp.NewPublicHandler(c.CategoryService)
	adminContentHandler := contenttransport.NewAdminHandler(
		c.ContentPostService,
		c.ContentPostCategoryService,
		c.ContentBannerService,
		c.ContentMediaService,
	)
	adminDashboardHandler := dashboardtransport.NewAdminHandler(c.DashboardService)
	adminMemberLevelHandler := memberleveltransport.NewAdminHandler(c.MemberLevelService, memberlevelproductadapter.New(c.ProductRepo, c.ProductSKURepo))
	publicMemberLevelHandler := memberleveltransport.NewPublicHandler(c.MemberLevelService)
	userMemberLevelHandler := memberleveltransport.NewUserHandler(c.MemberLevelService, memberlevelproductadapter.New(c.ProductRepo, c.ProductSKURepo))
	userAuthHandlers := userauthwiring.New(c)
	userProfileHandler := userAuthHandlers.Profile
	userEmailHandler := userAuthHandlers.Email
	userPasswordHandler := userAuthHandlers.Password
	userVerifyHandler := userAuthHandlers.Verify
	userLoginHandler := userAuthHandlers.Login
	user2FAHandler := userAuthHandlers.TwoFA
	userTelegramOIDCHandler := userAuthHandlers.TelegramOIDC
	userTelegramHandler := userAuthHandlers.Telegram
	userGoogleHandler := userAuthHandlers.Google
	userInviteHandler := userAuthHandlers.Invite
	walletHandlers := walletbootstrap.New(c)
	userWalletHandler := walletHandlers.User
	adminWalletHandler := walletHandlers.Admin
	channelWalletHandler := walletHandlers.Channel
	channelMemberLevelHandler := memberleveltransport.NewChannelHandler(c.MemberLevelService)
	adminApiCredentialHandler := apicredentialtransport.NewAdminHandler(c.ApiCredentialService)
	userApiCredentialHandler := apicredentialtransport.NewUserHandler(c.ApiCredentialService)
	adminAuditLogHandler := auditlogtransport.NewAdminHandler(c.AuthzAuditService, c.UserLoginLogService, c.DataAccessAuditService)
	adminCardSecretHandler := cardsecrettransport.NewAdminHandler(c.CardSecretService)
	adminCatalogCategoryHandler := categoryhttp.NewAdminCategoryHandler(c.CategoryService)
	adminCatalogProductHandler := producthttp.NewAdminProductHandler(
		c.ProductReadService,
		c.ProductWriteService,
		c.ProductAdminService,
		c.SettingService,
		c.ProductMappingRepo,
		c.SKUMappingRepo,
	)
	adminCatalogProductMappingHandler := mappinghttp.NewAdminHandler(c.ProductMappingService)
	userAuditLogHandler := auditlogtransport.NewUserHandler(c.UserLoginLogService)
	adminCouponHandler := coupontransport.NewAdminHandler(c.CouponAdminService)
	adminGiftCardHandler := giftcardtransport.NewAdminHandler(c.GiftCardService)
	userGiftCardHandler := giftcardtransport.NewUserHandler(c.GiftCardService, captchaVerifier)
	channelGiftCardHandler := giftcardtransport.NewChannelHandler(
		c.GiftCardService,
		channeluserwiring.NewSimpleProvisioner(c.UserAuthService),
	)
	channelAffiliateHandler := affiliatebootstrap.NewChannelHandler(c)
	channelTelegramBotHandler := telegramchanneltransport.NewChannelBotHandler(c.SettingService, c.ChannelClientService)
	adminSettingsHandler := settingstransport.NewAdminHandler(c.SettingService)
	adminPromotionHandler := promotiontransport.NewAdminHandler(c.PromotionAdminService)
	adminNotificationHandler := notificationtransport.NewAdminHandler(c.SettingService, c.NotificationLogService, c.NotificationService)
	adminProcurementHandler := procurementtransport.NewAdminHandler(c.ProcurementOrderService)
	resellerHandlers := resellerbootstrap.New(c)
	userResellerHandler := resellerHandlers.User
	userResellerProductSettingHandler := resellerHandlers.UserProductSetting
	userResellerFinanceHandler := resellerHandlers.UserFinance
	userResellerOrderHandler := resellerHandlers.UserOrder
	adminResellerManagementHandler := resellerHandlers.AdminManagement
	adminResellerProfileDetailHandler := resellerHandlers.AdminProfileDetail
	adminResellerSiteConfigHandler := resellerHandlers.AdminSiteConfig
	adminResellerProductSettingHandler := resellerHandlers.AdminProductSetting
	adminResellerOperationsHandler := resellerHandlers.AdminOperations
	adminResellerFinanceHandler := resellerHandlers.AdminFinance

	redisPrefix := strings.TrimSpace(cfg.Redis.Prefix)
	if redisPrefix == "" {
		redisPrefix = constants.RedisPrefixDefault
	}
	redisClient := cache.Client()
	loginRule := middleware.RateLimitRule{
		Prefix:        fmt.Sprintf("%s:rate:login", redisPrefix),
		WindowSeconds: cfg.Security.LoginRateLimit.WindowSeconds,
		MaxRequests:   cfg.Security.LoginRateLimit.MaxAttempts,
		BlockSeconds:  cfg.Security.LoginRateLimit.BlockSeconds,
		MessageKey:    "error.login_too_many",
	}
	adminLoginRule := middleware.RateLimitRule{
		Prefix:        fmt.Sprintf("%s:rate:admin_login", redisPrefix),
		WindowSeconds: cfg.Security.LoginRateLimit.WindowSeconds,
		MaxRequests:   cfg.Security.LoginRateLimit.MaxAttempts,
		BlockSeconds:  cfg.Security.LoginRateLimit.BlockSeconds,
		MessageKey:    "error.login_too_many",
	}
	guestReadRule := middleware.RateLimitRule{
		Prefix:        fmt.Sprintf("%s:rate:guest_orders:read", redisPrefix),
		WindowSeconds: 60,
		MaxRequests:   120,
		BlockSeconds:  60,
		MessageKey:    "error.rate_limited",
	}
	guestWriteRule := middleware.RateLimitRule{
		Prefix:        fmt.Sprintf("%s:rate:guest_orders:write", redisPrefix),
		WindowSeconds: 60,
		MaxRequests:   20,
		BlockSeconds:  300,
		MessageKey:    "error.rate_limited",
	}
	upstreamAPIRule := middleware.RateLimitRule{
		Prefix:        fmt.Sprintf("%s:rate:upstream_api", redisPrefix),
		WindowSeconds: 60,
		MaxRequests:   60,
		BlockSeconds:  30,
		MessageKey:    "error.rate_limited",
	}
	// 渠道 API：按 IP|渠道 Key 计数，Bot 单机高频调用给足余量
	channelAPIRule := middleware.RateLimitRule{
		Prefix:        fmt.Sprintf("%s:rate:channel_api", redisPrefix),
		WindowSeconds: 60,
		MaxRequests:   600,
		BlockSeconds:  30,
		MessageKey:    "error.rate_limited",
	}
	// 支付回调 / webhook / 上游回调：网关重试频率远低于此
	callbackRule := middleware.RateLimitRule{
		Prefix:        fmt.Sprintf("%s:rate:callback", redisPrefix),
		WindowSeconds: 60,
		MaxRequests:   120,
		BlockSeconds:  60,
		MessageKey:    "error.rate_limited",
	}
	// 礼品卡兑换：按用户+IP 计数
	giftCardRedeemRule := middleware.RateLimitRule{
		Prefix:        fmt.Sprintf("%s:rate:gift_card_redeem", redisPrefix),
		WindowSeconds: 60,
		MaxRequests:   10,
		BlockSeconds:  300,
		MessageKey:    "error.rate_limited",
	}

	// middleware.RequestIDMiddleware 必须前置于 middleware.RecoveryMiddleware：panic 日志与响应都依赖 request_id。
	r.Use(middleware.RequestIDMiddleware())
	r.Use(middleware.RecoveryMiddleware())
	r.Use(middleware.LoggerMiddleware(log))
	// 安全响应头：先于 CORS / 回调路由 写入，让所有响应（含 OPTIONS 预检与提前中止的
	// 429/401/500）都带 nosniff / Referrer-Policy / frame-ancestors，再后面路由里自己 Set 的
	// 同名头（uploadfs 的 CSP sandbox）仍然后写覆盖。
	r.Use(middleware.SecurityHeadersMiddleware(
		middleware.BuildFrameAncestors(cfg.Security.FrameAncestors, cfg.TelegramAuth.MiniAppURL != ""),
	))
	r.Use(middleware.CORSMiddleware(cfg.CORS))
	r.Use(middleware.CallbackRouteMiddleware(c.SettingService, paymentCallbackHandler, paymentWebhookHandler, upstreamHandler))

	// 静态文件服务（上传的图片）必须放在前面。
	// 所有上传文件一律禁止脚本：即使上传校验被绕过（如 telegram 场景不限扩展名、上游图片），
	// 直接打开 /uploads/x.html 也不会在站点源下执行脚本；<img src> 引用不受影响。
	// SVG 额外强制下载；CSP sandbox / nosniff / 强制下载对任何状态都生效。
	// Cache-Control 只在命中真实文件时由 uploadfs.Handler 设置，404 不会带缓存头。
	// 档位请求（xxx-480.jpg 形态）即使档位文件不存在也回 200：uploadfs.Handler 按后端档位目录
	// （internal/shared/imagevariant）现场补派生并缓存，前端不需要判断档位是否存在。
	uploadsHandler := http.StripPrefix("/uploads", uploadfs.New("./uploads"))
	r.GET("/uploads/*filepath", gin.WrapH(uploadsHandler))
	r.HEAD("/uploads/*filepath", gin.WrapH(uploadsHandler))

	// SEO 资源（动态生成）。
	sitemaptransport.RegisterRoutes(r, sitemaptransport.NewHandler(c.SitemapService, sitemapbrand.New(c.SettingService)))

	apiV1 := r.Group("/api/v1")
	// 允许爬虫抓取公开接口用于渲染，但 JSON 响应本身不应进入搜索索引
	apiV1.Use(func(c *gin.Context) {
		c.Header("X-Robots-Tag", "noindex")
		c.Next()
	})
	registerStorefrontRoutes(apiV1, cfg, c, publicContentHandler, publicCatalogHandler, publicCategoryHandler, userResellerHandler, userResellerProductSettingHandler, userResellerFinanceHandler, userResellerOrderHandler, userApiCredentialHandler, userAuditLogHandler, userGiftCardHandler, publicMemberLevelHandler, userMemberLevelHandler, userProfileHandler, userEmailHandler, userPasswordHandler, userVerifyHandler, userTelegramOIDCHandler, userTelegramHandler, userGoogleHandler, userLoginHandler, user2FAHandler, userInviteHandler, publicConfigHandler, userCartHandler, userOrderHandler, guestOrderHandler, orderPreviewHandler, orderCreateHandler, paymentLatestHandler, paymentWriteHandler, userWalletHandler, redisClient, loginRule, guestReadRule, guestWriteRule, giftCardRedeemRule)
	registerUpstreamRoutes(apiV1, c, upstreamHandler, redisClient, upstreamAPIRule, callbackRule)
	registerChannelRoutes(apiV1, c, channelHandler, channelMemberLevelHandler, channelGiftCardHandler, channelAffiliateHandler, channelTelegramBotHandler, channelWalletHandler, redisClient, channelAPIRule)
	registerPaymentCallbackRoutes(apiV1, paymentCallbackHandler, paymentWebhookHandler, paymentEpayRedirectHandler, redisClient, callbackRule)
	registerAdminRoutes(r, apiV1, cfg, c, adminLoginHandler, admin2FAHandler, adminUser2FAHandler, adminUserHandler, adminAuthzHandler, adminFulfillmentHandler, adminOrderHandler, adminOrderRefundHandler, adminContentHandler, adminDashboardHandler, adminMemberLevelHandler, adminApiCredentialHandler, adminAuditLogHandler, adminCardSecretHandler, adminCatalogCategoryHandler, adminCatalogProductHandler, adminCatalogProductMappingHandler, adminCouponHandler, adminGiftCardHandler, adminPromotionHandler, adminNotificationHandler, adminProcurementHandler, adminResellerManagementHandler, adminResellerProfileDetailHandler, adminResellerSiteConfigHandler, adminResellerProductSettingHandler, adminResellerOperationsHandler, adminResellerFinanceHandler, adminSettingsHandler, adminWalletHandler, adminPaymentHandler, adminPaymentChannelHandler, redisClient, adminLoginRule)

	// 健康检查
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	// 就绪探测：与 /health（liveness）分开，会实际探活 DB / Redis，
	// 依赖不可用时返回 503，供负载均衡或容器编排摘流量使用。
	r.GET("/readyz", newReadinessHandler(readinessDBPinger(), readinessRedisPinger()))

	// 嵌入式前端资源（仅在 -tags fullstack 构建时生效）
	if web.Enabled() {
		// cmd/server 已在数据库初始化之前校验过一次；这里保留是为了兜住其它调用方
		// （测试、未来的其它入口）——重复校验没有代价，漏校验会让 RegisterAdmin panic。
		if err := web.ValidateAdminPath(cfg.Web.AdminPath); err != nil {
			log.Sugar().Fatalf("web.admin_path 配置错误: %v", err)
		}
		if err := web.RegisterAdmin(r, cfg.Web.AdminPath, web.AdminFS()); err != nil {
			log.Sugar().Fatalf("注册 admin SPA 失败: %v", err)
		}
		if err := web.RegisterUser(r, web.UserFS(), web.WithSiteHeadBrand(sitehead.New(c.SettingService))); err != nil {
			log.Sugar().Fatalf("注册 user SPA 失败: %v", err)
		}
	}

	return r
}

// trustedProxiesLoopbackOnlyWarnMsg 是 trusted_proxies 为空或只含回环网段时的启动告警消息键。
const trustedProxiesLoopbackOnlyWarnMsg = "server_trusted_proxies_loopback_only"

// trustedProxiesLoopbackOnlyConsequence 说明 trusted_proxies 不含非回环网段时的后果：
// gin 不采信 X-Forwarded-For，ClientIP() 全部回落到反向代理自身的 TCP 源地址。
const trustedProxiesLoopbackOnlyConsequence = "trusted_proxies 为空或只含回环地址，gin 不会采信 X-Forwarded-For：按 IP 的身份识别将全部落在代理地址上；按 IP 的限流会全站共用一个桶（默认登录 5 次/300s，超限封禁 900s），第 6 个访客即会触发封禁。反向代理 / Docker / CDN 部署请把 trusted_proxies 改为真实代理网段"

func configureTrustedProxies(engine *gin.Engine, trustedProxies []string, log *zap.Logger) error {
	if engine == nil {
		return fmt.Errorf("gin engine is nil")
	}
	for _, rawProxy := range trustedProxies {
		proxy := strings.TrimSpace(rawProxy)
		if proxy == "" {
			return fmt.Errorf("trusted proxy cannot be empty")
		}
		if net.ParseIP(proxy) != nil {
			continue
		}
		_, network, err := net.ParseCIDR(proxy)
		if err != nil {
			return fmt.Errorf("invalid trusted proxy %q: %w", proxy, err)
		}
		ones, bits := network.Mask.Size()
		if ones == 0 && (bits == 32 || bits == 128) {
			return fmt.Errorf("trusted proxy %q would trust every address", proxy)
		}
	}
	if err := engine.SetTrustedProxies(trustedProxies); err != nil {
		return err
	}
	// 只告警不降级：mxai 的登录限流是纯 IP 维度，关掉按 IP 限流等于让登录不受限。
	if !hasNonLoopbackTrustedProxy(trustedProxies) {
		if log == nil {
			log = logger.Z()
		}
		log.Sugar().Warnw(
			trustedProxiesLoopbackOnlyWarnMsg,
			"trusted_proxies", trustedProxies,
			"consequence", trustedProxiesLoopbackOnlyConsequence,
		)
	}
	return nil
}

// hasNonLoopbackTrustedProxy 判断 trusted_proxies 是否至少包含一个非回环网段。
// 单个 IP 与 CIDR 两种写法都按网段判断；只有整段落在 127.0.0.0/8 或 ::1/128 内才算回环。
func hasNonLoopbackTrustedProxy(trustedProxies []string) bool {
	for _, rawProxy := range trustedProxies {
		proxy := strings.TrimSpace(rawProxy)
		if proxy == "" {
			continue
		}
		if ip := net.ParseIP(proxy); ip != nil {
			if !ip.IsLoopback() {
				return true
			}
			continue
		}
		_, network, err := net.ParseCIDR(proxy)
		if err != nil {
			continue
		}
		if !isLoopbackNetwork(network) {
			return true
		}
	}
	return false
}

func isLoopbackNetwork(network *net.IPNet) bool {
	ones, bits := network.Mask.Size()
	switch bits {
	case 32:
		ip4 := network.IP.To4()
		// 必须整段落在 127.0.0.0/8 内（如 127.0.0.1/32）；127.0.0.0/7 这类更宽的网段不算回环。
		return ip4 != nil && ip4[0] == 127 && ones >= 8
	case 128:
		return ones == 128 && network.IP.Equal(net.IPv6loopback)
	default:
		return false
	}
}

type adminPermissionCatalogItem struct {
	Module     string `json:"module"`
	Method     string `json:"method"`
	Object     string `json:"object"`
	Permission string `json:"permission"`
}

func buildAdminPermissionCatalog(engine *gin.Engine) []adminPermissionCatalogItem {
	if engine == nil {
		return []adminPermissionCatalogItem{}
	}

	routes := engine.Routes()
	seen := make(map[string]struct{}, len(routes))
	items := make([]adminPermissionCatalogItem, 0, len(routes))

	for _, item := range routes {
		method := strings.ToUpper(strings.TrimSpace(item.Method))
		if method == "" || method == http.MethodOptions || method == http.MethodHead {
			continue
		}
		if !strings.HasPrefix(item.Path, "/api/v1/admin/") {
			continue
		}
		if item.Path == "/api/v1/admin/login" {
			continue
		}
		if item.Path == "/api/v1/admin/login/verify-2fa" {
			continue
		}
		object := authz.NormalizeObject(item.Path)
		permission := method + ":" + object
		if _, exists := seen[permission]; exists {
			continue
		}
		seen[permission] = struct{}{}
		items = append(items, adminPermissionCatalogItem{
			Module:     deriveAdminPermissionModule(object),
			Method:     method,
			Object:     object,
			Permission: permission,
		})
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].Module == items[j].Module {
			if items[i].Object == items[j].Object {
				return items[i].Method < items[j].Method
			}
			return items[i].Object < items[j].Object
		}
		return items[i].Module < items[j].Module
	})

	return items
}

func deriveAdminPermissionModule(object string) string {
	normalized := strings.TrimPrefix(strings.TrimSpace(object), "/")
	if normalized == "" {
		return "system"
	}
	segments := strings.Split(normalized, "/")
	if len(segments) <= 1 {
		return segments[0]
	}
	if segments[0] != "admin" {
		return segments[0]
	}
	if segments[1] == "authz" {
		return "authz"
	}
	return segments[1]
}

// pingFunc 是依赖探活的最小抽象：返回 nil 表示依赖可用。
type pingFunc func(ctx context.Context) error

// readinessProbeTimeout 限制单次就绪探测的总耗时，避免依赖半死时探针长时间挂起。
const readinessProbeTimeout = 2 * time.Second

// newReadinessHandler 构造 /readyz 就绪处理器。
//
// 与 /health（liveness，只证明进程在监听）不同，/readyz 会实际探活依赖：
//   - dbPing 为 nil 视为数据库未接入（就绪失败，返回 503）——本应用离不开数据库；
//   - redisPing 为 nil 视为 Redis 未启用（不算失败，标注 disabled 供运维辨认）；
//   - 任一必需依赖探活报错，整体返回 503 + status=degraded，便于负载均衡/容器把流量摘掉。
//
// 之所以单独提供 /readyz 而不改 /health：docker-compose healthcheck 与既有部署脚本
// 都打 /health，把依赖失败塞进 /health 会让依赖短暂抖动时容器被反复判 unhealthy/重启。
func newReadinessHandler(dbPing, redisPing pingFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), readinessProbeTimeout)
		defer cancel()

		checks := gin.H{}
		ready := true

		if dbPing == nil {
			checks["database"] = "unconfigured"
			ready = false
		} else if err := dbPing(ctx); err != nil {
			checks["database"] = "error"
			ready = false
		} else {
			checks["database"] = "ok"
		}

		if redisPing == nil {
			checks["redis"] = "disabled"
		} else if err := redisPing(ctx); err != nil {
			checks["redis"] = "error"
			ready = false
		} else {
			checks["redis"] = "ok"
		}

		status := http.StatusOK
		overall := "ok"
		if !ready {
			status = http.StatusServiceUnavailable
			overall = "degraded"
		}
		c.JSON(status, gin.H{"status": overall, "checks": checks})
	}
}

// readinessDBPinger 返回对全局数据库连接的探活函数；连接未初始化时返回 nil。
func readinessDBPinger() pingFunc {
	if gormdb.DB == nil {
		return nil
	}
	sqlDB, err := gormdb.DB.DB()
	if err != nil {
		return nil
	}
	return func(ctx context.Context) error {
		return sqlDB.PingContext(ctx)
	}
}

// readinessRedisPinger 返回对全局 Redis 客户端的探活函数；Redis 未启用时返回 nil。
func readinessRedisPinger() pingFunc {
	client := cache.Client()
	if client == nil {
		return nil
	}
	return func(ctx context.Context) error {
		return client.Ping(ctx).Err()
	}
}

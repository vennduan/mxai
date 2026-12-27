# MXAI 生产就绪走查（2026-12）

对象：`mxai`（Dujiao-Next 数卡商城 fork），worktree 基线 `0183d88c`（main 上一提交 `c2ba7974` 已入库 238 文件视觉体系）。
底稿：[立项盘点-2026-12-03.md](立项盘点-2026-12-03.md)。本文不重复盘点结论，只做**生产就绪四维度**：业务闭环、安全、性能、交互。
方式：只读代码走查，每条结论附文件路径/行号；第一阶段不改代码、不提交。

标注：**P0** 上线前必须堵 / **P1** 上线后首月 / **P2** 长期。

---

## 一、业务闭环走查（数卡商城语境）

### 1.1 主链路结论

| 环节 | 结论 | 关键证据 |
|------|------|----------|
| 商品 → 下单 | ✅ 完整。下单前先查队列可用性（不可用直接拒单），事务内按交付类型建父子单，卡密走行锁预留、人工库存走 `ReserveManualStock` 原子扣减，优惠券校验、分销快照、超时取消任务入队同一事务 | `order/application/order_service.go:430-435`（队列门禁）、`:546`（`WithinTransaction`）、`:615`（`ListAvailableByProductForUpdate`）、`:637`（`ReserveManualStock`）、`:697-719`（超时取消入队失败回滚整单） |
| 支付创建 | ✅ 事务内锁定订单 + 渠道，落 `payment` 记录再返回；渠道配置在**建单时**未做 `ValidateConfig`，只在管理端保存渠道时校验（见 1.2） | `payment/application/payment_service_create.go:83-130`、`payment/transport/http/admin_channel_handler.go:151,246` |
| 回调三通道 | ✅ 统一 `/payments/callback`（GET+POST）、webhook `/payments/webhook/{dujiaopay,paypal,stripe}`、epay 跳转 `/payments/epay-redirect`；回调内**锁订单+锁支付**后再改状态，已成功/同状态直接幂等返回 | `payment/transport/http/callback/routes.go:6-9`、`payment/transport/http/routes.go:63-78`、`payment/application/payment_service_callback.go:110-123`（幂等）、`:258-265`（行锁） |
| 交付三链路 | ✅ 自动（卡密）、人工（后台填内容+结构化表单）、上游（采购单提交/轮询/回调）。支付成功后按子单 `shouldAutoFulfill` 分流入队 | `payment/application/payment_service_callback_dispatch.go:75-96`、`fulfillment/application/service.go:222-330`、`procurement/application/{create,submit,poll,callback}.go` |
| 退款 | ✅ 退回钱包/人工退款两条路，事务内锁单、校验退款窗口（`max_refund_days`）、累计退款不超总额、回退会员等级与累计消费 | `order/application/refund/wallet.go:64-100`、`order/application/refund/service.go:288-320` |
| 结算/钱包 | ✅ 钱包账户+流水（`reference` 唯一索引天然幂等），返利/分销台账走独立幂等键 | `wallet/domain/transaction.go:24`、`reseller/domain/accounting.go:21`、`affiliate/domain/profile.go:25-26` |

**闭环判断：主链完整、事务与幂等做得扎实，不是「demo 级」。** 真实缺口集中在「运营可用性」而非「钱算错」。

### 1.2 支付 10 适配器真实可用性

全部 10 个适配器在 `internal/app/container/bootstrap.go:56-70` 注册，且都有真实的出站 HTTP 调用与验签，**没有空壳/桩实现**（全模块 grep `TODO|not implemented|stub|panic(` 在 gateway 下为 0）。但「代码可用」≠「配置即可用」，差异在凭据与回调形态：

| 适配器 | 创建支付 | 回调验签 | 生产可用性判断 |
|--------|----------|----------|----------------|
| Stripe | ✅ REST 直连 `api.stripe.com` | ✅ webhook 签名 | 需 `secret_key`+`webhook_secret`+`api_base_url`，缺一即 `ErrConfigInvalid`（`gateway/stripe/stripe.go:149-164`） |
| PayPal | ✅ REST | ✅ `VerifyWebhookSignature` 服务端二次校验（`gateway/paypal/paypal.go:344-378`） | ⚠️ **base_url 有静默 sandbox 兜底**，见下方「雷」 |
| 微信支付 | ✅ 官方 SDK `wechatpay-go` | ✅ 证书/公钥验签 + 非交易接口自检 `TestChannelSecurity` | 唯一提供「保存后安全测试」的渠道（`payment_service_provider.go:240-260`） |
| 支付宝 | ✅ 手写签名 REST（非官方 SDK） | ✅ `VerifyCallback` | 网关地址默认 `openapi.alipay.com`（`gateway/alipay/alipay.go:55`），可覆盖 |
| epay | ✅ 表单跳转 | ✅ 签名 | 聚合，需 `merchant_id`+`private_key`(v2) |
| epusdt / bepusdt / tokenpay / okpay / dujiaopay | ✅ REST | ✅ 各自签名/密钥 | 聚合/USDT 类，凭据齐全即可用 |

**「壳」的真正定义**：没有任何一个适配器是空的，但**没有一条「启动即自检」能证明某渠道真能收款**——除了微信支付的 `TestChannelSecurity`，其余渠道只有「保存时格式校验」，不做连通性/凭据有效性探测。

### 1.3 支付渠道安全清单落地状态（两颗「错价/收假钱」雷）

**结论：代码里没有启动自检能在漏配时拦下，只有保存渠道时的格式校验，且校验被 `Normalize()` 提前填默认值「绕过」。**

1. **PayPal 静默回落 sandbox（P0 雷）**
   - `gateway/paypal/paypal.go:562-567`：`Normalize()` 在 `BaseURL==""` 时直接填入 `https://api-m.sandbox.paypal.com`。
   - 适配器 `parseConfig` 先 `ParseConfig`（内部调 `Normalize`）再 `ValidateConfig`（`adapters/paypal/adapter.go:44-52`）。
   - `ValidateConfig` 里虽有 `base_url is required`（`paypal.go:140-141`），但此时 `Normalize` 已把空值填成 sandbox，**该必填校验永远不触发**。
   - 前端表单默认值也是 sandbox：`frontend/admin/src/views/admin/components/PaymentChannelModal.vue:84,356,496`。
   - 后果：运营不手改 base_url，线上就是**连沙箱收假钱**，且支付记录显示成功。无任何启动告警。
2. **OKPay 汇率漏配静默回落 1:1（P0 雷）**
   - `gateway/okpay/okpay.go:105-107`：`ExchangeRate==""` 时 `Normalize()` 填 `"1"`；`ParseExchangeRate` 空值也按 `"1"` 处理（`:334-337`）。
   - 创建支付**无条件** `ConvertAmountByRate(amount, cfg.ExchangeRate)`（`okpay.go:183`）。
   - 后果：站点币种 ≠ USDT/TRX 计价时，漏配汇率 = 按 1:1 收，**金额错价且静默**。
3. **启动自检缺失（P0）**：全仓 grep 无 startup self-check（`internal/app/`、`cmd/server/main.go` 只有弱密钥/弱管理员密码/admin_path 三项自检）。渠道只在管理端保存时校验，历史渠道或导入配置不受约束。

> 修复方向（不改代码，仅记录）：把「PayPal 必须显式 live base_url」「OKPay 必须显式 exchange_rate」做成**启动时遍历已启用渠道的硬校验**（`ListChannels` 后逐条 `ValidateChannel`，命中 sandbox/1:1 直接 `Fatalf`），并把 `Normalize` 的兜底改为「空则报错」而非「空则填默认」。

### 1.4 真实缺口对闭环的影响排序

| 排序 | 缺口 | 对闭环的实际影响 | 证据 |
|------|------|------------------|------|
| 1 | 前台商品列表无排序/价格区间/标签筛选 | **中**：SKU 上百后逛店只能靠分类+单关键词，转化受损；不影响下单正确性 | `catalog/product/transport/http/public_handler.go:109-113`（仅 `category_id`+`search`）；`store/gormstore/product_store.go:57,124` 固定 `sort_order DESC` |
| 2 | 买家无下单留言/备注字段 | **中**：人工交付商品需要买家补充信息，现只能靠 `manual_form_schema` 部分弥补，且该字段在 admin 侧才可配 | `order/domain/order.go` 无 memo 字段；`order/transport/http/admin_refund_handler.go:131` 只有退款 `remark` |
| 3 | admin 订单无导出 | **低**：支付有 `/payments/export`（`payment/transport/http/routes.go:45`），订单没有；运营对账/报税取数要手抄 | `order/transport/http/routes.go:10-12` 无 export 路由 |

三项都不阻断闭环，属「上线后第一个月就会被运营抱怨」的体验债。

---

## 二、安全

### 2.1 JWT 双 realm ✅

- admin / user 独立 secret：`internal/config/config.go` 的 `Config.JWT` / `Config.UserJWT` 字段，以及 `Load()` 里 `jwt.secret` / `jwt.expire_hours` / `user_jwt.secret` / `user_jwt.expire_hours` 的默认值。
- 中间件分别用 `adminauthapp.JWTClaims` 与 `userauthapp.UserJWTClaims` 解析，且校验 `AdminID==0`/`UserID==0` 与 `typ`（access vs `2fa_challenge`）：`app/httpserver/middleware/middleware.go:186-203`（admin）、`:346-360`（user）。
- **启动强制**：弱/重复/默认 secret 直接 `Fatalf`（`cmd/server/main.go:95-98`，`isWeakSecret` 要求 ≥32 字符且不含 change-me/your-secret-key）。
- 结论：双 realm 隔离成立，默认值上线即崩，不会带着默认密钥上线。

### 2.2 Casbin RBAC 覆盖 ✅（有边界）

- 227 条 `Object` 策略，6 预置角色（`internal/authz/bootstrap.go`），`keyMatch2` 匹配。
- 覆盖测试静态扫描 admin 路由并与策略比对：`app/httpserver/rbac_coverage_test.go:28-62`。
- 强制点：`middleware.AdminRBACMiddleware` → `authzService.EnforceAdmin`（`middleware/middleware.go:291`），enforce 失败即 500 拒绝（fail-closed）。
- 边界：`readonly_auditor` 明确禁用 `/admin/*` 通配（`bootstrap.go:18-21` 注释），新增 GET 不会自动泄露；但**新增 admin 路由若忘记加策略，只有超管能访问**（AGENTS.md 已列规则）。
- 结论：RBAC 机制健全，风险在「人忘同步」，已有测试兜底。

### 2.3 后端注入面 ✅ 基本干净

- 全仓未见用户可控的 `Raw`/`Exec` 拼接（唯一 `db.Exec(statement)` 在 `reseller/infrastructure/gormstore/store.go:46`，statement 为常量）。
- admin 订单排序做了白名单列 + 方向归一：`order/infrastructure/gormstore/order_store.go:499-516`（`allowedColumns` 白名单，非法回落 `id desc`）。
- 分页/时间范围统一走 `ginutil.ParsePagination` / `ParseQueryTimeRange`。
- 结论：无 SQL 注入面。

### 2.4 上传面 ✅ 设计到位（一处需注意）

- 扩展名+Content-Type 双白名单，SVG 默认关闭（`config.yml.example` 的 `upload` 段）。
- SVG 用 XML 解析器逐 token 检查脚本/事件/危险协议（`upload/application/service.go:235-260`），不是正则黑名单——正确做法。
- 静态服务对 `/uploads` 全量加 `CSP: sandbox; script-src 'none'` + `nosniff`，SVG 强制 `attachment`（`app/httpserver/router.go:254-262`），即使上传校验被绕过也不会在站点源下执行脚本。
- ⚠️ 注意：`scene == "telegram"` 时**跳过扩展名与类型白名单**（`upload/application/service.go:74,102`），仅靠 CSP 兜底。Telegram 场景上传的内容若被引用到 `<img>`，SVG/HTML 风险由 CSP 挡住，但建议上线前确认该 scene 的入口鉴权。

### 2.5 TOTP 2FA ✅ 可用，但**不强制**（P1）

- 用户与管理员各自 TOTP（`identity/adminauth/totp/application/service.go`、`identity/userauth/...`），登录第二步校验 `VerifyChallengeCode`（`adminauth/application/service.go:234`），`RequiresTOTP` 由 `TOTPEnabledAt != nil` 决定（`:147-153`）。
- **缺口**：无「强制管理员开启 2FA」策略（全仓 grep `enforce.*2fa` 为空）。后台是资金/卡密入口，建议上线前至少对超管强制。

### 2.6 前台/后台 SPA 的 XSS 面 ✅ 绝大多数已净化（1 处裸 v-html）

- 净化工具统一 `DOMPurify`：商品/文章详情、法律条款、订单交付说明、公告、发布说明均走 `processHtmlForDisplay` 或显式 `DOMPurify.sanitize`（`frontend/user/src/utils/content.ts:8-17`、`composables/useOrderDisplayHelpers.ts:95-112`、`admin/src/utils/releaseNotes.ts:34-47`、`reseller/ResellerSiteConfigPanel.vue:536`）。
- 例外：`frontend/admin/src/views/admin/TelegramBotBroadcastDetail.vue:149` 直接 `v-html="broadcast.message_html"`，后端存原文（`telegram/broadcast/application/service.go:140-168`）。仅管理员可见、且内容由管理员录入，风险低，但属唯一未净化入口——建议补 `DOMPurify`（P1）。
- 上传图片 URL 走 `getImageUrl`，同源。
- 结论：XSS 面整体收敛，剩 1 处管理员自录内容的裸 `v-html`。

### 2.7 上游漂移风险：两颗雷的彻底拆除方案（P0）

**雷 A：自更新一键覆盖 fork。**
- 版本检查写死上游仓库：`internal/version/release.go:16-18`（`repoOwner/repoName = dujiao-next`），`CheckLatestRelease` 打 `api.github.com`（`:108`）。
- 一键升级只从 GitHub 上游 release 下载并按 `allowedDownloadHosts` 校验（`selfupdate/updater.go:56-60`），`Manager.Start` 走 `version.FetchLatestRelease`（`selfupdate/manager.go:77`）。
- 门禁：容器内/非 Linux+macOS/非 release 构建均 `CanUpdate=false`（`selfupdate/capability.go:87-128`）；但**release 构建的裸机部署默认可升级**。
- 彻底拆除：① 后端删/禁用 `/api/v1/admin/system/update/{start,rollback}`、`/system/restart`、`/system/version/check` 路由（`internal/platform/http/system/routes.go:7-12`）；② 同步删 `internal/authz/bootstrap.go:271-277` 对应策略；③ 前端移除 `SystemUpdateDialog` 引用（`admin/src/layouts/AdminLayout.vue:57,1012`）；④ 若保留「版本检查」，把 `repoOwner/repoName` 改成自有仓库或直接返回「未知」。

**雷 B：ads 网关外联。**
- release 构建写死 `https://ads-gateway.dujiao-next.com`（`adproxy/infrastructure/adgateway/url_release.go:5`），debug 构建是 `url_local.go`（localhost）。
- 客户端真实外呼：`RenderSlot` GET、`ReportImpression` POST（`adgateway/client.go:29,53,94`），由 admin Dashboard 三个广告位触发（`admin/src/views/Dashboard.vue:429,552,695`），每次进后台都打上游。
- 彻底拆除：① 下线 `adproxy` 模块装配（`app/container/services_application.go:50`、`routes_admin.go:107`）；② 移除 `DashboardAd` 三处引用；③ 删 `authz/bootstrap.go:29-31` 的 `/admin/ads/*` 策略。注意 AGENTS.md 规则：删 admin 路由必须同步 RBAC，否则覆盖测试失败。

> 两雷拆除顺序：先删路由+R策略+前端引用，跑 `go test ./...`（RBAC 覆盖测试会立刻暴露漏删），再删模块装配。

---

## 三、性能

### 3.1 Redis 是硬依赖，且**降级策略不完整**（P0/P1）

- 队列客户端：`queue.NewClient` 在 `cfg.Queue.Enabled=false` 时返回 `enabled:false`（`internal/queue/client.go:26-31`）；容器装配失败只 `Errorw` 不退出（`app/container/bootstrap.go:33-41`）。
- 但**下单直接依赖队列**：`order_service.go:430-435` 队列不可用即 `ErrQueueUnavailable`；支付回调后自动交付/邮件也靠队列（`payment_service_callback_dispatch.go:41-96`）；钱包充值同理（`payment_service_recharge.go:194-207`）。
- Redis 还承担：限流（`middleware/rate_limit.go:156-196`，Redis 失败自动回落本地内存计数——**降级是安全的**）、公共配置缓存 60s（`settings/transport/http/public/handler.go:144,243`，miss 回落 DB——**安全**）、dashboard 缓存 45s（`dashboard/application/service.go:17,57`）、admin 鉴权状态缓存（`middleware/middleware.go:208`）、Google 登录态 `GETDEL`（`identity/userauth/infrastructure/cachestore/google_redirect.go:34-45`，**要求 Redis 7，fail-closed**）。
- 结论：**Redis 不能省**。队列/登录态是硬依赖；限流/配置缓存有优雅降级。生产必须给 Redis 做持久化+主从/哨兵，单机版至少 `appendonly yes` + 独立 db（队列 db1、缓存 db0，`config.yml.example` 的 `redis` / `queue` 段）。

### 3.2 PostgreSQL 化：默认池配置会**误伤 PG**（P0 配置陷阱）

- item 571 之前（2026-12-24 之前的状态）：`Load()` 给 `database.pool.max_open_conns` 的全局默认是 1（`internal/config/config.go` 的 `Load()`，`config.yml.example` 的 `database.pool.max_open_conns`），`applyDBPool` 对 SQLite/PG **一视同仁**（`internal/platform/database/gormdb/db.go` 的 `applyDBPool()`）。
  —— item 571 已改成按 driver 校正（`internal/config.ResolvePoolConfig`），这段描述是当时的现状。
- 即：切到 PostgreSQL 但忘改 pool，PG 也只有 1 条连接，白切。**必须**在切库时同时把 `max_open_conns` 调到 ≥20、`max_idle_conns` ≥5。
  - ✅ 已由 item 571 修正（2026-12-24）：连接池默认改为**按驱动取值**——SQLite 固定 1/1，
    PostgreSQL 在 `max_open_conns` / `max_idle_conns` 未显式配置（<= 1）时自动取 25/10；
    `config.yml.example` 保持 sqlite 的 1（只加注释说明两个 driver 的推荐值不同），
    `docs/部署-生产.md` 同步改成「新版起 driver=postgres 且 pool 未显式配置时自动取 25/10」。
    本条下面的「必须手动调到 ≥20」不再是硬要求，除非要偏离 25/10 这个默认。
- PG 驱动已就绪（`internal/platform/database/gormdb/db.go` 的 `InitDB()` 里 postgres 分支），迁移全按双库写（底稿 §3.2 已确认），切换无代码成本，纯配置+数据迁移。
- 建议：上线即上 PG（订单/流水并发写是核心路径，SQLite 单连接是吞吐天花板），或至少在压测前切。

### 3.3 asynq 队列热点

- 18 类任务全走单一 `default` 队列（`queue/client.go:64,81,95...` 全部 `asynq.Queue(c.defaultQueue)`），`config.yml.example` 的 `queue` 段配了 `default:10 / critical:5` 但**代码从不投 `critical`**（grep `critical` 在 `internal/queue` 为空）。
- 并发默认 10（`queue/client.go:253`）。超时取消、自动交付、通知、采购轮询、对账全部挤一条队列，大促时「支付成功→自动交付」可能排在批量邮件后面。
- 建议（P1）：把 `TaskOrderAutoFulfill`/`TaskOrderTimeoutCancel`/`TaskProcurementSubmit` 投到 `critical` 队列并给更高权重；邮件/群发留 `default`。改动集中在 `queue/client.go` 各 `Enqueue*` 的 `asynq.Queue(...)` 参数。

### 3.4 备份与恢复演练前置（P0 运维）

- **应用内无备份功能**（grep `backup` 在 `internal/modules` 为空）；一键安装脚本曾只在**卸载前**备份（`scripts/dujiao-next-manager.sh:1800-1830`），没有日常备份/恢复命令——该脚本已随 upstream 安装器链路于 #138（`a7aa5c84`）删除，仓库内不再存在「卸载前备份」这条路径。
- 日常备份/恢复已有正式链路承接：`docs/备份恢复手册.md`（§1.1 每日 cron 的 db 快照 + uploads 打包两条链、§2 校验、§3 恢复步骤、§4 验收标准），本节「建议①」已落地。
- 单机自营需要备份的资产：`db/`（SQLite 或 PG dump）、`uploads/`（本地磁盘，非对象存储）、`logs/`、`config.yml`。Docker 只 `mkdir -p /app/{db,uploads,logs}`（`Dockerfile:65`）但**未声明 VOLUME，也未以非 root 运行**（`Dockerfile:60` `FROM alpine:latest` 后无 `USER`）。
- 建议：① 上线前写 `backup.sh`（SQLite 用 `.backup` 在线备份 / PG 用 `pg_dump`，打包 `uploads/`）+ 恢复脚本，**至少演练一次「空机恢复」**；② Docker 加非 root 用户、`HEALTHCHECK` 打 `/health`、基础镜像钉版本（`alpine:latest` → `alpine:3.x`）。

### 3.5 其它性能观察

- 订单详情 `Preload` 了 Items/Children/Children.Items（`order_store.go:46-50`），列表页 admin 额外批量查用户（`AdminListOrders`，`internal/modules/order/transport/http/admin_handler.go`，已做 `ListByIDs` 批查，无 N+1）。
- 健康检查 `/health` 仅返回静态 ok（`app/httpserver/router.go:280-282`），**不探 DB/Redis**——负载均衡健康检查会误判「进程活着但依赖挂了」。建议加依赖探测（P1）。
- 无 Prometheus/metrics/pprof（go.mod 无相关依赖），可观测性靠日志（lumberjack 轮转 `internal/config/config.go` 的 `Load()` 里 `log.filename` / `log.max_size_mb` / `log.max_backups` / `log.max_age_days`）。单机版可接受，扩容前需补。

---

## 四、交互

### 4.1 两套 SPA 页面成熟度

- **前台 user**：43 条路由、`views/` 17 页 + `templates/vault/` 21 文件（两套模板，vault 缺页回落 classic，`templates/registry.ts:6-14`）。核心购物链（Home/ProductDetail/Cart/Checkout/Payment/OrderDetail/GuestOrderDetail）齐全。
- **后台 admin**：69 条路由、`views/admin/` 61 个业务页，覆盖商品/卡密/订单/支付/渠道/用户/钱包/营销/设置/对账/Telegram 全量。页面成熟度高，不是骨架。
- 均无「TODO/待实现/coming soon」占位页（grep 无命中）。

### 4.2 视觉定制（238 文件 mxai.site 体系）与「暗黑+质感」方向落差清单

现状：视觉体系已在 `c2ba7974` 入库（238 文件，+8545/−6357），token 落在 `frontend/user/src/style.css`（`--ui-*`，`.dark` 块 `:178+`）与 `frontend/admin/src/style.css`（HSL `:root`/`.dark`）。**注意：本 worktree 基线 `0183d88c` 早于该提交，代码里看不到 mx-\* 类，评估以 `c2ba7974` 为准。**

落差清单：

| # | 落差 | 证据 | 建议 |
|---|------|------|------|
| V1 | **前台默认浅色**：`--ui-bg-page: #f2f2ef`（light 为默认），暗黑需用户手动切；而视觉方向是「整体暗黑基调」 | `c2ba7974:frontend/user/src/style.css:93`（light）vs `:178`（`.dark`）；`utils/theme.ts:15` 取系统偏好 | 前台默认改 dark 或强制 dark-first（P1） |
| V2 | **admin 默认跟随系统**，非强制暗黑 | `admin/src/layouts/AdminLayout.vue:713-719` | admin 强制 dark（后台本就该暗） |
| V3 | **token 漂移未并轨**：设计基准要求「同一角色两端同值」，但 admin 发丝边 `0.09` / 前台 `0.08`，焦点环 admin `0.12` / 前台 `0.18` | 设计基准 §1 表格；`admin/src/style.css` `--border/--input` vs `user/src/style.css` `--ui-border-strong` | 统一到 0.08 / 0.16（P2） |
| V4 | **对比度不达标（浅色主题）**：`--ui-accent: #00916c` 文字压 `#f2f2ef` 仅 **3.55:1**（<4.5 正文标准）；浅色 `--ui-danger #d33b32` 4.22:1、`--ui-warning #a86c00` 3.89:1 也偏低 | 本次实算：见下方数据 | 浅色主题 accent/警告文字加深，或干脆 dark-first 规避（P1） |
| V5 | **字体外链 Google Fonts**（Space Grotesk/JetBrains Mono），中国大陆不可达会导致字体回退、首屏 FOIT | `c2ba7974:frontend/user/index.html:9-13`、`admin/index.html:9-13` | 自托管 woff2 或去掉外链（P1，直接影响国内用户观感） |
| V6 | 前台 173 个 vue 中 99 个用了 mx-\*，后台 81 个 view 全部用了；但仍有约 74 个前台组件未染体系 | `c2ba7974` grep 统计 | 按设计基准 §4 分批补齐（P2） |
| V7 | 动效缺「减少动效」全局兜底：仅 vault 模板有 `prefers-reduced-motion` | `user/src/templates/vault/styles/vault.css:194` | 全局加 `@media (prefers-reduced-motion: reduce)`（P2） |

对比度实测（WCAG，正文需 ≥4.5:1）：

```
user 浅色 muted #6b6b73 / #f2f2ef       = 4.71:1  ✅（勉强）
user 浅色 accent #00916c / #f2f2ef      = 3.55:1  ❌
user 浅色 danger #d33b32 / #f2f2ef      = 4.22:1  ❌
user 浅色 warning #a86c00 / #f2f2ef     = 3.89:1  ❌
user 暗色 accent #00ffc2 / #030303      = 15.80:1 ✅
user 暗色 muted #888888 / #030303       = 5.82:1  ✅
admin 暗色 muted 53% / 1.2%             = 5.74:1  ✅
暗色主色按钮 on-accent #001f19 / #00ffc2 = 13.29:1 ✅
```

> 结论：**暗色方向对比度优秀，浅色主题反而多处不达标**——进一步支持「前台也改 dark-first」。

### 4.3 触屏与桌面可访问性

- 触屏目标：前台已有 44px 最小点击区（`CategorySidebar.vue:4,39`、`MobileBottomNav.vue:8`、`ProductQuickBuy.vue:290` 等 `min-h-[44px]`）；**后台按钮 `h-9`(36px)/`h-8`(32px)/`icon h-9 w-9`**（`admin/src/components/ui/button/index.ts:22-26`）低于 44px，后台在触屏设备上偏小（后台以桌面为主，可接受但记录）。
- 响应式：前台移动端抽屉+底部导航齐全；后台有 `md:` 侧栏折叠 + 移动抽屉（`AdminLayout.vue:762,952-965`），表格普遍 `overflow-x-auto`（69 处）。
- 可访问性：前台 55 处 `aria-label`、44 个文件有 `aria-*`/`role`；**后台仅 3 处 `aria-label`、14 个文件**——后台 a11y 明显薄弱。
- 弹窗焦点：前台 `AnnouncementModal` 有 Escape + 首焦点（`AnnouncementModal.vue:82-96`）；未见系统性 focus-trap 组件（grep `FocusTrap|focus-trap` 为空），reka-ui 组件自带部分。
- `html lang`：前台初始 `lang="en"`（`index.html:2`），运行时由 i18n 改（`stores/app.ts:38`）——首屏 SEO/读屏会短暂读到 en，建议默认 `zh-CN`。
- 结论：**前台触屏成熟，后台触屏/a11y 是短板**；整体无障碍未纳入验收（无 axe/CI 检查）。

---

## 五、上线前必须堵的清单（P0）

按「不堵就一定出事」排序：

| # | 事项 | 为什么必须 | 落点 | 估时 |
|---|------|-----------|------|------|
| B1 | **拆除自更新（雷 A）** | release 裸机部署一键升级会用上游二进制覆盖整个 fork，二开全没、且不可逆 | 删 `internal/platform/http/system/routes.go:7-12` + `authz/bootstrap.go:271-277` + 前端 `SystemUpdateDialog` 引用 | 1 人日 |
| B2 | **拆除 ads 网关外联（雷 B）** | 每次进后台都外呼上游，品牌泄露 + 无谓供应链面 | 下线 `adproxy` 装配 `services_application.go:50`/`routes_admin.go:107` + `DashboardAd` 三处 + `authz` `/admin/ads/*` | 0.5 人日 |
| B3 | **支付渠道启动自检 + 堵静默兜底** | PayPal 漏配=收假钱、OKPay 漏配=1:1 错价，两者都**静默** | 改 `paypal.go:565-567`、`okpay.go:105-107` 的 Normalize 为「空则报错」；启动遍历已启用渠道做 `ValidateChannel`，命中 sandbox/1:1 `Fatalf` | 1.5 人日 |
| B4 | **Redis 生产化** | 队列是下单硬依赖；限流/登录态也依赖 | 独立实例 + AOF + 主从/哨兵；`config.yml` 配 `queue.db=1`/`redis.db=0` | 0.5 人日（运维） |
| B5 | **PostgreSQL 化 + 修 pool 默认** | SQLite 单连接是吞吐天花板；且默认 `max_open_conns:1` 会误伤 PG（pool 默认已由 item 571 改为按驱动取值，PG 默认 25/10） | 切 driver + 迁移数据 +（如需偏离默认再显式填 `max_open_conns`） | 1–2 人日 |
| B6 | **前台商品筛选/排序** | 上线即被运营抱怨「没法逛店」，直接影响转化 | `public_handler.go` 加 sort/price_min/price_max/tag 参数 + `product_store.go` 白名单排序 + 前端筛选 UI | 2 人日 |
| B7 | **备份+恢复演练** | 单机自营，无备份=一次误删全没；无恢复演练=备份不可信 | 写 `backup.sh`/`restore.sh`（DB+uploads），空机演练一次 | 1 人日 |
| B8 | **强制超管 2FA** | 后台是卡密+资金入口，现无强制策略 | 加 `require_admin_2fa` 设置 + 登录/中间件拦截 | 1 人日 |

**P0 合计约 8.5–10 人日**（不含 B5 数据迁移的停机窗口）。

P1（上线后首月）：admin 订单导出 CSV（1d）、买家留言字段（1.5d）、`TelegramBotBroadcastDetail` 补 DOMPurify（0.25d）、队列 critical 分流（1d）、`/health` 探依赖（0.5d）、字体自托管（0.5d）、浅色对比度修正或 dark-first（1d）、admin a11y 基线（2d）。

---

## 六、长期改造排序（按季度，含负责人/估时/依赖）

> 负责人栏用角色代称（后端/前端/运维），由主人指派具体人。

### Q1（上线窗口，与 P0 重叠）

| 事项 | 负责 | 估时 | 依赖 |
|------|------|------|------|
| B1/B2 两雷拆除 | 后端+前端 | 1.5d | RBAC 覆盖测试通过 |
| B3 支付自检 | 后端 | 1.5d | 选定首批 1–3 个 live 渠道 |
| B4/B5 Redis+PG | 运维+后端 | 2–3d | 压测环境 |
| B6 前台筛选 | 前端+后端 | 2d | 无 |
| B7 备份演练 | 运维 | 1d | PG 就绪 |
| B8 超管 2FA | 后端 | 1d | 无 |

### Q2（体验与运营效率）

| 事项 | 负责 | 估时 | 依赖 |
|------|------|------|------|
| admin 订单导出 CSV | 后端 | 1d | 无 |
| 买家下单留言字段（domain+transport+前端） | 后端+前端 | 1.5d | 无 |
| 队列 critical 分流 | 后端 | 1d | B4 |
| 字体自托管 + 浅色对比度/dark-first | 前端 | 1.5d | 视觉基准 |
| `/health` 依赖探测 + 基础 metrics | 后端+运维 | 1.5d | 无 |
| admin a11y 基线（aria/焦点/触屏目标） | 前端 | 2d | 无 |

### Q3（架构与安全纵深）

| 事项 | 负责 | 估时 | 依赖 |
|------|------|------|------|
| 上游安全修复合并机制（加 upstream remote，双周 merge） | 后端 | 每次 0.25d | 两雷已拆，避免被覆盖 |
| 支付渠道「连通性+凭据有效性」探测（超越格式校验） | 后端 | 3d | B3 |
| 对象存储/共享 uploads（为多实例做准备） | 后端+运维 | 3d | B5 |
| 可观测性（结构化指标+告警：队列积压/支付失败率/交付延迟） | 后端+运维 | 3d | metrics 基线 |
| 品牌默认值清理（上游联系方式/TOTP issuer） | 后端+前端 | 0.5d | 无 |

### Q4（规模化，按需）

| 事项 | 负责 | 估时 | 依赖 |
|------|------|------|------|
| 多实例横向扩展（共享 PG/Redis/uploads） | 后端+运维 | 5d | Q3 对象存储 |
| 前台商品评价/评分（若业务需要） | 前端+后端 | 5d | 无 |
| 短信/手机号登录（若目标用户需要） | 后端 | 3–5d | 新 SMS 模块 |

---

## 附：本次走查覆盖与已知局限

- 覆盖：下单/支付/回调/交付/退款主链、10 适配器注册与验签、Redis 全部用途、队列任务与调度、JWT/Casbin/上传/XSS 面、备份与 Docker、两套 SPA 路由与视觉 token、对比度实算。
- 局限：① 未运行 `go test`/前端 build（第一阶段只读，且本机无 Go 工具链、worktree 无视觉体系提交）；② 视觉评估基于 `c2ba7974`（main 已入库），本 worktree 基线 `0183d88c` 不含 mx-\* 类；③ 未做真实支付沙箱联调，适配器「可用性」为代码级判断；④ 对比度为静态 token 计算，未含组件级叠层（如半透明遮罩上的文字）。

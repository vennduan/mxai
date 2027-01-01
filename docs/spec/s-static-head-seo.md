# §S-STATICHEAD 纯 CSR 首页原始 HTML 的静态 title / description（canonical 不静态注入）

背景（item 1169，来源 item 1166 G2）：`frontend/user` 前台是纯 CSR SPA，`index.html` 的
`<title></title>` 为空且 head 无 `meta description`，curl 抓取到的原始 HTML 标题为空，审核工具看到空标题。

## 行为规格

### S1 静态 title + description 与运行时默认口径同源

- 构建期由 `frontend/user/vite.config.ts` 的 `staticHeadPlugin` 在 `transformIndexHtml` 阶段调用
  `frontend/user/build/staticHead.ts`：读取默认语言包 `src/i18n/locales/zh-CN.json`，
  - `title` ← `common.siteName`（与 `main.ts` 控制台横幅、`resolveSiteName` 兜底同一键）
  - `meta name="description"` ← `footer.description`（页脚品牌描述，站内已有的站点级默认描述）
- `frontend/user/index.html` 不写死任何文案字面量（保持空 `<title></title>`）；构建产出的
  `dist/index.html` 含非空 `<title>` 与非空 `<meta name="description" content="..." />`，不跑 JS 即可被抓取。
- 防漂移：`renderStaticHead` 遇到模板已有非空 `<title>` 直接抛错（拒绝第二套文案）；文案改
  locale JSON 即同步变更，构建自动跟上。
- 不改变 SPA 挂载（`<div id="app">`）与脚本注入方式（`<script type="module" data-cfasync="false" src="/src/main.ts">`）。

### S2 canonical 处置 = 方案 B：不静态注入

- `index.html` 与 `dist/index.html` 均不写 `rel="canonical"`：SPA 多路由共用同一份 `index.html`，
  静态 canonical 会把商品/文章等子路由都指向首页而误伤。
- canonical 继续由运行时 `usePageSeo`（`src/composables/usePageSeo.ts`）按当前 `location.pathname` /
  `canonicalPath` 写单个 `<link rel="canonical">`（现状不变）。
- 防回退：`renderStaticHead` 遇到模板带 `rel="canonical"` 直接抛错。

## 判据

### J1：构建期注入同源 + canonical 决策守卫

命令：
```sh
cd frontend/user && node --experimental-strip-types --test tests/staticHeadSeo.test.ts
```
期望输出：退出码 0；`fail 0`；用例名出现
`§S-STATICHEAD J1 构建期从 zh-CN locale 同源注入静态 title 与 description`、
`§S-STATICHEAD J1 不静态注入 canonical（防误伤子路由）`、
`§S-STATICHEAD J1 已有非空 title 时拒绝注入（防第二套文案漂移）`、
`§S-STATICHEAD J1 注入值做 HTML 转义且三语默认值非空`、
`§S-STATICHEAD J1 vite.config.ts 接入静态 head 插件（同源 zh-CN）`。
失败判据：任一用例红，或 `vite.config.ts` 不再注册 `staticHeadPlugin()`。

### J2：构建产物 `dist/index.html` 原始 HTML 三样检查

命令（`scripts/spec-check.sh` 的 `S-STATICHEAD.J2`：有 `dist/index.html` 直接检，缺产物且 pnpm +
`node_modules` 可用则先 `pnpm run build`，否则 SKIP）：
```sh
cd frontend/user && pnpm run build
grep -oE '<title>[^<]*</title>|<meta[^>]*name="description"[^>]*>|rel="canonical"' dist/index.html
```
期望输出：`<title>` 内容非空；`meta name="description"` 的 `content` 非空；
`rel="canonical"` 出现 0 次（canonical 方案 B）。
失败判据：title 为空、description 缺失/为空、或产物出现 `rel="canonical"`。

运行时（本地实例可选）：`curl -s http://127.0.0.1:8080/`（生产单二进制）或 vite preview 原始 HTML
含上述 title/description，浏览器跑 JS 后 title / canonical 仍由 `usePageSeo` 按路由接管。

## 明确不做

- 不做 SSR / 预渲染整站：架构级改动，单独立项；本节只补原始 HTML 的静态兜底。
- 不改前端路由、不改产品页文案、不改 i18n 现有键的语义。
- 不改协议头名 `MxAI-*`、localStorage key、`go.mod` 模块路径（协议面，非品牌残留）。
- 不新增依赖（构建期仅用 node 内置 `node:fs` 读 locale JSON）。

## S3（item 1174）：运行时分发 index.html 时注入站点品牌

背景：#176 的静态 head 是中性兜底（`common.siteName = "Online Store"`、泛化 `footer.description`），
而站点真实品牌由后台配置 `brand.site_name` / `brand.site_description` 提供，不跑 JS 的抓取方看不到。
本小节把原始 HTML 的 `<title>` 与 `<meta name="description">` 对齐站点配置。

- 位置：`internal/web/handler.go` 的 `RegisterUser` 在每次分发 user SPA `index.html` 时调用
  `internal/web/static_head.go` 的 `renderStaticHead`，把 `<title>` 与 description meta 替换为
  `web.SiteHeadBrandProvider` 提供的 `SiteHeadBrand`（生产装配见 `internal/app/httpserver/router.go`，
  适配器 `internal/bootstrap/sitehead` 调 `settingsapp.Service.GetSiteBrand()`）。
- 取值口径：
  - `title` ← `brand.site_name`
  - `description` ← `brand.site_description` 的 `zh-CN`（其次 `zh-TW`、`en-US`，最后任意非空语言）
- 缺省回落：provider 未配置 / 返回错误 / 两个字段都为空 → 原样返回 #176 构建期静态兜底，
  不 500、不产生空标题。
- 转义：注入值经 Go `html.EscapeString`（`<`、`>`、`&`、`'`、`"`），且用字面量拼接替换（不做 `$` 展开）。
- 缓存语义：`internal/bootstrap/sitehead` 进程内 TTL 缓存 60s（与公开配置缓存 TTL 对齐），
  避免每个 index 请求打库；后台改品牌设置后最迟 60s 生效；读取错误不缓存。
- 边界：只动 user SPA 的 index 分发；admin SPA、API、`Cache-Control: no-cache` 与
  `Content-Type: text/html; charset=utf-8` 语义不变；不改 `frontend/user` locale 值与 #176 兜底逻辑。

### J3：分发层品牌注入用例

命令（`scripts/spec-check.sh` 的 `S-STATICHEAD.J3`）：
```sh
go test -count=1 -v -run '^TestStaticHead_' ./internal/web/
go test -count=1 -v -run '^TestReader_' ./internal/bootstrap/sitehead/
```
期望输出：退出码 0；用例名出现
`TestStaticHead_ProductionBrand`（生产值 title=AISubs / description 原文）、
`TestStaticHead_FollowsBrandSettingsChange`（改配置后注入值跟着变）、
`TestStaticHead_FallsBackToStaticDefaults`（缺省回落静态兜底）、
`TestStaticHead_EscapesHTML`（HTML 转义）、
`TestStaticHead_DescriptionLocaleSelection`（语言选择）、
`TestReader_CachesUntilTTL`（TTL 缓存）、`TestReader_DoesNotCacheErrors`、
`TestReader_NilSettingsReturnsEmpty`、`TestReader_EmptySettingFallback`。
失败判据：任一用例红，或 `router.go` 不再以 `web.WithSiteHeadBrand` 注册 user SPA。

# §S-BRANDCONTACT 首页 hero 品牌兜底 + 主站 contact email / support_url

背景（item 1167）：报审核见性两个缺口。

- G1：首页无 banner 时 hero 标题直接取 `home.hero.title`，三语兜底串是旧品牌 `MxAI`，
  生产 `config.brand.site_name = "AISubs"` 也不生效，首页 `<h1>` 实测渲染成 `MxAI`。
- G4：主站站点设置 `contact` 只有 telegram / whatsapp 两键；前台 `Footer.vue` 已有
  `v-if="config?.contact?.email"` 与 `v-if="config?.contact?.support_url"` 两个入口，
  但 public config 永远不输出这两键，入口永远不渲染。分销站路径
  （`internal/modules/reseller/application/site_config.go`）已按四键输出，主站缺同一份口径。

## 行为规格

### B1 首页 hero 标题品牌兜底

- 无 banner（或 banner 未填标题）时，hero 标题（`useBannerCarousel.ts` 的 `heroTitle`）取站点品牌
  `resolveSiteName(config.brand.site_name, t('home.hero.title'))`；配了品牌（现网 `AISubs`）就显示品牌，
  未配才回落到中性 i18n 兜底串。
- 三语（zh-CN / zh-TW / en-US）的 `common.siteName` 与 `home.hero.title` 兜底值一致、非空，
  且不再包含旧品牌串 `MxAI`。`main.ts` console 横幅跟随 `common.siteName` 变化。
- 协议面不属本节：`MxAI-Channel-*` / `MxAI-Api-Key` 头名、localStorage key
  `mxai:chunk-reload-count`、Go 模块路径均不改。

### B2 主站 contact 增加 email / support_url

- `internal/modules/settings/application/site_normalize.go`：
  - `normalizeSiteContact` 归一化 `telegram` / `whatsapp` / `email` / `support_url` 四键，trim 空白，
    `email` 去掉 `mailto:` 前缀；**空串不进入归一化结果**（与分销站公开配置「只输出非空白值」口径一致）。
  - `validateSiteSetting` 校验：`email` 非空时须为合法邮箱（`net/mail` 解析且地址与输入一致），
    失败返回 `SettingFieldError{Field:"contact_email"}`；`support_url` 非空时只允许带 host 的
    `http://` / `https://` 完整链接，失败返回 `SettingFieldError{Field:"contact_support_url"}`。
  - 后台通用设置 handler 将上述两个字段错误分别映射到三语登记的
    `error.reseller_support_email_invalid` / `error.contact_support_url_invalid`。
- public config 的 `contact` 来源：`settingsapp.Service.GetConfig` 把已归一化存储的 `site_config` 顶层键
  整体覆盖默认值，因此主站配置了 `site_config.contact` 后 `contact` 即归一化结果（无空串键）；
  未配置 `site_config` 时仍走既有空兜底（`defaultPublicConfig`，不改）。
- 后台 `frontend/admin/src/views/admin/Settings.vue`「联系方式」区新增 `email`、`support_url` 两个 Input，
  载入时四个字段显式赋值（缺键回落空串），保存随 `contact` 一并提交；后台三语 label 登记在
  `frontend/admin/src/i18n/index.ts` 的 `admin.settings.contact.*`。
- 前台 `Footer.vue` 既有 `v-if="config?.contact?.email"`（`mailto:`）与
  `v-if="config?.contact?.support_url"` 不改，配置后自动渲染。

## 判据

### J1：三语 locale 不再残留旧品牌 `MxAI`

命令：
```sh
grep -c MxAI frontend/user/src/i18n/locales/*.json
```
期望输出：三行均为 `0`（`grep -c` 无匹配时退出码 1，属正常）。
失败判据：任一行 > 0。

### J2：无 banner 时 hero 标题解析为站点品牌

命令：
```sh
cd frontend/user && node --experimental-strip-types --test tests/brandContact.test.ts
```
期望输出：退出码 0；`fail 0`；用例名出现
`§S-BRANDCONTACT J1 三语 locale 的 common.siteName 与 home.hero.title 不再含旧品牌 MxAI`、
`§S-BRANDCONTACT J2 hero 标题在无 banner / 无标题时走站点品牌解析`、
`§S-BRANDCONTACT J2 Footer 既有 email / support_url 入口仍在`。
失败判据：任一用例红，或 `useBannerCarousel.ts` 的 `heroTitle` 不再走 `resolveSiteName(brand.site_name, ...)`。

运行时（本地实例，可选）：站点配置 `brand.site_name = "AISubs"` 且无 home_hero banner 时，
首页 `<h1>` 文本 == `AISubs`；未配置品牌时为中性兜底串而非 `MxAI`。

### J3：主站 contact email / support_url 归一化与校验

命令：
```sh
go test ./internal/modules/settings/... -run 'TestUpdateSiteSettingContactEmailAndSupportURL|TestUpdateSiteSettingValidatesContactLinks' -v
```
期望输出：退出码 0；出现 `--- PASS: TestUpdateSiteSettingContactEmailAndSupportURL` 与
`--- PASS: TestUpdateSiteSettingValidatesContactLinks`。
覆盖：合法 email（含 `mailto:` 前缀）与 `https://` support_url 被 trim 后保留；空串 / 空白字段不进入
归一化结果（空串不输出）；非法 email 被拒（`contact_email`）；`ftp://`、`javascript:`、无 scheme、
无 host 的 support_url 被拒（`contact_support_url`）；`http://` 与 `https://` 合法通过。
失败判据：任一用例红，或非法值被写入仓库。

### J4：后台 Settings.vue 新增两输入框且三语 label 齐全

命令：
```sh
cd frontend/admin && pnpm exec vitest run src/views/admin/SettingsContactFields.test.ts
```
期望输出：退出码 0；`Test Files 1 passed`；2 条用例全 `✓`。
失败判据：任一用例红，或三语 `admin.settings.contact.{email,emailPlaceholder,supportUrl,supportUrlPlaceholder}`
任一缺失 / 为空。

## 明确不做

- 不改生产数据（站点配置写 `contact.email` 等另立 item），不部署。
- 不改分销站路径（已四键），不改协议头名 / localStorage key / Go 模块路径。
- 不做 SSR / 预渲染整站；静态 title/description 兜底见 [§S-STATICHEAD](./s-static-head-seo.md)；
  不改 `frontend/user/tests/siteNameFallback.test.ts` 既有断言语义。

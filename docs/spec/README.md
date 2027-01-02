# 行为规格（docs/spec）

> 每个可验收的行为写成「**判据 = 命令 + 期望输出 + 失败判据**」，不写「应该 / 建议」。
> 判据必须能被一条命令复现并机器判定；PR 正文逐条引用节号（如「满足 §S-D9」）并贴实测输出。
> 改行为 = 改本目录对应节 + 让判据仍可通过（或按新判据红 → 修代码）。

索引（节号稳定；每节自带「判据 = 命令 + 期望输出 + 失败判据」）：

| 节号 | 主题 | 判据命令 |
| --- | --- | --- |
| [§S-D9](./s-d9-forgot-backlogin.md) | 找回密码页「返回登录」入口唯一 | `frontend/user/tests/forgotBackLoginDuplicate.test.ts` |
| [§S-SRCSET](./s-srcset-no-table.md) | 商品图 srcset 只消费显式档位表，无表不推导 | `frontend/user/tests/imageVariants.test.ts` + `go test ./internal/shared/imagevariant/ -run TestFrontendRequestsOnlyCatalogWidths` |
| [§S-MANUALFORM](./s-manual-form-guide.md) | 后台人工交付表单有引导（说明 / 一键示例 / 人话校验） | `frontend/admin/src/utils/manualFormSchema.test.ts` + `manualFormGuideWiring.test.ts` |
| [§S-LEGAL](./s-legal-entries.md) | 法律页 / 公告 / 博客入口层无死链、无空入口（入口清单 + 核对表） | `frontend/user/tests/legalEntryLinks.test.ts` |
| [§S-ERRMSG](./s-error-message-i18n.md) | 后端返回给用户的错误文案必须三语登记，禁止把裸 i18n 键回给用户 | `go test ./internal/architecture/ -run TestUserVisibleErrorKeys` |
| [§S-ADMINVALIDATE](./s-admin-validate-i18n.md) | 后台表单校验提示跟随界面语言；`validateField` 通过返回 true | `cd frontend/admin && pnpm exec vitest run src/composables/useFormValidation.test.ts` |
| [§S-ADMIN404](./s-admin-404.md) | 后台未匹配路由显示 404 页，不空白 | `grep -c "path: ':pathMatch(.*)*'" frontend/admin/src/router/index.ts` == 1 |
| [§S-DEVPROXY](./s-dev-proxy-api-prefix.md) | dev 代理只吃 `/api` 与 `/api/`，不误吞 `/api-credentials` 等 SPA 路由 | `grep -nE "^\s+'/api':" frontend/*/vite.config.ts` 无输出 |
| [§S-STOREFRONT](./s-storefront-chain.md) | 顾客前台全链（注册/浏览/加购/结算渲染/移动端 390 无溢出）可观察行为 | 见节内各条判据（curl 状态码 + CDP 事件） |
| [§S-ADMINPAGES](./s-admin-pages.md) | 后台各页渲染与 CRUD 可观察行为（含三条「已知现象非缺陷」判定） | 见节内各条判据（grep 枚举一致性 + 不发请求断言） |
| [§S-PRODWALK](./s-prod-walkthrough.md) | 生产真环境走查：数据消费 → 交付消费（注册/登录/选品/下单/支付跳转/订单详情/交付边界） | 见节内 J1–J5（curl+jq 基线、grep 提交闸、CDP 逐步、只读直开 DB） |
| [§S-HOMEHERO](./s-home-hero.md) | 首页 hero 建模动画 / 热门商品 5 位 / 全部商品（分类 × 平台筛选）/ 前台 logo 容器去边框去背景 | `frontend/user/tests/homeHero.test.ts` |
| [§S-BRANDCONTACT](./s-brand-contact.md) | 首页无 banner hero 标题走站点品牌兜底；主站 contact 增加 email / support_url 并校验输出 | `frontend/user/tests/brandContact.test.ts` + `go test ./internal/modules/settings/... -run TestUpdateSiteSettingContactEmailAndSupportURL` + `frontend/admin/src/views/admin/SettingsContactFields.test.ts` |
| [§S-STATICHEAD](./s-static-head-seo.md) | 纯 CSR 首页原始 HTML 静态 title / description（构建期从 zh-CN locale 同源注入）；canonical 不静态注入（方案 B） | `frontend/user/tests/staticHeadSeo.test.ts` + `grep dist/index.html` |
| [§S-RELMAT](./s-release-material.md) | 发布物料（预检脚本随镜像发布）+ 构建上下文白名单 | `go test ./internal/architecture/ -run TestDockerignore` + `bash scripts/tests/deploy-preflight_test.sh` |

## 一键复跑判据（`scripts/spec-check.sh`）

一条命令复跑本目录各节的仓内判据：脚本只执行各节写下的命令并比对期望输出，不改写判据本体。

```sh
bash scripts/spec-check.sh                 # 跑全部节
bash scripts/spec-check.sh --only S-D9     # 只跑 id 含该子串的判据（节号或 J 号，如 S-ADMIN404.J1）
bash scripts/tests/spec-check_test.sh      # 脚本离线自测
```

输出样例（节选）：

```
节              判据    说明                                         结果 实测摘要
§S-ADMIN404      J1      路由表存在 catch-all                      PASS path: ':pathMatch(.*)*' 命中 1 次
§S-PRODWALK      J1      生产基线读数（curl+jq）                SKIP 生产只读走查：BASE=https://<your-store-domain>；本脚本只允许 127.0.0.1，设计上 SKIP
§S-MANUALFORM    J1      校验器 / 示例单测                       SKIP frontend/admin/node_modules 缺失（vitest 未安装；先 cd frontend/admin && pnpm install）
---- 汇总 ----
PASS 27   FAIL 0   SKIP 34
总退出码：0（无 FAIL）
```

SKIP 的节与原因：

- **需本地实例 / 浏览器 CDP**：§S-STOREFRONT 全部、§S-LEGAL J2、§S-ERRMSG J3、§S-ADMINVALIDATE J4、§S-ADMIN404 J3、§S-DEVPROXY J2、§S-ADMINPAGES J0.1/J1.3/J6、§S-HOMEHERO 各 runtime 条（J2/J3/J5/J6.runtime/J8）→ 逐条打印前置条件（怎么起栈、127.0.0.1 端口、CDP 探针）。
- **生产只读走查**：§S-PRODWALK J1/J3/J4/J5 → 设计上 SKIP（脚本绝不连生产，只允许 127.0.0.1）；该节仅仓内 grep 的 J2 执行。
- **非自动判据 / 外部依赖**：§S-MANUALFORM J5（一次性 SSR 证据）、§S-RELMAT J2（镜像内 sha256 需已构建镜像 + docker daemon）。
- **已自动化的变异类判据**：§S-SRCSET J4（一次性 git worktree 变异 → J1 转红且用例计数不变）由 `scripts/srcset-j4-mutation.sh` 跑变异、`scripts/spec-check.sh` 的 `chk_SRCSET_J4` 判定；harness 不可用时判 SKIP，不冒充 PASS/FAIL。
- **工具缺失**：`frontend/admin/node_modules` / `frontend/user/node_modules` 未安装，或缺 pnpm / node / go / python 时，相关判据标 SKIP 并说明原因，不误报 FAIL。

退出码语义：`0` = 无 FAIL（可含 PASS / SKIP）；`1` = 至少一条 FAIL；`2` = 用法错误。
自测 `scripts/tests/spec-check_test.sh` 覆盖真实判据 PASS、故意破坏判据 FAIL 且总退出码非 0、B 类与缺工具 SKIP。

## 明确不做（全局）
- 不改后端契约 / 数据模型 / 接口，不新增依赖，不跑迁移。
- 不在 spec 里写生产实例的当前读数（现网档位是否存在、响应码等）——只写可观察行为与代码层默认。

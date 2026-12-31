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
| [§S-RELMAT](./s-release-material.md) | 发布物料（预检脚本随镜像发布）+ 构建上下文白名单 | `go test ./internal/architecture/ -run TestDockerignore` + `bash scripts/tests/deploy-preflight_test.sh` |

## 明确不做（全局）
- 不改后端契约 / 数据模型 / 接口，不新增依赖，不跑迁移。
- 不在 spec 里写生产实例的当前读数（现网档位是否存在、响应码等）——只写可观察行为与代码层默认。

# §S-ADMINPAGES 后台各页渲染与 CRUD 可观察行为

背景（item 1086 · B 组走查）：本地实例用自造数据把后台各页的渲染与增删改查走了一遍，
把**实测成立**的行为固化成契约。判据同 [§S-STOREFRONT](./s-storefront-chain.md)：
「无 JS 错误」= CDP 无 `exceptionThrown` / `console.error`；「回显」= 保存后列表/详情读到新值。

## 行为规格

### 0 登录与安全

| 编号 | 可观察行为 |
| --- | --- |
| 0.1 | 超管首登被强制绑定 TOTP：未绑定时访问任意 admin 业务接口返回 **HTTP 200 + 信封 `status_code:403` + `data.code="admin_2fa_binding_required"`**，前端引导到 `/security` |
| 0.2 | 绑定后登录走两步：密码 → 动态码；可切「改用恢复码登录」，恢复码格式 `xxxx-xxxxxx`，用掉一个后 `/security` 计数递减 |
| 0.3 | 合规声明未确认时，支付/财务类接口返回 `status_code:403` + `msg:"compliance_required"`（超管）或 `compliance_required_by_super_admin`（非超管）；确认后相关页顶部出现「管理员已确认合规性声明」徽标 |

判据 0.1：
```sh
curl -s -X POST http://127.0.0.1:8080/api/v1/admin/login -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"<pw>"}' | grep -o '"requires_totp":[a-z]*'
```
期望输出：绑定后重新登录返回 `"requires_totp":true`（走 2FA 挑战）。
失败判据：`false` = 强制 2FA 策略未生效。

### 1 商品（列表 / 编辑 / 新建）

| 编号 | 可观察行为 |
| --- | --- |
| 1.1 | 列表列：ID/名称/价格/分类/排序/状态/操作；筛选（库存状态、分类、上架、批发价）+ 分页 |
| 1.2 | 「新增商品」弹窗含三语内容 tab、名称*/Slug*、SEO、分类*、购买身份、库存展示、交付方式、人工库存、SKU 表、图片、标签、正文富文本 |
| 1.3 | 空提交被前端拦截：名称/Slug 为 HTML5 `required`（原生气泡「请填写此字段。」），分类未选触发校验，**不发** `POST /admin/products` |
| 1.4 | 填名称+Slug+分类+价格 → `立即创建` → `POST /api/v1/admin/products` 200 → 弹窗关闭 → 列表出现新行（价格/分类/交付方式回显） |
| 1.5 | 编辑 → `PUT /api/v1/admin/products/{id}` 200 → 列表回显新值 |
| 1.6 | 删除 → 确认弹窗「确认删除商品“X”？」→ `DELETE` 200 → 行数 -1 |

判据 1.3（不发请求）：CDP Network 在点「立即创建」（空表单）后无 `POST /api/v1/admin/products`。
失败判据：出现该请求 = 前端校验被绕过。

> 校验文案语言由 [§S-ADMINVALIDATE](./s-admin-validate-i18n.md) 约束。

### 2 商品分类 / 3 卡密 / 4 文章公告 / 5 设置

| 编号 | 可观察行为 |
| --- | --- |
| 2.1 | 分类列表 ID/图标/名称/Slug/排序/状态/操作；新增弹窗空提交给 `此项为必填`（见 §S-ADMINVALIDATE），创建/删除走 `POST`/`DELETE /admin/categories` 200 并回显 |
| 3.1 | `/card-secrets` 未选商品时给引导文案 + 批次空态「暂无批次」；卡密状态徽标 `可用/占用/已用` |
| 3.2 | 卡密 `编辑` 弹窗状态下拉仅 `available/reserved/used`，与后端 `internal/modules/cardsecret/domain/secret.go` 常量一致 |
| 3.3 | 改状态 → `PUT /api/v1/admin/card-secrets/{id}` 200 → 列表回显 |
| 3.4 | 批量操作（改状态 / 导出 TXT / 导出 CSV / 批量删除）在未勾选时禁用 |
| 4.1 | `/posts/blog`、`/posts/notice` 分 tab；`发布文章` 空提交给 `此项为必填`；创建走 `POST /admin/posts` 200 并回显 |
| 5.1 | `/settings` 多 tab；改站点名称+网址 → `PUT /admin/settings` 200 → 刷新回显，且前台页脚/标题同步显示新站名 |

判据 3.2（前后端状态枚举一致）：
```sh
grep -oE 'Status[A-Za-z]+ +?= +?"[a-z]+"' internal/modules/cardsecret/domain/secret.go | grep -oE '"[a-z]+"' | sort
grep -E 'cardSecrets\.status\.' frontend/admin/src/views/admin/CardSecrets.vue | grep -oE 'value="[a-z]+"' | sort -u
```
期望输出：后端 `"available" "reserved" "used"`；前端 `value="available" value="reserved" value="used"`。
失败判据：前端出现后端没有的 `value="..."` = 选了必被后端拒（保存失败）。
> 第二条必须按 `cardSecrets.status.` 过滤：同文件还有批量「范围」下拉（`selected`/`filtered`），
> 不按 i18n key 过滤会误纳。

## 6 其余只读页（渲染无异常）

`/orders`（含详情弹窗：金额明细/子单/支付方式）、`/order-risk-control`、`/order-refunds`、
`/payments`、`/payment-channels`、`/callback-routes`、`/users`（+`/users/:id` 详情）、
`/wallet-recharges`、`/wallet-config`、`/user-login-logs`、`/member-levels`、`/user-prices`、
`/gift-cards`、`/coupons`、`/promotions`、`/wholesale-prices`、`/invite-codes`、
`/banners`、`/media`、`/site-connections`、`/product-mappings`、`/procurement-orders`、
`/reconciliation`、`/api-credentials`、`/authz`、`/authz-audit-logs`、`/data-access-audit-logs`、
`/telegram-bot*`、`/affiliates/*`、`/resellers/*`、`/forbidden`。

判据：逐页 `goto` 后 CDP 事件里 0 条 `exceptionThrown` / `console.error`，
且 `/api/v1/admin/**` 响应无非预期 4xx/5xx（合规类 403 在确认合规声明后消失）。
失败判据：任一页出现 JS 异常或非预期 4xx/5xx。

## 已知现象（非缺陷，记录以免误报）

| 现象 | 判定 |
| --- | --- |
| 订单详情「支付方式」对**未支付**订单显示「未识别支付方式」 | 合理。`online_paid_amount` / `wallet_paid_amount` 语义是「已付」而非「已发起」（`internal/modules/order/application/order_service.go` 注释、`order_wallet_bridge.go`），待支付订单两者皆 0，故落 Unknown 分支。已发起但未付的在线支付在下方「支付记录」表按渠道名+状态展示（实测 pending/expired 均正确显示渠道名）。 |
| 后台侧栏「公告列表」→ `/posts/notice` | 正确路由（`AdminLayout.vue`）。走查初判的 `/notices` 空白是手动输入的错地址，其暴露的「未知路由空白」问题见 [§S-ADMIN404](./s-admin-404.md)，已修。 |
| dev 下直接访问 `/api-credentials` 显示后端 `404 page not found` | 代理键问题，非路由缺失，见 [§S-DEVPROXY](./s-dev-proxy-api-prefix.md)，已修；生产 fullstack 不受影响。 |

## 验证环境

本地实例（非生产）：全新空库自举 → 超管首登绑定 TOTP → 确认合规声明 →
自造分类/商品（自动交付 + 人工交付）/卡密/文章/公告/banner/用户 +
wallet 渠道 + 假 epay 渠道（`gateway_url=http://127.0.0.1:9`，不可达）。
`frontend/admin` vite dev :5174。

## 明确不做

- 不碰真实支付提交、不改后端契约 / 数据模型、不跑迁移、不新增依赖。
- 不写生产现网读数。

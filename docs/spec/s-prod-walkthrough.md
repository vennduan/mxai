# §S-PRODWALK 生产真环境走查（数据消费 → 交付消费）

背景（item 1137，承 1134）：本地实例的全链契约见 [§S-STOREFRONT](./s-storefront-chain.md)，
但「真浏览器在生产站从零走一遍」此前没有可复现的验收口径。本节把 **2026-12-30 生产走查**
固化为步骤与判据：每一步只做一次、不重试、只点一次支付、不删数据、不改配置。

> 本节判据对**运行中的站点**（生产或预发，由 `BASE` 指定）执行，全部只读或走查本身允许的写入
> （注册 1 个测试用户、下 1 笔单、点 1 次支付）。不得用于本地空库回归——本地全链见 §S-STOREFRONT。

## 行为规格（走查必须成立的事实）

| 编号 | 步骤 | 可观察行为 | 失败判据 |
| --- | --- | --- | --- |
| P1 | 注册 | `POST /api/v1/auth/register` 2xx，随后落地 `/me/orders`，导航出现「个人中心」「退出」 | 非 2xx 或落地页不是 `/me/orders` |
| P2 | 登录 | 退出后 `POST /api/v1/auth/login` 2xx，落地 `/me/orders` | 非 2xx 或仍停在 `/auth/login` |
| P3 | 选商品 | 列表点卡片进详情；详情显示价格、`人工交付`、SKU 余量 | 卡片不可点 / 详情无价格或无交付方式 |
| P4 | 结算表单 | 人工表单必填项可填；**未选支付方式时**「提交订单并支付」`disabled` 且页面提示「请选择支付方式」 | 未选渠道按钮仍可点 = 校验漏 |
| P5 | 下单 | 选渠道后点一次提交：`POST /api/v1/orders/create-and-pay` 2xx，生成父单 + 子单 + 1 条 `order_items` + 1 条 `payments(pending)`，`product_skus.manual_stock_locked` +1、可用 -1 | 非 2xx，或库存未锁 |
| P6 | 支付跳转 | 浏览器自动跳网关（`interaction_mode=redirect`），网关页渲染金额与二维码 | 网关页空白/报错（如「系统异常无法完成付款」）= 记录断点原文 |
| P7 | 订单详情 | `/orders/:order_no` 可打开，状态文案、金额、商品与 DB 一致；「提交信息」逐字段回显人工表单 | 打不开，或回显与 `manual_form_submission_json` 不一致 |
| P8 | 交付边界 | 未付款时「子订单交付」显示「暂无交付信息」，`fulfillments` 0 行 | 未付款却出现交付内容 = 履约越界 |

> 交付消费的结论只能落在「页面可操作、读数与 DB 一致、人工表单能提交能回显」。
> 走查**不扫码、不真扣款、不替客户开通任何第三方服务**；链条在支付前断就写「交付消费无法开始：卡在支付」。

## 判据

### J1：基线读数（只读，命令可机器判定）

```sh
BASE=https://<your-store-domain>
curl -s "$BASE/api/v1/public/config" | jq -r '[.data.registration_enabled, .data.email_verification_enabled, .data.invite_only_enabled, (.data.payment_channels // [] | length), .data.app_version] | @tsv'
curl -s "$BASE/api/v1/public/products" | jq -r '[.data[] | select(.is_sold_out != true and .stock_status == "in_stock")] | min_by(.price_amount | tonumber) | [.slug, .price_amount, .fulfillment_type, .manual_stock_available, (.manual_form_schema.fields // [] | map(.key + (if .required then "*" else "" end)) | join(","))] | @tsv'
```

期望输出：
- 第 1 条五列：注册开放列为布尔 `true`（P1 才能执行）；邮箱验证列为布尔值；邀请制列为布尔值；渠道数 ≥ 1；版本号非空。
- 第 2 条五列：最便宜在售商品的 `slug`、价格、`manual`、余量、表单字段（`*` = 必填）。

失败判据：渠道数为 0（无法下单）、注册列为 `false`（P1 不可执行）、第 2 条无输出（无在售商品）。

### J2：结算提交闸

```sh
grep -c ':disabled="!canSubmit"' frontend/user/src/views/Checkout.vue
grep -c "return t('checkout.errors.selectPayment')" frontend/user/src/composables/useCheckout.ts
```

期望输出：第 1 条 `1`；第 2 条 `1`（两条命令各自只盯一个锚点，退出码均为 `0`）。
失败判据：任一为 `0`（或退出码非 `0`）= 提交闸被移除，P4 的前置条件不成立。

### J3：匿名不可读他人订单

```sh
BASE=https://<your-store-domain>
curl -s "$BASE/api/v1/orders/<order_no>" | jq -r '.status_code'
```

期望输出：`401`（无 `Authorization` 时业务码拒绝）。
失败判据：返回 `0` 且带订单数据 = 订单越权可读。

### J4：真浏览器逐步（每步一张截图 + 一次 HTTP + 一次 DB 读数）

用 ego-lite（任务空间固定一个）或 chrome `--remote-debugging` + CDP 执行：

| 步骤 | 动作 | 落盘证据 |
| --- | --- | --- |
| 1 | 打开 `/auth/register`，截图 | 截图 + `Network.responseReceived`（`/auth/register` 2xx） |
| 2 | 填新邮箱/密码/勾协议，提交 | 落地 URL + 截图 |
| 3 | 退出 → `/auth/login` 填表提交 | 落地 URL + 截图 |
| 4 | `/products` 点最便宜在售商品卡片 | 详情 URL + 截图（含价格、人工交付、余量） |
| 5 | 点「立即购买」→ 填人工表单 → **选渠道** → 点一次提交 | 请求 `postData` + 响应状态 + 截图 |
| 6 | 等待自动跳网关，截图网关页 | 网关 URL + 页面文案 + 截图 |
| 7 | 打开 `/orders/<order_no>`，截图 | 详情文案（状态/金额/提交信息）+ 截图 |
| 8 | 打开 `/me/orders`，截图 | 列表条数与状态 |

失败判据（任一条成立即断点，**如实记录原文，不重试**）：
- 第 1–3 步任一非 2xx 或落地页不符 P1/P2；
- 第 5 步 `create-and-pay` 非 2xx，或 DB 未出现父单/子单/`order_items`/`payments`；
- 第 6 步网关页报错（文案原文入报告）或跳转失败；
- 第 7 步页面读数与 DB 不一致。

### J5：DB 前后对比（只读直开，带 WAL）

生产库在容器卷里，**必须直开**（`mode=ro`），不要拷 db 文件（会拿到旧快照）：

```sh
python3 - <<'PY'
import sqlite3
con = sqlite3.connect('file:/var/lib/docker/volumes/mxai_mxai-db/_data/dujiao.db?mode=ro', uri=True)
for t in ('users','orders','order_items','payments','fulfillments','wallet_transactions'):
    print(t, con.execute(f'SELECT COUNT(*) FROM {t}').fetchone()[0])
print(con.execute('SELECT id, order_no, status, total_amount FROM orders ORDER BY id DESC LIMIT 2').fetchall())
print(con.execute('SELECT id, status, amount, gateway_order_no FROM payments ORDER BY id DESC LIMIT 2').fetchall())
print(con.execute('SELECT manual_stock_total, manual_stock_locked, manual_stock_sold FROM product_skus WHERE sku_code=?', ('<sku_code>',)).fetchall())
PY
```

期望输出（下单后）：
- `users` +1（测试用户）；`orders` +2（父单 + 子单，`pending_payment`，`total_amount` = 商品价）；
- `order_items` +1（`manual_form_submission_json` 含提交字段）；`payments` +1（`pending`，有 `gateway_order_no`）；
- `fulfillments` 0 行（未付款）；对应 SKU `manual_stock_locked` +1、`manual_stock_total` -1、`manual_stock_sold` 0。

失败判据：库存未锁、订单/支付行缺失、或 `fulfillments` 在未付款时出现行。

## 走查报告要求

- 报告落盘：`<bot>/deliverables/1137-walkthrough/report.md`，含：结论先行、断点表、两段逐步证据、
  DB 前后对比表、资金动作台账（金额/时间/用途/订单号/凭据）、截图绝对路径清单。
- 截图自身不含水印时，必须附「截图 ↔ URL + UTC 时刻」对照（轮次输出里的 `INFO` / `UTC` 行）。
- 响应体取不到（跳转后 CDP `getResponseBody` 失效）要写明取证缺口，并用紧随其后的读接口 + DB 落库佐证，
  **不得为补响应体重试下单**。

## 明确不做

- 不扫码、不真扣款、不替客户开通第三方服务、不登录后台改任何东西。
- 不重试、不连打、不换金额重下第二单。
- 不删用户/订单/商品/配置，不重启容器，不改 `.env` / `config.yml` / 数据库。
- 不在本节写生产实例的当前读数（版本号、余量、渠道名等）——只写可观察行为与代码层默认。

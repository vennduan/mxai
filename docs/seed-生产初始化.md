# 生产初始化 seed（给运维执行，本文件只是清单 + 示例）

> **本文件只是清单与示例，执行由薛涛在生产做。** 代码仓库不连接生产、不写生产数据库。
>
> **生产 seed 上去的卡密会被客户真的买走并发放；本文件全部为占位示例，真实卡密由运营在后台单独导入。**

## 0. 为什么需要这份文件

线上 `https://ai.mxai.site` 当前 `GET /api/v1/public/config` 返回 `payment_channels: []`、`GET /api/v1/public/products` 返回 `total: 0`（2026-12-10 实测）。（历史口径：旧主域 `ai.mxai.site` 域名已过期，2027-01-01 现读公网 DNS 解析失败；商城主域 2026-12-25 起为 `aisubs.xyz`；本条是 2026-12-10 的实测记录，保留原值作历史）
商品和支付渠道都是 0，客户打开就是空店——功能都在也用不了。这份文件把「要建什么、每个字段填什么」列清楚。

## 1. 执行顺序（必须按序）

| # | 步骤 | 说明 |
| --- | --- | --- |
| 1 | 管理员登录 + 绑定 2FA | 默认策略强制超管绑定 TOTP，未绑定前除绑定接口外全部 `403 admin_2fa_binding_required` |
| 2 | 确认合规声明 | `POST /admin/compliance/acknowledge`，未确认前支付/财务接口 403 `compliance_required` |
| 3 | 建分类 | 3 个（见 §2） |
| 4 | 建商品 | 4 个，其中 3 个先 `is_active: false`（见 §3） |
| 5 | 导入卡密（仅示例占位） | 自动发货商品用，见 §4 —— **上线前必须换成真实卡密** |
| 6 | 建支付渠道 | epay，字段见 §5 |
| 7 | 核对 | §6 的验收命令全部通过后再把商品置为 `is_active: true` |

## 2. 分类

| slug | 名称（zh-CN / zh-TW / en-US） | sort_order |
| --- | --- | --- |
| `ai-subscriptions` | AI 订阅服务 / AI 訂閱服務 / AI Subscriptions | 10 |
| `game-topup` | 游戏充值 / 遊戲儲值 / Game Top-up | 20 |
| `service-consult` | 人工服务 / 人工服務 / Manual Service | 30 |

## 3. 商品（4 个）

| slug | 交付类型 | 购买身份 | 价格 | 用途 | 初始上架 |
| --- | --- | --- | --- | --- | --- |
| `demo-auto-card` | `auto`（卡密自动发货） | `member` | 9.90 | 验证自动发货主链路 | **先 false** |
| `demo-manual-service` | `manual`（人工交付） | `member` | 29.90 | 验证手动发货 / 核销 | **先 false** |
| `demo-member-plan` | `manual`（会员/咨询类） | `member` | 99.00 | 会员/咨询类商品 | **先 false** |
| `demo-guest-trial` | `auto`（卡密自动发货） | `guest` | 0.10 | 验证游客下单 | 可 true（金额极小） |

> 「会员/咨询类」在系统里就是 `purchase_type: member` + `fulfillment_type: manual`，没有单独的会员商品类型；如果业务上要「仅某个会员等级可买」，建好商品后在 `member_levels` 或商品详情里限制，不在 seed 阶段做。

## 4. 卡密（**全部是占位示例**）

**生产 seed 上去的卡密会被客户真的买走并发放；本文件全部为占位示例，真实卡密由运营在后台单独导入。**

自动发货商品需要的卡密，示例格式一眼可辨是假的：

```
DEMO-AUTO-0001-XXXXXXXX
DEMO-AUTO-0002-XXXXXXXX
DEMO-AUTO-0003-XXXXXXXX
```

- 命名规则：`DEMO-` 前缀 + 用途 + 序号 + 固定 `XXXXXXXX` 后缀，人工一眼能看出不是真卡密。
- 导入数量：建议每个自动发货商品先导 3 条做连通性验证，**验证完立刻在后台删除**（`POST /admin/card-secrets/batch-delete`），再导入真实卡密。
- 也可先把商品 `is_active: false`，导入真实卡密后再上架——这样占位卡密不会被买走。

## 5. 支付渠道（epay）

### 5.1 字段清单

| 字段 | 填什么 |
| --- | --- |
| `name` | 展示名，如 `支付宝` |
| `provider_type` | `epay` |
| `channel_type` | `alipay` / `wechat` / `qqpay`（epay 支持这三种） |
| `interaction_mode` | `redirect`（跳转网关）或 `qr`（扫码） |
| `config_json.gateway_url` | 易支付网关地址，**必须带协议且填站点根地址**（不带 `/submit.php` 等文件路径），如 `https://pay.example.com` |
| `config_json.epay_version` | `v1`（MD5，用 `merchant_key`）或 `v2`（RSA，用 `private_key` + `platform_public_key`） |
| `config_json.merchant_id` | 易支付商户号（PID） |
| `config_json.merchant_key` | v1 商户密钥（KEY）；v2 改填 `private_key` 与 `platform_public_key` |
| `config_json.notify_url` | **`https://aisubs.xyz/api/v1/payments/callback`** |
| `config_json.return_url` | **`https://aisubs.xyz/pay`** |
| `is_active` | `true` |

> 上面两个回调地址按现主域 `aisubs.xyz` 写（旧主域已过期，2027-01-01 现读公网 DNS 解析失败；商城主域 2026-12-25 起为 `aisubs.xyz`）；照旧主域填会把回调写进已死的域名，订单永远停在「待支付」。

> `notify_url` 填错 = 回调收不到，订单永远停在「待支付」；`return_url` 填错 = 客户付完跳回 404。
> 两者都是必填，缺一个保存时会返回 `400 支付渠道配置不完整`（不指明缺哪个字段，建议两行一起填）。

### 5.2 上线前自检（代码会在启动时校验）

服务启动会遍历所有已启用渠道做 `ValidateChannel`，配置错误直接启动失败（`支付渠道启动自检失败`），避免「线上其实连的是沙箱」这类静默问题。

## 6. 验收命令（只读）

```bash
# 下面验收命令按现主域 aisubs.xyz 写（旧主域已过期，2027-01-01 现读公网 DNS 解析失败；商城主域 2026-12-25 起为 `aisubs.xyz`）。
# 1) 商品可见
curl -s "https://aisubs.xyz/api/v1/public/products?page=1&page_size=20" | jq '.pagination.total, [.data[].slug]'
# 期望：total >= 3，slug 含 demo-auto-card / demo-manual-service

# 2) 支付渠道可见
curl -s https://aisubs.xyz/api/v1/public/config | jq '.data.payment_channels'
# 期望：非空，且每项 provider_type=epay

# 3) 自动发货商品有库存
curl -s https://aisubs.xyz/api/v1/public/products/demo-auto-card | jq '.data.auto_stock_available, .data.is_sold_out'
# 期望：> 0，false

# 4) 注册入口可用（B1 修复后）
curl -s https://aisubs.xyz/api/v1/public/config | jq '.data.email_verification_enabled, .data.registration_enabled'
# 期望：false, true
```

## 7. seed 完成判据

完成判据是**客户视角**，不是「数据已插入数据库」：打开 `/api/v1/public/products` 能看到 ≥3 个可购买的商品（每条 `stock_status` 为 `in_stock`、`is_sold_out` 为 `false`），且 `/api/v1/public/config` 的 `payment_channels` 非空（否则客户选不了支付方式）。仅「数据已插入数据库」不算完成——商品可能仍是 inactive 或 out_of_stock，客户看到的是空架。

### 7.1 现状 vs 完成态

| 接口 | 现状（2026-12-10 14:1x 实测） | 完成态 |
|---|---|---|
| `GET /api/v1/public/products` | 1 条（`demo-guest-trial`，`price_amount=0.10`，`stock_status=out_of_stock`，`is_sold_out=true`） | ≥3 条，**每条 `stock_status` 均为 `in_stock`、`is_sold_out` 均为 `false`** |
| `GET /api/v1/public/config` → `payment_channels` | `[]` | 非空（至少 1 个可用渠道） |

> 现状数字来自直连生产实测（2026-12-10 14:1x）；§0 里 `total: 0` 是更早一次快照，以本表为准。
>
> 自己复核（两条命令，输出可与下方「当前实测输出」对照）：

```bash
# 复核命令按现主域 aisubs.xyz 写（旧主域已过期，2027-01-01 现读公网 DNS 解析失败；商城主域 2026-12-25 起为 `aisubs.xyz`）；下方「当前实测输出」仍是 2026-12-10 的历史快照。
curl -s "https://aisubs.xyz/api/v1/public/products?page=1&page_size=20" \
  | jq -c '.pagination.total,
           [.data[] | {slug, price_amount, stock_status, is_sold_out}],
           [.data[].skus[] | {sku_code, is_active, stock_status, is_sold_out,
                              auto_stock_available, manual_stock_total, manual_stock_sold}]'

curl -s https://aisubs.xyz/api/v1/public/config | jq -c '.data.payment_channels'
```

当前实测输出（2026-12-10，可直接对照）：

```
1
[{"slug":"demo-guest-trial","price_amount":"0.10","stock_status":"out_of_stock","is_sold_out":true}]
[{"sku_code":"DEMO-GUEST","is_active":true,"stock_status":"out_of_stock","is_sold_out":true,"auto_stock_available":0,"manual_stock_total":0,"manual_stock_sold":0}]
[]
```

### 7.2 为什么是「≥3 条」不是 4 条

四个 seed 商品里，`demo-auto-card` / `demo-manual-service` / `demo-member-plan` 才需要真卡密与真实库存；`demo-guest-trial` 是给游客下单链路用的 0.1 元测试品。因此完成判据取 **≥3 条 `stock_status=in_stock` 且 `is_sold_out=false`**（公开接口只返回上架商品，故无需单独判断 active）。

> **「公开接口只返回上架商品」的证据**：§4 的四个 seed 商品里，`demo-auto-card` / `demo-manual-service` / `demo-member-plan` 三个 `is_active` **先置 false**，只有 `demo-guest-trial` 为 true。而 `/api/v1/public/products` 实测只返回 **1 条**（`demo-guest-trial`）——**DB 4 条 → 接口 1 条，3 条 inactive 不返回**，说明 inactive 商品确实不进列表。（若要复核：后台 `/admin/products` 能看到 4 条，公开接口只看到 1 条。）

**`demo-guest-trial` 在真实商品上架前不构成可售品**——它的 `stock_status` 可能长期是 `out_of_stock`，不能拿它当「店里有货」的证据，也不能拿它的成交当真实销售证据。

### 7.3 库存与可售性的层级（字段别写错层）

- **商品层（本节判据用这层）**：`stock_status` / `is_sold_out`，看整体能不能买。商品层**没有** `is_active` 字段；公开接口也只返回上架商品，所以判据不必判断「active」。价格字段是 `price_amount`，不是 `price`。
- **SKU 层（`data[].skus[]`）**：每条 SKU 有自己的 `is_active` / `stock_status` / `is_sold_out` / `auto_stock_available` / `manual_stock_total` / `manual_stock_sold`，这里的 `auto_stock_available` 是该 SKU 的可售数。
- **两层同名字段不是一回事**：商品层 `auto_stock_available` / `manual_stock_available` 是聚合值，SKU 层是明细；**商品层 `is_active` 不存在，`is_active` 只在 SKU 层**。
- **真要到 SKU 粒度，先看商品的 `fulfillment_type`**：
  - `auto` → 读 `skus[].auto_stock_available`
  - `manual` → 读 `skus[].manual_stock_total` 减 `manual_stock_sold`（若响应带 `manual_stock_available` 则直接读它）
  - 不要假设 `skus[]` 一定有可用数量：`demo-guest-trial` 的 SKU `is_active=true` 但 `auto_stock_available=0`、`manual_stock_total=0`，整体 `is_sold_out=true`。**「SKU 是 active 的」不等于「有货」**。

本文档的完成判据停在**聚合层**（`stock_status` / `is_sold_out`）；若将来要验到 SKU 粒度，读 `skus[]` 内上述字段，不要用商品层的 `*_stock_available` 冒充明细，也不要拿 `is_active` 当有货证据。

### 7.4 写判据时注意

1. **判据只用「同一条命令能读到的字段」**：写的命令必须自己就能产出判据要的数字，不要让人去后台或想象里的接口取数。
2. **判据里的每个字段名，要先在真实响应里出现过一次**，不能凭印象写。本节最初的 `price` 就是个反例：商品层和 SKU 层实际都叫 `price_amount`，`price` 这个名字在两层都不存在，凭印象写就会得到 null。同理，同一个概念在不同层级也可能是不同字段（商品层 `auto_stock_available` 是聚合值，`skus[].auto_stock_available` 是明细），判据里必须写清读的是哪一层。

## 8. 回滚

- 商品：后台置 `is_active: false`（或 `POST /admin/products/batch-status` 批量下架），不需要删数据。
- 卡密：`POST /admin/card-secrets/batch-delete` 按批次删除示例卡密。
- 支付渠道：`DELETE /admin/payment-channels/{id}`；但已产生的支付记录保留。

## 9. 明确不做的事

- 不在生产执行任何本文件之外的 SQL（尤其不要直接改 `orders` / `payments` / `wallets`）。
- 不用真实卡密做「先导入再验证」——验证阶段只用 `DEMO-*` 占位，验完删除。
- 不在 seed 阶段开启邮箱验证（出厂默认已关闭；需要时先在后台配好 SMTP 再打开）。
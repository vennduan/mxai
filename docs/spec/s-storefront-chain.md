# §S-STOREFRONT 顾客前台全链可观察行为

背景（item 1086 · A 组走查）：本地实例把「注册 → 浏览 → 加购 → 结算渲染 → 提交应答」
整条链走了一遍，把**实测成立**的行为固化成契约，供后续改动回归对照。
判据里的「无 JS 错误」= CDP `Runtime.exceptionThrown` 与 `Runtime.consoleAPICalled(type=error)` 均为空。

> 支付边界：本契约只要求「选支付方式 → 提交 → 拿到明确服务端应答」这条 UI 链在不付款的前提下
> 无前端 JS 错误。**不**要求也不验证真实扣款。

## 行为规格

### 1 注册 / 登录 / 找回密码

| 编号 | 可观察行为 |
| --- | --- |
| 1.1 | 注册页字段：Email + Password + 协议勾选框 + `CREATE ACCOUNT`。协议未勾选时提交按钮 `disabled`，点击无效 |
| 1.2 | 注册成功即自动登录并跳 `/me/orders` |
| 1.3 | `email_verification_enabled=false` 时找回密码页显示 alert 说明「依赖邮件验证，当前已关闭，请联系管理员」，**不**渲染可提交表单 |
| 1.4 | 登录失败返回统一文案（不区分「用户不存在」与「密码错误」，防枚举），且随 `X-Lang` 本地化 |

判据 1.4：
```sh
curl -s -X POST http://127.0.0.1:8081/api/v1/auth/login -H 'Content-Type: application/json' -H 'X-Lang: zh-CN' \
  -d '{"email":"nobody@local.test","password":"Wrong#2026!"}' | grep -o '"msg":"[^"]*"'
```
期望输出：`"msg":"邮箱或密码错误"`。
失败判据：输出区分了「用户不存在」，或 `msg` 是裸 i18n 键（见 [§S-ERRMSG](./s-error-message-i18n.md)）。

### 2 首页 / 列表 / 分类 / 详情 / 搜索

| 编号 | 可观察行为 |
| --- | --- |
| 2.1 | 首页(classic) 渲染 banner + featured products + latest posts；`?template=vault` 切模板同样成立 |
| 2.2 | 商品卡片库存文案受 `stock_display_mode` 控制：`exact` 显示精确余量，售罄显示 `SOLD OUT` |
| 2.3 | 详情页含 SKU 选择、数量步进、`Add to cart`、`BUY NOW` |
| 2.4 | 列表页搜索走 `search` 查询参数；无命中显示空态 + 「清空筛选」 |

判据 2.4：
```sh
BASE=${BASE:-http://127.0.0.1:8081}
code=$(curl -s -o /tmp/p.json -w '%{http_code}' "$BASE/api/v1/public/products?search=不存在的关键字zzz")
test "$code" = 200 || { echo "后端不可达/非200，判据无效"; exit 2; }
jq -e '.data | length == 0' /tmp/p.json >/dev/null
```
期望输出：退出码 0（`data` 为空数组，无命中）。
失败判据：退出码 2 = 后端不可达/非 200，判据无效（不代表搜索成立）；退出码 1 = `data` 非空，搜索参数未生效或被忽略。

### 3 加购 → 购物车 → 结算渲染 → 提交应答

| 编号 | 可观察行为 |
| --- | --- |
| 3.1 | 详情页 `Add to cart` → `POST /api/v1/cart/items` 200，导航栏 CART 计数 +1 |
| 3.2 | `/cart` 列出条目（图/名/价/SKU/库存余量），步进与删除可用 |
| 3.3 | `/checkout` 渲染 Items、Note to store（带 0/500 计数）、Coupon、金额明细（标注 server-calculated）、Payment Method |
| 3.4 | 无任何可用支付方式时显示「No payment methods available」，不产生订单 |
| 3.5 | 选支付方式 → `PLACE ORDER & PAY` → `POST /api/v1/orders/create-and-pay` 200 → 跳 `/pay?order_no=...` → 自动跳转至网关 URL |
| 3.6 | 游客结算走 GUEST CHECKOUT 切换，Email + Order Password 必填，提交走 `/guest/orders/create-and-pay` |

判据 3.5（网络序列，本地实例 + CDP Network）：
```
200 /api/v1/orders/preview
200 /api/v1/order/payment-channels
200 /api/v1/orders/create-and-pay
200 /api/v1/cart
→ 跳转 /pay?order_no=DJ...
```
期望：以上四条均 2xx，且全程 0 条 JS 错误。
失败判据：`create-and-pay` 返回 4xx/5xx，或 console 出现 `exceptionThrown`。

判据 3.6（游客序列）：
```
200 /api/v1/guest/orders/preview
200 /api/v1/guest/orders/create-and-pay
200 /api/v1/guest/orders/DJ...
200 /api/v1/guest/payments/latest?order_no=DJ...
```

### 4 订单 / 卡密只读页

| 编号 | 可观察行为 |
| --- | --- |
| 4.1 | `/me/orders` 列订单 + 状态徽标 + `View details` / `PAY NOW`；`/orders/stats` 汇总卡片 |
| 4.2 | `/orders/:order_no` 详情含父子单、金额明细、待支付态的 `PAY NOW` / `Cancel order` |
| 4.3 | 超时未支付订单被 worker 置 `canceled`，**预留的卡密回到 `available`、商品锁定库存归零**（下单锁卡密 → 取消释放，闭环成立） |
| 4.4 | `/guest/orders` 用 email + order password 查到游客订单 |
| 4.5 | 未登录访问 `/me/*` 重定向 `/auth/login` |

判据 4.3（需 worker + 订单过期；`PID` 换成测试商品 id）：
```sh
# 口径 A：接口 + jq 精确计数（对单商品；ADMIN_TOKEN 为有 card-secrets 读权限的管理员 token）
BASE=${BASE:-http://127.0.0.1:8081}; PID=<商品 id>
resp=$(curl -s "$BASE/api/v1/admin/card-secrets?page=1&page_size=500&product_id=$PID" \
  -H "Authorization: Bearer $ADMIN_TOKEN")
total=$(echo "$resp" | jq --argjson pid "$PID" '[.data[] | select(.product_id==$pid)] | length')
avail=$(echo "$resp" | jq --argjson pid "$PID" '[.data[] | select(.product_id==$pid and .status=="available")] | length')
reserved=$(echo "$resp" | jq --argjson pid "$PID" '[.data[] | select(.product_id==$pid and .status=="reserved")] | length')
echo "total=$total available=$avail reserved=$reserved"
test "$total" -gt 0 && test "$avail" -eq "$total"
```
期望输出：`total=<N> available=<N> reserved=0`（`N>0`），退出码 0（锁全部释放）。
失败判据：`avail < total` 或 `reserved > 0` = 存在 `reserved` 残留，取消未回滚库存（资金/履约缺陷，须立刻上报）；`total=0` = 该商品无卡密，判据无效，换一个有卡密的商品 id。

口径 B（最稳，直查库，免 token）：`sqlite3 "$DB" "SELECT status, COUNT(*) FROM card_secrets WHERE product_id=$PID GROUP BY status;"` 期望只有一行 `available|<N>`（无 `reserved` 行，且 `N` 等于该商品卡密总数）。

### 5 移动端视口（390×844 + iPhone UA）

判据：
```
CDP Emulation.setDeviceMetricsOverride {width:390,height:844,deviceScaleFactor:2,mobile:true}
→ 首页 / 详情 / 购物车 / 结算各 evaluate: document.documentElement.scrollWidth
```
期望输出：每页 `scrollWidth == innerWidth == 390`（无横向溢出），且 0 JS 错误。
失败判据：`scrollWidth > 390` = 该页有横向溢出。

### 6 静态页

`/about`、`/terms`、`/privacy` 未配置内容时显示「No Content」空态而非报错；
未定义路径渲染前台 NotFound 页（含 Quick Links）。

## 验证环境

本地实例（非生产）：`go build ./cmd/server` + `-mode all`、SQLite 全新空库自举、
Redis ≥5、`frontend/user` vite dev :5173。数据为自造测试数据。
浏览器：ego-lite + CDP `Runtime`/`Network` 事件捕获。

## 明确不做

- 不验证真实扣款、不碰支付提交动作（ezfp 平台故障定性中，item 1079）。
- 不在 spec 里写生产现网读数。
- 不造真订单：订单/卡密只读页仅各看一次。

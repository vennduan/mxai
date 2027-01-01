#!/usr/bin/env bash
# 生产初始化 seed —— 给运维执行，仓库侧只提供脚本与示例，不连接生产。
#
# 生产 seed 上去的卡密会被客户真的买走并发放；本脚本里的卡密全部是 DEMO-* 占位示例，
# 真实卡密由运营在后台单独导入。
#
# 用法：
#   BASE_URL=https://aisubs.xyz \
#   ADMIN_TOKEN=<管理员登录拿到的 JWT> \
#   CONFIRM_PROD_SEED=yes \
#   bash docs/seed-生产初始化.sh
#
#   上面的 BASE_URL 示例按现主域 aisubs.xyz 写（旧主域已过期，2027-01-01 现读公网 DNS 解析失败；商城主域 2026-12-25 起为 `aisubs.xyz`）。
#
# 可选环境变量：
#   ACTIVATE=1        建完商品直接上架（默认 false，便于先验卡密再启用）
#   SKIP_CHANNEL=1    跳过支付渠道创建（渠道已存在时用）
#   EPAY_GATEWAY_URL / EPAY_MERCHANT_ID / EPAY_MERCHANT_KEY
#                     三个都给齐才会创建 epay 渠道；缺任何一个默认跳过并提示
#
# 依赖：curl；jq 可选（没有则退回 sed）。脚本可重复执行：已存在的分类/商品按 slug 复用。
#
# 前置：管理员已登录、已绑定 2FA、已确认合规声明（否则支付类接口 403）。
# 说明与字段清单见 docs/seed-生产初始化.md。

set -euo pipefail

BASE_URL="${BASE_URL:-}"
ADMIN_TOKEN="${ADMIN_TOKEN:-}"
CONFIRM_PROD_SEED="${CONFIRM_PROD_SEED:-}"
ACTIVATE="${ACTIVATE:-0}"
SKIP_CHANNEL="${SKIP_CHANNEL:-0}"
API="${BASE_URL%/}/api/v1"

if [[ -z "$BASE_URL" || -z "$ADMIN_TOKEN" ]]; then
  echo "缺少环境变量：BASE_URL 与 ADMIN_TOKEN 必填" >&2
  exit 1
fi
if [[ "$CONFIRM_PROD_SEED" != "yes" ]]; then
  cat >&2 <<'MSG'
本脚本会向目标实例写入商品/分类/渠道/示例卡密。
确认目标不是误操作后，追加 CONFIRM_PROD_SEED=yes 再执行。
MSG
  exit 1
fi

if ! command -v curl >/dev/null 2>&1; then
  echo "缺少 curl" >&2
  exit 1
fi
HAS_JQ=0
command -v jq >/dev/null 2>&1 && HAS_JQ=1

# 负载先写临时文件再用 --data-binary @file：Windows 上 shell 向原生程序传参会按 ANSI
# 代码页重新编码，中文经 argv 会被转坏（实测落库变成 U+FFFD）。经文件传输保持 UTF-8 原字节。
api_request() {
  local method="$1" path="$2" payload="$3" tmp
  tmp=$(mktemp)
  printf '%s' "$payload" > "$tmp"
  curl -sS -X "$method" "${API}${path}" \
    -H "Authorization: Bearer ${ADMIN_TOKEN}" \
    -H "Content-Type: application/json; charset=utf-8" \
    --data-binary "@${tmp}"
  rm -f "$tmp"
}

api_post() { api_request POST "$1" "$2"; }

api_patch() { api_request PATCH "$1" "$2"; }

api_get() {
  curl -sS "${API}$1" -H "Authorization: Bearer ${ADMIN_TOKEN}"
}

# 取创建响应里的 data.id
data_id() {
  local body="$1"
  if [[ "$HAS_JQ" == "1" ]]; then
    printf '%s' "$body" | jq -r '.data.id // empty' 2>/dev/null
  else
    printf '%s' "$body" | sed -n 's/.*"data":{"id":\([0-9]\{1,\}\).*/\1/p' | head -n1
  fi
}

# 从列表响应里按 slug 找 id
id_by_slug() {
  local json="$1" slug="$2"
  if [[ "$HAS_JQ" == "1" ]]; then
    printf '%s' "$json" | jq -r --arg s "$slug" '.data[] | select(.slug==$s) | .id' 2>/dev/null | head -n1
  else
    printf '%s' "$json" | tr '{' '\n' | grep -F "\"slug\":\"${slug}\"" | sed -n 's/.*"id":\([0-9]\{1,\}\).*/\1/p' | head -n1
  fi
}

# 建分类；已存在则按 slug 复用
ensure_category() {
  local slug="$1" payload="$2" id
  id=$(data_id "$(api_post /admin/categories "$payload")")
  if [[ -z "$id" ]]; then
    id=$(id_by_slug "$(api_get '/admin/categories')" "$slug")
  fi
  printf '%s' "$id"
}

# 建商品；已存在则按 slug 复用，ACTIVATE=1 时把复用到的也补上架
ensure_product() {
  local slug="$1" payload="$2" id
  id=$(data_id "$(api_post /admin/products "$payload")")
  if [[ -z "$id" ]]; then
    id=$(id_by_slug "$(api_get "/admin/products?search=${slug}&page=1&page_size=50")" "$slug")
    if [[ -n "$id" && "$ACTIVATE" == "1" ]]; then
      api_patch "/admin/products/${id}" '{"is_active":true}' >/dev/null
    fi
  fi
  printf '%s' "$id"
}

# 取商品 SKU id：优先用创建响应，商品已存在时回查详情
sku_id_of() {
  local json="$1" product_id="${2:-}"
  local id=""
  if [[ -n "$json" ]]; then
    if [[ "$HAS_JQ" == "1" ]]; then
      id=$(printf '%s' "$json" | jq -r '.data.skus[0].id // empty' 2>/dev/null)
    else
      id=$(printf '%s' "$json" | sed -n 's/.*"skus":\[{"id":\([0-9]\{1,\}\).*/\1/p' | head -n1)
    fi
  fi
  if [[ -z "$id" && -n "$product_id" ]]; then
    local detail
    detail=$(api_get "/admin/products/${product_id}")
    if [[ "$HAS_JQ" == "1" ]]; then
      id=$(printf '%s' "$detail" | jq -r '.data.skus[0].id // empty' 2>/dev/null)
    else
      id=$(printf '%s' "$detail" | sed -n 's/.*"skus":\[{"id":\([0-9]\{1,\}\).*/\1/p' | head -n1)
    fi
  fi
  printf '%s' "$id"
}

if [[ "$ACTIVATE" == "1" ]]; then IS_ACTIVE=true; else IS_ACTIVE=false; fi

echo "== 分类 =="
CAT_AI_ID=$(ensure_category ai-subscriptions '{"slug":"ai-subscriptions","name":{"zh-CN":"AI 订阅服务","zh-TW":"AI 訂閱服務","en-US":"AI Subscriptions"},"sort_order":10}')
echo "ai-subscriptions id=${CAT_AI_ID:-?}"
CAT_GAME_ID=$(ensure_category game-topup '{"slug":"game-topup","name":{"zh-CN":"游戏充值","zh-TW":"遊戲儲值","en-US":"Game Top-up"},"sort_order":20}')
echo "game-topup id=${CAT_GAME_ID:-?}"
CAT_SVC_ID=$(ensure_category service-consult '{"slug":"service-consult","name":{"zh-CN":"人工服务","zh-TW":"人工服務","en-US":"Manual Service"},"sort_order":30}')
echo "service-consult id=${CAT_SVC_ID:-?}"

if [[ -z "${CAT_AI_ID:-}" ]]; then
  echo "分类创建/查询失败，中止。" >&2
  exit 1
fi

echo "== 商品（is_active=${IS_ACTIVE}）=="

P_AUTO_JSON=$(api_post /admin/products "{
  \"category_id\": ${CAT_AI_ID},
  \"slug\": \"demo-auto-card\",
  \"title\": {\"zh-CN\":\"示例·卡密自动发货\",\"zh-TW\":\"範例·卡密自動出貨\",\"en-US\":\"Demo · Auto-delivered card\"},
  \"description\": {\"zh-CN\":\"支付成功后自动发放卡密，用于验证发货主链路。\",\"zh-TW\":\"付款成功後自動發放卡密。\",\"en-US\":\"Auto-delivered after payment.\"},
  \"price_amount\": 9.90,
  \"fulfillment_type\": \"auto\",
  \"purchase_type\": \"member\",
  \"stock_display_mode\": \"exact\",
  \"skus\": [{\"sku_code\": \"DEMO-AUTO\", \"price_amount\": 9.90, \"is_active\": true}],
  \"is_active\": ${IS_ACTIVE},
  \"sort_order\": 10
}")
P_AUTO_ID=$(data_id "$P_AUTO_JSON")
if [[ -z "${P_AUTO_ID:-}" ]]; then
  P_AUTO_ID=$(id_by_slug "$(api_get '/admin/products?search=demo-auto-card&page=1&page_size=50')" demo-auto-card)
  if [[ -n "${P_AUTO_ID:-}" && "$ACTIVATE" == "1" ]]; then
    api_patch "/admin/products/${P_AUTO_ID}" '{"is_active":true}' >/dev/null
  fi
fi
SKU_AUTO_ID=$(sku_id_of "$P_AUTO_JSON" "${P_AUTO_ID:-}")
echo "demo-auto-card id=${P_AUTO_ID:-?} sku=${SKU_AUTO_ID:-?}"

P_MANUAL_ID=$(ensure_product demo-manual-service "{
  \"category_id\": ${CAT_AI_ID},
  \"slug\": \"demo-manual-service\",
  \"title\": {\"zh-CN\":\"示例·人工交付\",\"zh-TW\":\"範例·人工交付\",\"en-US\":\"Demo · Manual delivery\"},
  \"description\": {\"zh-CN\":\"支付后由管理员录入交付内容。\",\"zh-TW\":\"付款後由管理員錄入交付內容。\",\"en-US\":\"Delivered manually by an admin.\"},
  \"price_amount\": 29.90,
  \"fulfillment_type\": \"manual\",
  \"purchase_type\": \"member\",
  \"stock_display_mode\": \"exact\",
  \"manual_stock_total\": 10,
  \"skus\": [{\"sku_code\": \"DEMO-MANUAL\", \"price_amount\": 29.90, \"manual_stock_total\": 10, \"is_active\": true}],
  \"is_active\": ${IS_ACTIVE},
  \"sort_order\": 20
}")
echo "demo-manual-service id=${P_MANUAL_ID:-?}"

P_PLAN_ID=$(ensure_product demo-member-plan "{
  \"category_id\": ${CAT_AI_ID},
  \"slug\": \"demo-member-plan\",
  \"title\": {\"zh-CN\":\"示例·会员服务\",\"zh-TW\":\"範例·會員服務\",\"en-US\":\"Demo · Member plan\"},
  \"description\": {\"zh-CN\":\"会员/咨询类商品，人工交付。\",\"zh-TW\":\"會員／諮詢類商品，人工交付。\",\"en-US\":\"Member / consult plan, manual delivery.\"},
  \"price_amount\": 99.00,
  \"fulfillment_type\": \"manual\",
  \"purchase_type\": \"member\",
  \"stock_display_mode\": \"hidden\",
  \"manual_stock_total\": -1,
  \"skus\": [{\"sku_code\": \"DEMO-PLAN\", \"price_amount\": 99.00, \"manual_stock_total\": -1, \"is_active\": true}],
  \"is_active\": ${IS_ACTIVE},
  \"sort_order\": 30
}")
echo "demo-member-plan id=${P_PLAN_ID:-?}"

P_GUEST_ID=$(ensure_product demo-guest-trial "{
  \"category_id\": ${CAT_AI_ID},
  \"slug\": \"demo-guest-trial\",
  \"title\": {\"zh-CN\":\"示例·游客体验\",\"zh-TW\":\"範例·遊客體驗\",\"en-US\":\"Demo · Guest trial\"},
  \"description\": {\"zh-CN\":\"游客可下单的自动发货商品，用于验证游客链路。\",\"zh-TW\":\"遊客可下單的自動出貨商品。\",\"en-US\":\"Guest-checkout auto-delivered item.\"},
  \"price_amount\": 0.10,
  \"fulfillment_type\": \"auto\",
  \"purchase_type\": \"guest\",
  \"stock_display_mode\": \"exact\",
  \"skus\": [{\"sku_code\": \"DEMO-GUEST\", \"price_amount\": 0.10, \"is_active\": true}],
  \"is_active\": ${IS_ACTIVE},
  \"sort_order\": 40
}")
echo "demo-guest-trial id=${P_GUEST_ID:-?}"

if [[ -z "${P_AUTO_ID:-}" || -z "${SKU_AUTO_ID:-}" ]]; then
  echo "demo-auto-card 或它的 SKU 没拿到 id，跳过卡密导入（请在后台手动导入）" >&2
else
  echo "== 示例卡密（占位）=="
  # 生产 seed 上去的卡密会被客户真的买走并发放；本脚本全部为占位示例，
  # 真实卡密由运营在后台单独导入。
  CARD_RESP=$(api_post /admin/card-secrets/batch "{
    \"product_id\": ${P_AUTO_ID},
    \"sku_id\": ${SKU_AUTO_ID},
    \"secrets\": [\"DEMO-AUTO-0001-XXXXXXXX\",\"DEMO-AUTO-0002-XXXXXXXX\",\"DEMO-AUTO-0003-XXXXXXXX\"],
    \"batch_no\": \"DEMO-SEED-$(date +%Y%m%d%H%M%S)\",
    \"note\": \"seed 占位示例，验证后请删除\"
  }")
  echo "demo-auto-card 卡密：$(printf '%s' "$CARD_RESP" | head -c 200)"
fi

if [[ "$SKIP_CHANNEL" == "1" ]]; then
  echo "== 跳过支付渠道 =="
elif [[ -z "${EPAY_GATEWAY_URL:-}" || -z "${EPAY_MERCHANT_ID:-}" || -z "${EPAY_MERCHANT_KEY:-}" ]]; then
  echo "== 跳过支付渠道：未提供 EPAY_GATEWAY_URL / EPAY_MERCHANT_ID / EPAY_MERCHANT_KEY =="
  echo "  补齐后重跑本脚本即可（分类/商品已存在不会重复建）。"
else
  echo "== 支付渠道 =="
  CHANNEL=$(api_post /admin/payment-channels "{
    \"name\": \"支付宝\",
    \"provider_type\": \"epay\",
    \"channel_type\": \"alipay\",
    \"interaction_mode\": \"redirect\",
    \"config_json\": {
      \"gateway_url\": \"${EPAY_GATEWAY_URL}\",
      \"epay_version\": \"v1\",
      \"merchant_id\": \"${EPAY_MERCHANT_ID}\",
      \"merchant_key\": \"${EPAY_MERCHANT_KEY}\",
      \"notify_url\": \"${BASE_URL%/}/api/v1/payments/callback\",
      \"return_url\": \"${BASE_URL%/}/pay\"
    },
    \"is_active\": true,
    \"sort_order\": 10
  }")
  echo "渠道：$(printf '%s' "$CHANNEL" | head -c 240)"
fi

cat <<MSG

== 完成。请按 docs/seed-生产初始化.md §6 做只读验收：==
  curl -s "${API}/public/products?page=1&page_size=20"
  curl -s "${API}/public/config"
提醒：DEMO-* 卡密验证后请删除；真实卡密由运营在后台导入；商品默认 is_active=${IS_ACTIVE}，确认无误后再上架。
MSG
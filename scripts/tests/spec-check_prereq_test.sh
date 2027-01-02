#!/usr/bin/env bash
#
# scripts/spec-check.sh 的「前置缺失 → SKIP，不许判成缺陷」契约回归自测（item 1224）。
#
# 契约：判据的 PASS 依赖本地栈的播种/配置状态时，判定前必须自查前置；
#   前置缺失 → SKIP 且输出点名缺什么；前置满足 → 判据强度一字不改
#   （requires_totp=true 才 PASS，false 在「已绑定却不挑战」时仍 FAIL）。
#
# 不联网、不起服务：用假 curl（PATH 前置）按 URL 返回桩响应。
# 运行：bash scripts/tests/spec-check_prereq_test.sh
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$HERE/../.." && pwd)"
SCRIPT="$REPO_ROOT/scripts/spec-check.sh"
[ -f "$SCRIPT" ] || { echo "找不到 $SCRIPT" >&2; exit 1; }

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
fails=0
ok()  { printf 'ok   - %s\n' "$*"; }
bad() { printf 'FAIL - %s\n' "$*"; fails=$((fails+1)); }

# --- 假 curl：按 URL 返回桩响应（不联网）-------------------------------------

mkdir -p "$TMP/bin"
cat > "$TMP/bin/curl" <<'STUB'
#!/bin/sh
# spec-check 自测用假 curl：不联网，按 URL 返回桩响应。
url=""
want_code=0
is_search=0
for a in "$@"; do
  case "$a" in
    http://*|https://*) url="$a" ;;
    '%{http_code}') want_code=1 ;;
    search=*) is_search=1 ;;
  esac
done
code="000"
file=""
if [ "$is_search" = "1" ]; then
  case "$url" in
    */api/v1/public/products*) code=200; file="$FAKE_SEARCH_BODY" ;;
  esac
fi
if [ -z "$file" ]; then
case "$url" in
  */health) code="${FAKE_HEALTH_CODE:-200}" ;;
  */api/v1/admin/login) code=200; file="$FAKE_LOGIN_BODY" ;;
  */api/v1/auth/login) code=200; file="$FAKE_USER_LOGIN_BODY" ;;
  */api/v1/admin/2fa/status) code=200; file="$FAKE_STATUS_BODY" ;;
  */api/v1/admin/settings*) code=200; file="$FAKE_SETTINGS_BODY" ;;
  */api/v1/admin/member-levels/*) code=200; file="$FAKE_MEMBER_BODY" ;;
  */api/v1/public/config) code=200; file="$FAKE_CONFIG_BODY" ;;
  *search=*) code=200; file="$FAKE_SEARCH_BODY" ;;
  */api/v1/public/products*) code=200; file="$FAKE_PRODUCTS_BODY" ;;
  *://127.0.0.1:5173/*) code="${FAKE_USER_CODE:-000}" ;;
  *://127.0.0.1:5174/*) code="${FAKE_ADMIN_CODE:-000}" ;;
esac
fi
if [ "$want_code" = "1" ]; then
  printf '%s' "$code"
  exit 0
fi
if [ -n "$file" ] && [ -f "$file" ]; then
  cat "$file"
fi
exit 0
STUB
chmod +x "$TMP/bin/curl"

# --- 桩响应文件 --------------------------------------------------------------

body() { printf '%s' "$2" > "$TMP/$1"; printf '%s' "$TMP/$1"; }

# 未播种环境：超管存在但没绑定 TOTP；强制绑定策略开启（默认）。
LOGIN_UNBOUND="$(body login_unbound.json '{"status_code":0,"msg":"success","data":{"requires_totp":false,"token":"stub-jwt","user":{"id":1,"username":"admin"},"expires_at":"2030-01-01T00:00:00Z"}}')"
STATUS_UNBOUND="$(body status_unbound.json '{"status_code":0,"msg":"success","data":{"enabled":false,"recovery_codes_remaining":0,"recovery_codes_total":0}}')"
STATUS_BOUND="$(body status_bound.json '{"status_code":0,"msg":"success","data":{"enabled":true,"enabled_at":"2026-01-01T00:00:00Z","recovery_codes_remaining":8,"recovery_codes_total":8}}')"
SETTINGS_ON="$(body settings_on.json '{"status_code":0,"msg":"success","data":{"require_admin_2fa":true}}')"
SETTINGS_OFF="$(body settings_off.json '{"status_code":0,"msg":"success","data":{"require_admin_2fa":false}}')"
SETTINGS_MISSING="$(body settings_missing.json '{"status_code":0,"msg":"success","data":{}}')"
LOGIN_BOUND="$(body login_bound.json '{"status_code":0,"msg":"success","data":{"requires_totp":true,"challenge_token":"stub-challenge","challenge_expires_at":"2030-01-01T00:00:00Z"}}')"
LOGIN_CAPTCHA="$(body login_captcha.json '{"status_code":400,"msg":"请先完成验证码","data":{}}')"
LOGIN_401="$(body login_401.json '{"status_code":401,"msg":"邮箱或密码错误","data":{}}')"
USER_LOGIN_CAPTCHA="$(body user_login_captcha.json '{"status_code":400,"msg":"请先完成验证码","data":{}}')"
USER_LOGIN_OK="$(body user_login_ok.json '{"status_code":401,"msg":"邮箱或密码错误","data":{}}')"
MEMBER_403="$(body member_403.json '{"status_code":403,"msg":"没有权限执行该操作","data":{}}')"
MEMBER_OK="$(body member_ok.json '{"status_code":404,"msg":"会员等级不存在","data":{}}')"
CONFIG_EMPTY="$(body config_empty.json '{"status_code":0,"msg":"success","data":{"about":{},"legal":{},"contact":{}}}')"
CONFIG_WITH_CONTENT="$(body config_content.json '{"status_code":0,"msg":"success","data":{"about":{"introduction":{"zh-CN":"我们是谁"}},"legal":{},"contact":{}}}')"
PRODUCTS_EMPTY="$(body products_empty.json '{"status_code":0,"msg":"success","data":[],"pagination":{"total":0}}')"
PRODUCTS_SEEDED="$(body products_seeded.json '{"status_code":0,"msg":"success","data":[{"id":1}],"pagination":{"total":1}}')"
SEARCH_EMPTY="$(body search_empty.json '{"status_code":0,"msg":"success","data":[],"pagination":{"total":1}}')"

run_check() { # id -> 输出到 OUT，退出码 RC
  OUT="$(PATH="$TMP/bin:$PATH" \
    FAKE_LOGIN_BODY="$LOGIN_UNBOUND" \
    FAKE_STATUS_BODY="$STATUS_UNBOUND" \
    FAKE_SETTINGS_BODY="$SETTINGS_ON" \
    FAKE_USER_LOGIN_BODY="$USER_LOGIN_OK" \
    FAKE_MEMBER_BODY="$MEMBER_OK" \
    FAKE_CONFIG_BODY="$CONFIG_EMPTY" \
    FAKE_PRODUCTS_BODY="$PRODUCTS_EMPTY" \
    FAKE_SEARCH_BODY="$SEARCH_EMPTY" \
    bash "$SCRIPT" --only "$1" 2>&1)"
  RC=$?
}

# 1) 语法
if bash -n "$SCRIPT"; then ok "scripts/spec-check.sh 语法通过"; else bad "scripts/spec-check.sh 语法错误"; fi

# 2) 前置缺失（超管未绑定 TOTP）→ SKIP，且汇总 FAIL 0
run_check S-ADMINPAGES.J0.1
[ "$RC" -eq 0 ] && ok "前置缺失时退出码 0（无 FAIL）" || bad "前置缺失时期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J0\.1 .*SKIP' && ok "前置缺失时 §S-ADMINPAGES J0.1 判 SKIP" || bad "前置缺失时 J0.1 未判 SKIP：$OUT"
printf '%s\n' "$OUT" | grep -q '未绑定 TOTP' && ok "SKIP 原因点名缺「超管未绑定 TOTP」" || bad "SKIP 原因未点名缺 TOTP 绑定：$OUT"
printf '%s\n' "$OUT" | grep -q 'FAIL 0' && ok "前置缺失时汇总 FAIL 0" || bad "前置缺失时汇总不是 FAIL 0：$(printf '%s\n' "$OUT" | tail -n 3 | tr '\n' '|')"

# 3) 前置满足（超管已绑定 TOTP）→ 判据仍按原规则 PASS
OUT="$(PATH="$TMP/bin:$PATH" \
  FAKE_LOGIN_BODY="$LOGIN_BOUND" FAKE_STATUS_BODY="$STATUS_BOUND" \
  FAKE_SETTINGS_BODY="$SETTINGS_ON" FAKE_USER_LOGIN_BODY="$USER_LOGIN_OK" \
  FAKE_MEMBER_BODY="$MEMBER_OK" FAKE_CONFIG_BODY="$CONFIG_EMPTY" \
  FAKE_PRODUCTS_BODY="$PRODUCTS_EMPTY" \
  bash "$SCRIPT" --only S-ADMINPAGES.J0.1 2>&1)"; RC=$?
[ "$RC" -eq 0 ] && ok "前置满足时退出码 0" || bad "前置满足时期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J0\.1 .*PASS' && ok "前置满足时 J0.1 判 PASS（PASS 条件未降）" || bad "前置满足时 J0.1 未判 PASS：$OUT"

# 4) 已绑定 TOTP 却仍走非 2FA 登录 → 仍判 FAIL（强度未降）
OUT="$(PATH="$TMP/bin:$PATH" \
  FAKE_LOGIN_BODY="$LOGIN_UNBOUND" FAKE_STATUS_BODY="$STATUS_BOUND" \
  FAKE_SETTINGS_BODY="$SETTINGS_ON" FAKE_USER_LOGIN_BODY="$USER_LOGIN_OK" \
  FAKE_MEMBER_BODY="$MEMBER_OK" FAKE_CONFIG_BODY="$CONFIG_EMPTY" \
  FAKE_PRODUCTS_BODY="$PRODUCTS_EMPTY" \
  bash "$SCRIPT" --only S-ADMINPAGES.J0.1 2>&1)"; RC=$?
[ "$RC" -eq 1 ] && ok "已绑定却 requires_totp=false 时退出码 1（仍 FAIL）" || bad "该场景期望退出码 1，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J0\.1 .*FAIL' && ok "已绑定却 requires_totp=false 判 FAIL" || bad "该场景未判 FAIL：$OUT"
printf '%s\n' "$OUT" | grep -q 'FAIL 1' && ok "该场景汇总写明 FAIL 1" || bad "该场景汇总未写明 FAIL 1"

# 5) 强制绑定策略被显式关闭 → SKIP 并点名缺策略
OUT="$(PATH="$TMP/bin:$PATH" \
  FAKE_LOGIN_BODY="$LOGIN_UNBOUND" FAKE_STATUS_BODY="$STATUS_UNBOUND" \
  FAKE_SETTINGS_BODY="$SETTINGS_OFF" FAKE_USER_LOGIN_BODY="$USER_LOGIN_OK" \
  FAKE_MEMBER_BODY="$MEMBER_OK" FAKE_CONFIG_BODY="$CONFIG_EMPTY" \
  FAKE_PRODUCTS_BODY="$PRODUCTS_EMPTY" \
  bash "$SCRIPT" --only S-ADMINPAGES.J0.1 2>&1)"; RC=$?
[ "$RC" -eq 0 ] && ok "策略关闭时退出码 0（无 FAIL）" || bad "策略关闭时期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J0\.1 .*SKIP' && ok "策略关闭时 J0.1 判 SKIP" || bad "策略关闭时 J0.1 未判 SKIP：$OUT"
printf '%s\n' "$OUT" | grep -q 'require_admin_2fa=false' && ok "SKIP 原因点名缺「强制绑定 2FA 策略」" || bad "SKIP 原因未点名策略：$OUT"

# 6) 未显式配置策略（读得到但字段缺失）→ 后端缺省强制绑定 → 仍按「未绑定 TOTP」SKIP
OUT="$(PATH="$TMP/bin:$PATH" \
  FAKE_LOGIN_BODY="$LOGIN_UNBOUND" FAKE_STATUS_BODY="$STATUS_UNBOUND" \
  FAKE_SETTINGS_BODY="$SETTINGS_MISSING" FAKE_USER_LOGIN_BODY="$USER_LOGIN_OK" \
  FAKE_MEMBER_BODY="$MEMBER_OK" FAKE_CONFIG_BODY="$CONFIG_EMPTY" \
  FAKE_PRODUCTS_BODY="$PRODUCTS_EMPTY" \
  bash "$SCRIPT" --only S-ADMINPAGES.J0.1 2>&1)"; RC=$?
[ "$RC" -eq 0 ] && ok "策略未显式配置时退出码 0" || bad "策略未显式配置时期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J0\.1 .*SKIP' && ok "策略未显式配置时判 SKIP（缺 TOTP 绑定）" || bad "策略未显式配置时未判 SKIP：$OUT"

# 7) 登录启用验证码 → SKIP（不是响应异常）
OUT="$(PATH="$TMP/bin:$PATH" \
  FAKE_LOGIN_BODY="$LOGIN_CAPTCHA" FAKE_STATUS_BODY="$STATUS_UNBOUND" \
  FAKE_SETTINGS_BODY="$SETTINGS_ON" FAKE_USER_LOGIN_BODY="$USER_LOGIN_OK" \
  FAKE_MEMBER_BODY="$MEMBER_OK" FAKE_CONFIG_BODY="$CONFIG_EMPTY" \
  FAKE_PRODUCTS_BODY="$PRODUCTS_EMPTY" \
  bash "$SCRIPT" --only S-ADMINPAGES.J0.1 2>&1)"; RC=$?
[ "$RC" -eq 0 ] && ok "验证码拦截时退出码 0" || bad "验证码拦截时期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J0\.1 .*SKIP' && ok "验证码拦截时 J0.1 判 SKIP" || bad "验证码拦截时 J0.1 未判 SKIP：$OUT"
printf '%s\n' "$OUT" | grep -q '验证码' && ok "SKIP 原因点名验证码" || bad "SKIP 原因未点名验证码：$OUT"

# 8) 超管账号未播种 / 凭据不对（401）→ SKIP
OUT="$(PATH="$TMP/bin:$PATH" \
  FAKE_LOGIN_BODY="$LOGIN_401" FAKE_STATUS_BODY="$STATUS_UNBOUND" \
  FAKE_SETTINGS_BODY="$SETTINGS_ON" FAKE_USER_LOGIN_BODY="$USER_LOGIN_OK" \
  FAKE_MEMBER_BODY="$MEMBER_OK" FAKE_CONFIG_BODY="$CONFIG_EMPTY" \
  FAKE_PRODUCTS_BODY="$PRODUCTS_EMPTY" \
  bash "$SCRIPT" --only S-ADMINPAGES.J0.1 2>&1)"; RC=$?
[ "$RC" -eq 0 ] && ok "登录失败时退出码 0" || bad "登录失败时期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J0\.1 .*SKIP' && ok "登录失败时 J0.1 判 SKIP" || bad "登录失败时 J0.1 未判 SKIP：$OUT"

# 9) 前台登录启用验证码 → §S-STOREFRONT J1.4 判 SKIP（不冒充 FAIL）
OUT="$(PATH="$TMP/bin:$PATH" \
  FAKE_LOGIN_BODY="$LOGIN_UNBOUND" FAKE_STATUS_BODY="$STATUS_UNBOUND" \
  FAKE_SETTINGS_BODY="$SETTINGS_ON" FAKE_USER_LOGIN_BODY="$USER_LOGIN_CAPTCHA" \
  FAKE_MEMBER_BODY="$MEMBER_OK" FAKE_CONFIG_BODY="$CONFIG_EMPTY" \
  FAKE_PRODUCTS_BODY="$PRODUCTS_EMPTY" \
  bash "$SCRIPT" --only S-STOREFRONT.J1.4 2>&1)"; RC=$?
[ "$RC" -eq 0 ] && ok "验证码拦截时 STOREFRONT J1.4 退出码 0" || bad "验证码拦截时 J1.4 期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J1\.4 .*SKIP' && ok "验证码拦截时 STOREFRONT J1.4 判 SKIP" || bad "验证码拦截时 J1.4 未判 SKIP：$OUT"
printf '%s\n' "$OUT" | grep -q 'FAIL 0' && ok "验证码拦截时汇总 FAIL 0" || bad "验证码拦截时汇总不是 FAIL 0：$OUT"

# 10) 前台登录文案正常 → J1.4 仍按原判据 PASS（强度未降）
OUT="$(PATH="$TMP/bin:$PATH" \
  FAKE_LOGIN_BODY="$LOGIN_UNBOUND" FAKE_STATUS_BODY="$STATUS_UNBOUND" \
  FAKE_SETTINGS_BODY="$SETTINGS_ON" FAKE_USER_LOGIN_BODY="$USER_LOGIN_OK" \
  FAKE_MEMBER_BODY="$MEMBER_OK" FAKE_CONFIG_BODY="$CONFIG_EMPTY" \
  FAKE_PRODUCTS_BODY="$PRODUCTS_EMPTY" \
  bash "$SCRIPT" --only S-STOREFRONT.J1.4 2>&1)"; RC=$?
[ "$RC" -eq 0 ] && ok "登录文案正常时 J1.4 退出码 0" || bad "登录文案正常时 J1.4 期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J1\.4 .*PASS' && ok "登录文案正常时 J1.4 判 PASS（判据未降）" || bad "登录文案正常时 J1.4 未判 PASS：$OUT"

# 11) 后台 token 缺会员等级写权限（403）→ §S-ERRMSG J3 判 SKIP
OUT="$(PATH="$TMP/bin:$PATH" SPEC_ADMIN_TOKEN="stub-token" \
  FAKE_LOGIN_BODY="$LOGIN_UNBOUND" FAKE_STATUS_BODY="$STATUS_UNBOUND" \
  FAKE_SETTINGS_BODY="$SETTINGS_ON" FAKE_USER_LOGIN_BODY="$USER_LOGIN_OK" \
  FAKE_MEMBER_BODY="$MEMBER_403" FAKE_CONFIG_BODY="$CONFIG_EMPTY" \
  FAKE_PRODUCTS_BODY="$PRODUCTS_EMPTY" \
  bash "$SCRIPT" --only S-ERRMSG.J3 2>&1)"; RC=$?
[ "$RC" -eq 0 ] && ok "token 无写权限时 ERRMSG J3 退出码 0" || bad "token 无写权限时 J3 期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J3 .*SKIP' && ok "token 无写权限时 ERRMSG J3 判 SKIP" || bad "token 无写权限时 J3 未判 SKIP：$OUT"
printf '%s\n' "$OUT" | grep -q 'member-levels 写权限' && ok "SKIP 原因点名缺会员等级写权限" || bad "SKIP 原因未点名写权限：$OUT"

# 12) token 有权限 → ERRMSG J3 仍按原判据 PASS（强度未降）
OUT="$(PATH="$TMP/bin:$PATH" SPEC_ADMIN_TOKEN="stub-token" \
  FAKE_LOGIN_BODY="$LOGIN_UNBOUND" FAKE_STATUS_BODY="$STATUS_UNBOUND" \
  FAKE_SETTINGS_BODY="$SETTINGS_ON" FAKE_USER_LOGIN_BODY="$USER_LOGIN_OK" \
  FAKE_MEMBER_BODY="$MEMBER_OK" FAKE_CONFIG_BODY="$CONFIG_EMPTY" \
  FAKE_PRODUCTS_BODY="$PRODUCTS_EMPTY" \
  bash "$SCRIPT" --only S-ERRMSG.J3 2>&1)"; RC=$?
[ "$RC" -eq 0 ] && ok "token 有权限时 ERRMSG J3 退出码 0" || bad "token 有权限时 J3 期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J3 .*PASS' && ok "token 有权限时 ERRMSG J3 判 PASS（判据未降）" || bad "token 有权限时 J3 未判 PASS：$OUT"

# 13) 本地栈已配置站内容 → §S-STOREFRONT J6 空态判据 SKIP（前置不满足）
OUT="$(PATH="$TMP/bin:$PATH" FAKE_USER_CODE=200 \
  FAKE_LOGIN_BODY="$LOGIN_UNBOUND" FAKE_STATUS_BODY="$STATUS_UNBOUND" \
  FAKE_SETTINGS_BODY="$SETTINGS_ON" FAKE_USER_LOGIN_BODY="$USER_LOGIN_OK" \
  FAKE_MEMBER_BODY="$MEMBER_OK" FAKE_CONFIG_BODY="$CONFIG_WITH_CONTENT" \
  FAKE_PRODUCTS_BODY="$PRODUCTS_EMPTY" \
  bash "$SCRIPT" --only S-STOREFRONT.J6 2>&1)"; RC=$?
[ "$RC" -eq 0 ] && ok "已配置站内容时 STOREFRONT J6 退出码 0" || bad "已配置站内容时 J6 期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J6 .*SKIP' && ok "已配置站内容时 STOREFRONT J6 判 SKIP" || bad "已配置站内容时 J6 未判 SKIP：$OUT"
printf '%s\n' "$OUT" | grep -q '已配置站内容' && ok "SKIP 原因点名站内容已配置" || bad "SKIP 原因未点名站内容：$OUT"

# 15) 无种子商品 → §S-STOREFRONT J2.4 空集真值判 SKIP（与 J3.5/J5 口径一致）
OUT="$(PATH="$TMP/bin:$PATH" \
  FAKE_LOGIN_BODY="$LOGIN_UNBOUND" FAKE_STATUS_BODY="$STATUS_UNBOUND" \
  FAKE_SETTINGS_BODY="$SETTINGS_ON" FAKE_USER_LOGIN_BODY="$USER_LOGIN_OK" \
  FAKE_MEMBER_BODY="$MEMBER_OK" FAKE_CONFIG_BODY="$CONFIG_EMPTY" \
  FAKE_PRODUCTS_BODY="$PRODUCTS_EMPTY" FAKE_SEARCH_BODY="$SEARCH_EMPTY" \
  bash "$SCRIPT" --only S-STOREFRONT.J2.4 2>&1)"; RC=$?
[ "$RC" -eq 0 ] && ok "无种子商品时 STOREFRONT J2.4 退出码 0" || bad "无种子商品时 J2.4 期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J2\.4 .*SKIP' && ok "无种子商品时 STOREFRONT J2.4 判 SKIP" || bad "无种子商品时 J2.4 未判 SKIP：$OUT"
printf '%s\n' "$OUT" | grep -q '无种子商品' && ok "SKIP 原因点名无种子商品" || bad "SKIP 原因未点名无种子商品：$OUT"

# 16) 有种子商品 → J2.4 仍按原判据 PASS（强度未降）
OUT="$(PATH="$TMP/bin:$PATH" \
  FAKE_LOGIN_BODY="$LOGIN_UNBOUND" FAKE_STATUS_BODY="$STATUS_UNBOUND" \
  FAKE_SETTINGS_BODY="$SETTINGS_ON" FAKE_USER_LOGIN_BODY="$USER_LOGIN_OK" \
  FAKE_MEMBER_BODY="$MEMBER_OK" FAKE_CONFIG_BODY="$CONFIG_EMPTY" \
  FAKE_PRODUCTS_BODY="$PRODUCTS_SEEDED" FAKE_SEARCH_BODY="$SEARCH_EMPTY" \
  bash "$SCRIPT" --only S-STOREFRONT.J2.4 2>&1)"; RC=$?
[ "$RC" -eq 0 ] && ok "有种子商品时 STOREFRONT J2.4 退出码 0" || bad "有种子商品时 J2.4 期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J2\.4 .*PASS' && ok "有种子商品时 STOREFRONT J2.4 判 PASS（判据未降）" || bad "有种子商品时 J2.4 未判 PASS：$OUT"

# 17) 无 auto 交付商品 → §S-STOREFRONT J4.3 判 SKIP（不把种子缺 auto 商品当成实现缺陷）
OUT="$(PATH="$TMP/bin:$PATH" \
  FAKE_LOGIN_BODY="$LOGIN_UNBOUND" FAKE_STATUS_BODY="$STATUS_UNBOUND" \
  FAKE_SETTINGS_BODY="$SETTINGS_ON" FAKE_USER_LOGIN_BODY="$USER_LOGIN_OK" \
  FAKE_MEMBER_BODY="$MEMBER_OK" FAKE_CONFIG_BODY="$CONFIG_EMPTY" \
  FAKE_PRODUCTS_BODY="$PRODUCTS_SEEDED" FAKE_SEARCH_BODY="$SEARCH_EMPTY" \
  bash "$SCRIPT" --only S-STOREFRONT.J4.3 2>&1)"; RC=$?
[ "$RC" -eq 0 ] && ok "无 auto 商品时 STOREFRONT J4.3 退出码 0" || bad "无 auto 商品时 J4.3 期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J4\.3 .*SKIP' && ok "无 auto 商品时 STOREFRONT J4.3 判 SKIP" || bad "无 auto 商品时 J4.3 未判 SKIP：$OUT"
printf '%s\n' "$OUT" | grep -q '无 fulfillment_type=auto' && ok "SKIP 原因点名缺 auto 交付商品" || bad "SKIP 原因未点名缺 auto 商品：$OUT"

# 14) 后台会话失效被重定向到登录页 → §S-ADMIN404 J3 判 SKIP（静态守卫：判据含该分支）
if grep -q "'/login' in path" "$SCRIPT" && grep -q "'/forbidden' in path" "$SCRIPT"; then
  ok "ADMIN404 J3 含登录页/无权限页 → SKIP 分支"
else
  bad "ADMIN404 J3 缺少登录页/无权限页 → SKIP 分支"
fi

printf '\n'
if [ "$fails" -eq 0 ]; then echo "ALL PASSED"; exit 0; else echo "$fails FAILED"; exit 1; fi

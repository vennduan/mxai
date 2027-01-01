#!/usr/bin/env bash
#
# mxai 站内容整改脚本（只改 site_config，不碰商品 / 订单 / 卡密）。
#
# 目的：把「站名品牌 / 联系方式 / 隐私政策 / 服务条款 / 页脚链接（ICP 备案号）」
#       这几处站内容一次性写进 settings 表的 site_config 设置项。
#
# 设计约束（与 docs/站内容整改清单-2026-12-25.md 一致）：
#   * 默认 dry-run：只打印将要写入的 diff，不发任何写请求。
#   * --apply 才写；--apply 且无 --yes 时要求交互确认（确认词 APPLY）。
#   * fail-closed：目标值缺失 / 为空 / 是占位符 / 联系方式格式不合法 ⇒ 直接退出（码 3），
#     绝不写入空字符串、默认值或占位符。
#   * 幂等：合并后的值与现值相同 ⇒ 打印「无变化」并退出 0，不发写请求。
#   * 回退：写入前把原值快照成一份可直接 PUT 的回退载荷，并打印回退命令。
#
# 用法：
#   scripts/apply-site-remediation.sh --base-url https://aisubs.xyz \
#       --token "$ADMIN_TOKEN" --values scripts/site-remediation.values.json
#   scripts/apply-site-remediation.sh --base-url ... --token ... --values ... --apply --yes
#
#   下面的 --base-url 示例按现主域 aisubs.xyz 写（旧主域已过期，2027-01-01 现读公网 DNS 解析失败；商城主域 2026-12-25 起为 `aisubs.xyz`）。
#
# 参数：
#   --base-url URL        站点根地址（必填），例：https://aisubs.xyz
#   --token TOKEN         管理员 JWT（必填），建议用环境变量传入，别写进命令行历史
#   --values FILE         目标值 JSON（必填），结构见 scripts/site-remediation.values.example.json
#                         （可选顶层键 about：放联系邮箱等关于页文案，如 about.contact.text.zh-CN）
#   --apply               真正写入；不给就是 dry-run
#   --yes                 跳过交互确认（自动化用）
#   --backup-dir DIR      备份目录（默认：values 文件同级目录下的 site-remediation-backups/）
#   --skip-section NAME   显式豁免某个变更点（可重复）：brand / contact / legal / footer_links
#   -h|--help             打印用法
#
# 退出码：
#   0  成功（dry-run 完成 / 已写入 / 无变化）
#   2  用法错误（参数缺失、缺 curl/jq、读不到文件）
#   3  目标值不合法（fail-closed，未写入任何东西）
#   4  接口调用失败（HTTP 错误 / 返回码非 0）
#   5  管理员尚未绑定两步验证（2FA/TOTP）：请先绑定后重试（未写入任何东西）
#
# 依赖：bash、curl、jq。

set -uo pipefail

VERSION="0.2.0"

BASE_URL=""
TOKEN=""
VALUES_FILE=""
APPLY=0
ASSUME_YES=0
BACKUP_DIR=""
SKIP_SECTIONS=()

usage() {
  awk 'NR==1{next} /^#/{sub(/^# ?/,""); print; next} {exit}' "$0"
  exit 2
}

# ---- 参数解析 --------------------------------------------------------------
while [ $# -gt 0 ]; do
  case "$1" in
    --base-url) BASE_URL="${2:-}"; shift 2 ;;
    --base-url=*) BASE_URL="${1#*=}"; shift ;;
    --token) TOKEN="${2:-}"; shift 2 ;;
    --token=*) TOKEN="${1#*=}"; shift ;;
    --values) VALUES_FILE="${2:-}"; shift 2 ;;
    --values=*) VALUES_FILE="${1#*=}"; shift ;;
    --backup-dir) BACKUP_DIR="${2:-}"; shift 2 ;;
    --backup-dir=*) BACKUP_DIR="${1#*=}"; shift ;;
    --skip-section) SKIP_SECTIONS+=("${2:-}"); shift 2 ;;
    --skip-section=*) SKIP_SECTIONS+=("${1#*=}"); shift ;;
    --apply) APPLY=1; shift ;;
    --yes) ASSUME_YES=1; shift ;;
    -h|--help) usage ;;
    *) echo "未知参数: $1" >&2; echo "用 --help 看用法" >&2; exit 2 ;;
  esac
done

[ -n "$BASE_URL" ] || { echo "缺少 --base-url" >&2; exit 2; }
[ -n "$TOKEN" ] || { echo "缺少 --token" >&2; exit 2; }
[ -n "$VALUES_FILE" ] || { echo "缺少 --values" >&2; exit 2; }
[ -f "$VALUES_FILE" ] || { echo "读不到 values 文件: $VALUES_FILE" >&2; exit 2; }

command -v curl >/dev/null 2>&1 || { echo "缺少 curl" >&2; exit 2; }
command -v jq   >/dev/null 2>&1 || { echo "缺少 jq（合并与 diff 都要用）" >&2; exit 2; }

BASE_URL="${BASE_URL%/}"
API="${BASE_URL}/api/v1"

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT
RESP_BODY="$TMP_DIR/resp.json"
RESP_STATUS=""

# ---- 工具函数 --------------------------------------------------------------

# api_request METHOD PATH [PAYLOAD_FILE]
#   响应体写到 $RESP_BODY，HTTP 状态码写到 $RESP_STATUS。
api_request() {
  local method="$1" path="$2" payload="${3:-}" status
  local args=(--silent --show-error --request "$method" "${API}${path}"
              --header "Authorization: Bearer ${TOKEN}"
              --header "Content-Type: application/json; charset=utf-8")
  [ -n "$payload" ] && args+=(--data-binary "@${payload}")
  status="$(curl "${args[@]}" --output "$RESP_BODY" --write-out '%{http_code}')"
  RESP_STATUS="$status"
  return 0
}

# ok_response FILE —— 响应体是否是 status_code==0 的成功信封
ok_response() {
  jq -e '.status_code == 0' "$1" >/dev/null 2>&1
}

# is_2fa_gate FILE —— 响应体是否是「超管尚未绑定两步验证」这道闸门的机器码信封
#   真实后端对本闸门返回的是 HTTP 200 + 信封 {status_code:403, data.code:"admin_2fa_binding_required"}，
#   不能当成普通接口失败（退出码 4）处理，否则运维会误判成脚本/站点坏了。
is_2fa_gate() {
  jq -e '.status_code == 403 and ((.data.code // "") == "admin_2fa_binding_required")' "$1" >/dev/null 2>&1
}

report_2fa_gate() {
  {
    echo "检测到超级管理员尚未绑定两步验证（2FA/TOTP），后端拒绝了本次请求（未写入任何东西）。"
    echo "请先在后台完成两步验证绑定，再重试本脚本："
    echo "  GET  /api/v1/admin/2fa/status   —— 查看绑定状态"
    echo "  POST /api/v1/admin/2fa/setup    —— 获取 secret 与 otpauth URL"
    echo "  POST /api/v1/admin/2fa/enable   —— 用验证器生成的 6 位码完成绑定"
    echo "（绑定后用新 token 重新登录一次更稳妥；解绑会使已签发的 token 立即失效。）"
  } >&2
}

# ---- 读取现值 --------------------------------------------------------------
CURRENT_VALUE="$TMP_DIR/current_value.json"

api_request GET '/admin/settings?key=site_config'
if ! ok_response "$RESP_BODY"; then
  if is_2fa_gate "$RESP_BODY"; then
    report_2fa_gate
    exit 5
  fi
  echo "读取 site_config 失败（HTTP $RESP_STATUS）：$(jq -r '.msg // "响应不是合法 JSON"' "$RESP_BODY" 2>/dev/null)" >&2
  exit 4
fi
jq '.data // {}' "$RESP_BODY" > "$CURRENT_VALUE"

# 记录原始状态：.data 为空对象 ⇒ 该 key 原本「无行」（item 939/917 实读的基线）。
# 这决定了回退能否真正复原原状：PUT 只清值，不会删除这一行。
ORIGINAL_EMPTY=0
jq -e 'type == "object" and length == 0' "$CURRENT_VALUE" >/dev/null 2>&1 && ORIGINAL_EMPTY=1

# ---- 校验目标值（fail-closed）---------------------------------------------
if ! jq -e 'type == "object"' "$VALUES_FILE" >/dev/null 2>&1; then
  echo "values 文件必须是一个 JSON 对象" >&2
  exit 3
fi

# 0) 顶层键白名单：brand / contact / legal / footer_links 必填，about 可选（用来放联系邮箱等关于页文案）。
#    多了别的键（例如误把说明文字写进来）会被后端原样存进 site_config，必须在写之前拦掉。
UNKNOWN_KEYS="$(jq -r 'keys[] | select(. != "brand" and . != "contact" and . != "legal" and . != "footer_links" and . != "about")' "$VALUES_FILE" 2>/dev/null)"
if [ -n "$UNKNOWN_KEYS" ]; then
  echo "values 文件里有未知顶层键（拒绝写入，退出码 3）：" >&2
  printf '  %s\n' "$UNKNOWN_KEYS" >&2
  echo "  —— 只允许 brand / contact / legal / footer_links（以及可选的 about）。" >&2
  exit 3
fi

# 1) 所有字符串叶子必须非空、且不能是占位符。
INVALID="$(jq -r '
  [ paths(scalars) as $p
    | (getpath($p)) as $v
    | select(($v|type) == "string")
    | select(($v | gsub("[[:space:]]"; "")) == "" or ($v | test("REPLACE_ME|待主人给|待定|TODO|\\{\\{")))
    | ($p | map(if type == "number" then "[" + (.|tostring) + "]" else "." + . end) | join("") | ltrimstr("."))
  ] | .[]' "$VALUES_FILE" 2>/dev/null)"

if [ -n "$INVALID" ]; then
  echo "目标值不合法（拒绝写入，退出码 3）：" >&2
  printf '  %s\n' "$INVALID" >&2
  echo "  —— 这些路径的值为空或仍是占位符。请把主人给的值填进去再跑。" >&2
  exit 3
fi

# 2) 联系方式链接格式校验（与后端 internal/shared/contactlink 同一套规则）。
TELEGRAM="$(jq -r '.contact.telegram // ""' "$VALUES_FILE")"
WHATSAPP="$(jq -r '.contact.whatsapp // ""' "$VALUES_FILE")"
if [ -n "$TELEGRAM" ] && ! printf '%s' "$TELEGRAM" | grep -qE '^(https://t\.me/|https://telegram\.me/|tg://)'; then
  echo "contact.telegram 不是合法 Telegram 链接（需 https://t.me/ 或 https://telegram.me/ 或 tg:// 开头）" >&2
  exit 3
fi
if [ -n "$WHATSAPP" ] && ! printf '%s' "$WHATSAPP" | grep -qE '^(https://wa\.me/|https://api\.whatsapp\.com/)'; then
  echo "contact.whatsapp 不是合法 WhatsApp 链接（需 https://wa.me/ 或 https://api.whatsapp.com/ 开头）" >&2
  exit 3
fi

# 3) 变更点完整性：默认 5 个变更点都要给齐；--skip-section 可显式豁免。
section_skipped() {
  local name="$1" s
  for s in ${SKIP_SECTIONS[@]+"${SKIP_SECTIONS[@]}"}; do
    [ "$s" = "$name" ] && return 0
  done
  return 1
}

MISSING=""
check_section() { # $1 = 变更点名
  section_skipped "$1" && return 0
  case "$1" in
    brand)
      jq -e '.brand.site_name | type == "string" and length > 0' "$VALUES_FILE" >/dev/null 2>&1 \
        || MISSING="$MISSING brand.site_name" ;;
    contact)
      jq -e '(.contact.telegram | type == "string" and length > 0) and (.contact.whatsapp | type == "string" and length > 0)' "$VALUES_FILE" >/dev/null 2>&1 \
        || MISSING="$MISSING contact.telegram/contact.whatsapp" ;;
    legal)
      jq -e '(.legal.terms["zh-CN"] | type == "string" and length > 0)
             and (.legal.terms["zh-TW"] | type == "string" and length > 0)
             and (.legal.terms["en-US"] | type == "string" and length > 0)
             and (.legal.privacy["zh-CN"] | type == "string" and length > 0)
             and (.legal.privacy["zh-TW"] | type == "string" and length > 0)
             and (.legal.privacy["en-US"] | type == "string" and length > 0)' "$VALUES_FILE" >/dev/null 2>&1 \
        || MISSING="$MISSING legal.terms/legal.privacy（三语都要给）" ;;
    footer_links)
      jq -e '(.footer_links | type == "array" and length > 0)
             and all(.footer_links[]; (.name | type == "string" and length > 0) and (.url | type == "string" and length > 0))' "$VALUES_FILE" >/dev/null 2>&1 \
        || MISSING="$MISSING footer_links（至少一条，name 与 url 都要有）" ;;
  esac
}

for sec in brand contact legal footer_links; do check_section "$sec"; done

if [ -n "$MISSING" ]; then
  echo "以下变更点没给齐（拒绝写入，退出码 3）：$MISSING" >&2
  echo "  —— 要么把值补齐，要么显式加 --skip-section <变更点>（会在输出里留痕）。" >&2
  exit 3
fi

# ---- 合并（深度合并；数组整体替换）-----------------------------------------
MERGED="$TMP_DIR/merged.json"
jq -s '.[0] * .[1]' "$CURRENT_VALUE" "$VALUES_FILE" > "$MERGED"

# ---- diff（叶子级；数组逐项比）--------------------------------------------
DIFF_JSON="$(jq -n --slurpfile a "$CURRENT_VALUE" --slurpfile b "$MERGED" '
  def diff($a; $b; $pfx):
    if ($a|type) != ($b|type) then [{path: ($pfx|join(".")), keys: $pfx, old: $a, new: $b}]
    elif ($a|type) == "object" then
      ((($a|keys) + ($b|keys)) | unique) | map(
        . as $k
        | ($pfx + [$k]) as $nk
        | if ($a|has($k)) and ($b|has($k)) then diff($a[$k]; $b[$k]; $nk)
          elif ($b|has($k)) then [{path: ($nk|join(".")), keys: $nk, old: null, new: $b[$k]}]
          else [{path: ($nk|join(".")), keys: $nk, old: $a[$k], new: null}]
          end
      ) | add // []
    elif ($a|type) == "array" then
      (if (($a|length) == ($b|length)) then
        [ range(0; ($a|length)) as $i | diff($a[$i]; $b[$i]; ($pfx + [$i])) ] | add // []
       else [{path: ($pfx|join(".")), keys: $pfx, old: $a, new: $b}]
       end)
    else (if $a == $b then [] else [{path: ($pfx|join(".")), keys: $pfx, old: $a, new: $b}] end)
    end;
  diff($a[0]; $b[0]; [])
')"

DIFF_COUNT="$(printf '%s' "$DIFF_JSON" | jq 'length')"

echo "== mxai 站内容整改（脚本版本 $VERSION）=="
echo "目标实例: $BASE_URL"
if [ "$APPLY" -eq 1 ]; then echo "模式: apply（会写）"; else echo "模式: dry-run（只读，不写）"; fi
if [ "${#SKIP_SECTIONS[@]}" -gt 0 ]; then echo "豁免的变更点: ${SKIP_SECTIONS[*]}"; fi
echo ""

if [ "$DIFF_COUNT" -eq 0 ]; then
  echo "无变化：现值与目标值一致，不写入（幂等）。"
  exit 0
fi

echo "将要写入的变更（$DIFF_COUNT 处）："
printf '%s' "$DIFF_JSON" | jq -r '.[] | "· \(.path)\n    现值: \(.old|tojson)\n    目标: \(.new|tojson)"'
echo ""

if [ "$APPLY" -ne 1 ]; then
  echo "dry-run 结束：未写入任何内容。确认上面的 diff 无误后加 --apply 重跑。"
  exit 0
fi

# ---- 写入前确认 ------------------------------------------------------------
if [ "$ASSUME_YES" -ne 1 ]; then
  if [ ! -t 0 ]; then
    echo "非交互环境必须显式加 --yes 才会写入（拒绝在无人值守下改站内容）。" >&2
    exit 2
  fi
  printf '确认写入请输入 APPLY（其他任何输入都会退出）：'
  read -r CONFIRM
  [ "$CONFIRM" = "APPLY" ] || { echo "已取消，未写入。" >&2; exit 1; }
fi

# ---- 备份（回退载荷）------------------------------------------------------
if [ -z "$BACKUP_DIR" ]; then
  BACKUP_DIR="$(cd "$(dirname "$VALUES_FILE")" && pwd)/site-remediation-backups"
fi
mkdir -p "$BACKUP_DIR"
STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
BACKUP_FILE="${BACKUP_DIR}/site_config-${STAMP}.rollback.json"

jq -n --slurpfile v "$CURRENT_VALUE" '{key: "site_config", value: $v[0]}' > "$BACKUP_FILE"

# 在备份旁落一份 meta，明确记录「原状态」：这是判断能否真正复原的关键信息。
# 回退载荷（.rollback.json）本身保持纯 {key,value} 结构，可直接 PUT，不掺入额外字段。
META_FILE="${BACKUP_FILE%.json}.meta.json"
if [ "$ORIGINAL_EMPTY" -eq 1 ]; then
  ORIGINAL_STATE="empty"
  ORIGINAL_STATE_ZH="无行（site_config 原本不存在）"
else
  ORIGINAL_STATE="present"
  ORIGINAL_STATE_ZH="有行"
fi
jq -n --arg state "$ORIGINAL_STATE" --arg state_zh "$ORIGINAL_STATE_ZH" \
  '{original_state: $state, original_state_zh: $state_zh}' > "$META_FILE"

echo "已备份原值: $BACKUP_FILE"
echo "原状态: $ORIGINAL_STATE_ZH （记录在 $META_FILE）"
echo "回退命令（把 \$ADMIN_TOKEN 换成你原来的 token）："
echo "  curl -sS -X PUT '${API}/admin/settings' \\"
echo "    -H 'Authorization: Bearer \$ADMIN_TOKEN' \\"
echo "    -H 'Content-Type: application/json; charset=utf-8' \\"
echo "    --data-binary @'${BACKUP_FILE}'"
if [ "$ORIGINAL_EMPTY" -eq 1 ]; then
  echo "回退说明：回退只清值、不删行；本次回退会把各段清成默认骨架（行仍存在）。"
  echo "  真正复原「无行」需删行 —— 后端没有删除设置项的接口，只能 DB 操作。"
else
  echo "回退说明：回退只清值、不删行；会把各段覆盖回备份时的值，行本身不变。"
fi
echo ""

# ---- 写入 ------------------------------------------------------------------
PAYLOAD="$TMP_DIR/payload.json"
jq -n --slurpfile v "$MERGED" '{key: "site_config", value: $v[0]}' > "$PAYLOAD"

api_request PUT '/admin/settings' "$PAYLOAD"
if ! ok_response "$RESP_BODY"; then
  if is_2fa_gate "$RESP_BODY"; then
    report_2fa_gate
    exit 5
  fi
  echo "写入失败（HTTP $RESP_STATUS）：$(jq -r '.msg // "响应不是合法 JSON"' "$RESP_BODY" 2>/dev/null)" >&2
  echo "原值已备份，可用上面的回退命令还原。" >&2
  exit 4
fi

echo "写入完成：site_config 已更新（$DIFF_COUNT 处变更）。"

# ---- 写入后核对 ------------------------------------------------------------
api_request GET '/admin/settings?key=site_config'
if ok_response "$RESP_BODY"; then
  jq '.data // {}' "$RESP_BODY" > "$TMP_DIR/stored_value.json"
  printf '%s' "$DIFF_JSON" > "$TMP_DIR/diff.json"
  # 叶子级核对：把每条 diff 的「目标子树」下钻成叶子，只用目标里出现过的叶子去比读回值。
  # 这样后端归一化补出来的键（brand 的 site_icon/site_logo/site_url/site_description 等）不会造成误报。
  VERIFY="$(jq -n --slurpfile s "$TMP_DIR/stored_value.json" --slurpfile d "$TMP_DIR/diff.json" '
    def leaves($v; $pfx):
      if ($v|type) == "object" then
        if ($v|length) == 0 then [{keys: $pfx, new: $v}]
        else [ $v | to_entries[] | leaves(.value; ($pfx + [.key])) ] end
      elif ($v|type) == "array" then
        if ($v|length) == 0 then [{keys: $pfx, new: $v}]
        else [ range(0; ($v|length)) as $i | leaves($v[$i]; ($pfx + [$i])) ] end
      else [{keys: $pfx, new: $v}] end;
    [ $d[0][] | . as $e | leaves($e.new; $e.keys)[] ] as $leaves
    | $leaves
    | map(. as $l
          | { path: ($l.keys | map(if type == "number" then "[" + (tostring) + "]" else "." + . end) | join("") | ltrimstr(".")),
              ok: (($s[0] | getpath($l.keys)) == $l.new) })
  ' 2>/dev/null)"
  BAD_COUNT="$(printf '%s' "$VERIFY" | jq '[.[] | select(.ok == false)] | length' 2>/dev/null)"
  [ -n "$BAD_COUNT" ] || BAD_COUNT=0
  if [ "$BAD_COUNT" -eq 0 ]; then
    echo "写入后核对：全部变更项与目标值一致。"
  else
    echo "写入后核对：有 $BAD_COUNT 项与目标值不一致（后端归一化可能改写了值），请人工看一眼：" >&2
    printf '%s' "$VERIFY" | jq -r '.[] | select(.ok == false) | "  ✗ \(.path)"' >&2
  fi
  echo "验收读法：前台 ${BASE_URL}/terms 与 ${BASE_URL}/privacy 看正文；${BASE_URL}/api/v1/public/config 看 brand.site_name / contact / legal / footer_links。"
fi

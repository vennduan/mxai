#!/usr/bin/env bash
#
# scripts/deploy-preflight.sh 的回归测试（item 909）。
# 不联网：全部用 --offline，只验证本地判定逻辑与退出码。
# 运行：bash scripts/tests/deploy-preflight_test.sh
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$HERE/../.." && pwd)"
SCRIPT="$REPO_ROOT/scripts/deploy-preflight.sh"
[ -f "$SCRIPT" ] || { echo "找不到 $SCRIPT" >&2; exit 1; }

PY_BIN=""
for cand in python python3; do
  if command -v "$cand" >/dev/null 2>&1 && "$cand" -c 'import sys; sys.exit(0 if sys.version_info[0]==3 else 1)' >/dev/null 2>&1; then
    PY_BIN="$cand"; break
  fi
done
[ -n "$PY_BIN" ] || { echo "找不到 python3（无法运行）" >&2; exit 1; }

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
fails=0
ok()   { printf 'ok   - %s\n' "$*"; }
bad()  { printf 'FAIL - %s\n' "$*"; fails=$((fails+1)); }

# 生成一份「齐全」的 config.yml：release + 三个强密钥 + 非默认 admin_path + 完整白名单
mkcopy() { # $1=目标文件
  cat > "$1" <<'YAML'
app:
  secret_key: 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
server:
  host: 0.0.0.0
  port: 8080
  mode: release
  trusted_proxies:
    - 127.0.0.1/32
log:
  dir: ""
database:
  driver: sqlite
  dsn: ./db/dujiao.db
  pool:
    max_open_conns: 1
    max_idle_conns: 1
jwt:
  secret: fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210
user_jwt:
  secret: aaaabbbbccccddddeeeeffff00001111aaaabbbbccccddddeeeeffff00001111
queue:
  enabled: true
  concurrency: 10
  queues:
    critical: 6
    default: 3
upload:
  max_size: 10485760
  allowed_types:
    - image/jpeg
    - image/png
  allowed_extensions:
    - .jpg
    - .png
web:
  admin_path: "/mx-console-7f3a"
YAML
}

# 1) 缺 --config ⇒ 退出码 2
if bash "$SCRIPT" >/dev/null 2>&1; then bad "缺 --config 应退出 2"; else
  rc=$?; [ "$rc" -eq 2 ] && ok "缺 --config 返回 2" || bad "缺 --config 退出码=$rc（期望 2）"
fi

# 2) 读不到的 config ⇒ 退出码 2
if bash "$SCRIPT" --config "$TMP/nope.yml" >/dev/null 2>&1; then bad "读不到 config 应退出 2"; else
  rc=$?; [ "$rc" -eq 2 ] && ok "读不到 config 返回 2" || bad "读不到 config 退出码=$rc（期望 2）"
fi

# 3) 齐全配置 ⇒ 退出码 0
mkcopy "$TMP/good.yml"
if bash "$SCRIPT" --config "$TMP/good.yml" --offline >"$TMP/good.out" 2>&1; then
  ok "齐全配置通过（退出 0）"
else
  bad "齐全配置应通过；实际退出 $?"
fi
grep -q '结果: 通过' "$TMP/good.out" && ok "齐全配置输出「通过」" || bad "齐全配置缺少「通过」结论"

# 4) upload 白名单显式置空 ⇒ FAIL 且退出 1
mkcopy "$TMP/emptyround.yml"
# 把 allowed_types/allowed_extensions 换成空列表
"$PY_BIN" - "$TMP/emptyround.yml" <<'PY'
import sys,re
p=sys.argv[1]; s=open(p,encoding='utf-8').read()
s=re.sub(r"  allowed_types:\n(?:    - .*\n)+","  allowed_types: []\n",s)
s=re.sub(r"  allowed_extensions:\n(?:    - .*\n)+","  allowed_extensions: []\n",s)
open(p,'w',encoding='utf-8').write(s)
PY
if bash "$SCRIPT" --config "$TMP/emptyround.yml" --offline >"$TMP/empty.out" 2>&1; then
  bad "白名单置空应阻断（退出 1）"
else
  rc=$?; [ "$rc" -eq 1 ] && ok "白名单置空阻断并返回 1" || bad "白名单置空退出码=$rc（期望 1）"
fi
grep -q '显式置空' "$TMP/empty.out" && ok "白名单置空输出指明原因" || bad "白名单置空输出未指明原因"

# 5) debug 模式 ⇒ FAIL 且退出 1
mkcopy "$TMP/debug.yml"
sed -i 's/^  mode: release$/  mode: debug/' "$TMP/debug.yml"
if bash "$SCRIPT" --config "$TMP/debug.yml" --offline >/dev/null 2>&1; then
  bad "debug 模式应阻断"
else
  rc=$?; [ "$rc" -eq 1 ] && ok "debug 模式阻断并返回 1" || bad "debug 模式退出码=$rc（期望 1）"
fi

# 6) 未知顶层键 ⇒ WARN（不阻断）
mkcopy "$TMP/unknown.yml"
printf 'totally_unknown_section:\n  foo: 1\n' >> "$TMP/unknown.yml"
if bash "$SCRIPT" --config "$TMP/unknown.yml" --offline >"$TMP/unknown.out" 2>&1; then
  grep -q '不认识的顶层键' "$TMP/unknown.out" && ok "未知顶层键产出 WARN 且不阻断" || bad "未知顶层键应有 WARN"
else
  bad "未知顶层键不应阻断"
fi

# 7) CRLF 版 config.yml ⇒ 行尾 \r 不得带进数值（不得产生「非整数」假 FAIL）
#    注意：Git Bash(MSYS) 的 awk 读文件时会把 \r 当行尾吃掉，所以这条用例在
#    Windows 上恒绿；真正卡住回归的是 Linux（gawk 保留 \r）。
mkcopy "$TMP/crlf.yml"
"$PY_BIN" - "$TMP/crlf.yml" <<'PY'
import sys
p=sys.argv[1]
s=open(p,encoding='utf-8',newline=None).read()
open(p,'w',encoding='utf-8',newline='\r\n').write(s)
PY
if bash "$SCRIPT" --config "$TMP/crlf.yml" --offline >"$TMP/crlf.out" 2>&1; then
  ok "CRLF 配置通过（退出 0）"
else
  bad "CRLF 配置应通过；实际退出 $?"
fi
if grep -q '非整数' "$TMP/crlf.out"; then
  bad "CRLF 配置出现「非整数」误判（行尾 \\r 带进了数值）"
  grep '非整数' "$TMP/crlf.out" | sed 's/^/      /'
else
  ok "CRLF 配置没有「非整数」误判"
fi
if grep -q '为空列表' "$TMP/crlf.out"; then
  bad "CRLF 配置出现白名单「为空列表」误判"
else
  ok "CRLF 配置没有白名单「为空列表」误判"
fi

# 8) MXAI_ 前缀回落：只有 MXAI_* 三把强密钥（走 --env-file），config.yml 里对应键为空
#    ⇒ 预检不再报密钥 FAIL（退出 0）。docker-compose.yml 就是用 MXAI_ 前缀注入这三把密钥的。
SECRET_ENV_CLEAR="APP_SECRET_KEY JWT_SECRET USER_JWT_SECRET MXAI_APP_SECRET_KEY MXAI_JWT_SECRET MXAI_USER_JWT_SECRET"
run_clean() { # 用 env -u 清掉可能污染的环境变量后再跑脚本
  local args=()
  local v
  for v in $SECRET_ENV_CLEAR; do args+=(-u "$v"); done
  env "${args[@]}" bash "$SCRIPT" "$@"
}
mkcopy_blank_secrets() { # $1=目标文件：把三把密钥的 config.yml 取值置空
  mkcopy "$1"
  sed -i -E 's/^(  secret_key:).*/\1/; s/^(  secret:).*/\1/' "$1"
}
S1='a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2'
S2='b1c2d3e4f5a6b1c2d3e4f5a6b1c2d3e4f5a6b1c2d3e4f5a6b1c2d3e4f5a6b1c2'
S3='c1d2e3f4a5b6c1d2e3f4a5b6c1d2e3f4a5b6c1d2e3f4a5b6c1d2e3f4a5b6c1d2'

mkcopy_blank_secrets "$TMP/nosecret.yml"
cat > "$TMP/prefix.env" <<EOF
MXAI_APP_SECRET_KEY=$S1
MXAI_JWT_SECRET=$S2
MXAI_USER_JWT_SECRET=$S3
EOF
if run_clean --config "$TMP/nosecret.yml" --env-file "$TMP/prefix.env" --offline >"$TMP/prefix.out" 2>&1; then
  ok "仅 MXAI_ 前缀密钥（config.yml 为空）通过（退出 0）"
else
  bad "仅 MXAI_ 前缀密钥应通过；实际退出 $?"
  grep -E '\[FAIL\]' "$TMP/prefix.out" | sed 's/^/      /'
fi
if grep -qE '\[FAIL\].*(secret|密钥)' "$TMP/prefix.out"; then
  bad "仅 MXAI_ 前缀密钥时仍出现密钥 FAIL"
  grep -E '\[FAIL\]' "$TMP/prefix.out" | sed 's/^/      /'
else
  ok "仅 MXAI_ 前缀密钥时没有密钥 FAIL"
fi
grep -q '取值来源：MXAI_APP_SECRET_KEY' "$TMP/prefix.out" && ok "app 密钥取值来源标记为 MXAI_APP_SECRET_KEY" || bad "app 密钥取值来源未标记为 MXAI_APP_SECRET_KEY"

# 9) 只有无前缀 APP_SECRET_KEY（无 MXAI_）⇒ 仍通过（旧行为不回归）
mkcopy_blank_secrets "$TMP/plainonly.yml"
cat > "$TMP/plain.env" <<EOF
APP_SECRET_KEY=$S1
JWT_SECRET=$S2
USER_JWT_SECRET=$S3
EOF
if run_clean --config "$TMP/plainonly.yml" --env-file "$TMP/plain.env" --offline >"$TMP/plain.out" 2>&1; then
  ok "仅无前缀密钥通过（退出 0）"
else
  bad "仅无前缀密钥应通过；实际退出 $?"
  grep -E '\[FAIL\]' "$TMP/plain.out" | sed 's/^/      /'
fi
grep -q '取值来源：APP_SECRET_KEY' "$TMP/plain.out" && ok "app 密钥取值来源标记为 APP_SECRET_KEY" || bad "app 密钥取值来源未标记为 APP_SECRET_KEY"

# 10) 无前缀优先：两者都设且值不同 ⇒ 用无前缀那个
#     证法：给 MXAI_ 前缀放一把**弱**密钥。若实现错误地优先前缀，就会报「过弱」FAIL；
#     现在无前缀优先 ⇒ 取无前缀的强密钥 ⇒ 通过。
mkcopy_blank_secrets "$TMP/both.yml"
cat > "$TMP/both.env" <<EOF
APP_SECRET_KEY=$S1
MXAI_APP_SECRET_KEY=change-me-in-production
JWT_SECRET=$S2
MXAI_JWT_SECRET=change-me-in-production
USER_JWT_SECRET=$S3
MXAI_USER_JWT_SECRET=change-me-in-production
EOF
if run_clean --config "$TMP/both.yml" --env-file "$TMP/both.env" --offline >"$TMP/both.out" 2>&1; then
  ok "无前缀与 MXAI_ 同时存在时无前缀优先（退出 0）"
else
  bad "无前缀与 MXAI_ 同时存在时应当无前缀优先；实际退出 $?"
  grep -E '\[FAIL\]' "$TMP/both.out" | sed 's/^/      /'
fi
if grep -qE '\[FAIL\].*(过弱|为空)' "$TMP/both.out"; then
  bad "无前缀优先判定不成立（前缀的弱密钥被当成了生效值）"
  grep -E '\[FAIL\]' "$TMP/both.out" | sed 's/^/      /'
else
  ok "无前缀优先：未使用 MXAI_ 前缀的弱密钥"
fi
grep -q '取值来源：APP_SECRET_KEY' "$TMP/both.out" && ok "两者同时存在时取值来源仍是 APP_SECRET_KEY" || bad "两者同时存在时取值来源不是 APP_SECRET_KEY"

# 11) 三把密钥全缺（config.yml 空 + 环境无）⇒ 仍 FAIL（退出 1）
mkcopy_blank_secrets "$TMP/allmissing.yml"
if run_clean --config "$TMP/allmissing.yml" --offline >"$TMP/allmissing.out" 2>&1; then
  bad "缺三把密钥应阻断"
else
  rc=$?; [ "$rc" -eq 1 ] && ok "缺三把密钥阻断并返回 1" || bad "缺三把密钥退出码=$rc（期望 1）"
fi
grep -qE '\[FAIL\].*为空' "$TMP/allmissing.out" && ok "缺密钥时输出指明「为空」" || bad "缺密钥时输出未指明「为空」"

printf '\n'
if [ "$fails" -eq 0 ]; then echo "ALL PASSED"; exit 0; else echo "$fails FAILED"; exit 1; fi

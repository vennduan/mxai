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
if "$SCRIPT" >/dev/null 2>&1; then bad "缺 --config 应退出 2"; else
  rc=$?; [ "$rc" -eq 2 ] && ok "缺 --config 返回 2" || bad "缺 --config 退出码=$rc（期望 2）"
fi

# 2) 读不到的 config ⇒ 退出码 2
if "$SCRIPT" --config "$TMP/nope.yml" >/dev/null 2>&1; then bad "读不到 config 应退出 2"; else
  rc=$?; [ "$rc" -eq 2 ] && ok "读不到 config 返回 2" || bad "读不到 config 退出码=$rc（期望 2）"
fi

# 3) 齐全配置 ⇒ 退出码 0
mkcopy "$TMP/good.yml"
if "$SCRIPT" --config "$TMP/good.yml" --offline >"$TMP/good.out" 2>&1; then
  ok "齐全配置通过（退出 0）"
else
  bad "齐全配置应通过；实际退出 $?"
fi
grep -q '结果: 通过' "$TMP/good.out" && ok "齐全配置输出「通过」" || bad "齐全配置缺少「通过」结论"

# 4) upload 白名单显式置空 ⇒ FAIL 且退出 1
mkcopy "$TMP/emptyround.yml"
# 把 allowed_types/allowed_extensions 换成空列表
python - "$TMP/emptyround.yml" <<'PY'
import sys,re
p=sys.argv[1]; s=open(p,encoding='utf-8').read()
s=re.sub(r"  allowed_types:\n(?:    - .*\n)+","  allowed_types: []\n",s)
s=re.sub(r"  allowed_extensions:\n(?:    - .*\n)+","  allowed_extensions: []\n",s)
open(p,'w',encoding='utf-8').write(s)
PY
if "$SCRIPT" --config "$TMP/emptyround.yml" --offline >"$TMP/empty.out" 2>&1; then
  bad "白名单置空应阻断（退出 1）"
else
  rc=$?; [ "$rc" -eq 1 ] && ok "白名单置空阻断并返回 1" || bad "白名单置空退出码=$rc（期望 1）"
fi
grep -q '显式置空' "$TMP/empty.out" && ok "白名单置空输出指明原因" || bad "白名单置空输出未指明原因"

# 5) debug 模式 ⇒ FAIL 且退出 1
mkcopy "$TMP/debug.yml"
sed -i 's/^  mode: release$/  mode: debug/' "$TMP/debug.yml"
if "$SCRIPT" --config "$TMP/debug.yml" --offline >/dev/null 2>&1; then
  bad "debug 模式应阻断"
else
  rc=$?; [ "$rc" -eq 1 ] && ok "debug 模式阻断并返回 1" || bad "debug 模式退出码=$rc（期望 1）"
fi

# 6) 未知顶层键 ⇒ WARN（不阻断）
mkcopy "$TMP/unknown.yml"
printf 'totally_unknown_section:\n  foo: 1\n' >> "$TMP/unknown.yml"
if "$SCRIPT" --config "$TMP/unknown.yml" --offline >"$TMP/unknown.out" 2>&1; then
  grep -q '不认识的顶层键' "$TMP/unknown.out" && ok "未知顶层键产出 WARN 且不阻断" || bad "未知顶层键应有 WARN"
else
  bad "未知顶层键不应阻断"
fi

# 7) CRLF 版 config.yml ⇒ 行尾 \r 不得带进数值（不得产生「非整数」假 FAIL）
#    注意：Git Bash(MSYS) 的 awk 读文件时会把 \r 当行尾吃掉，所以这条用例在
#    Windows 上恒绿；真正卡住回归的是 Linux（gawk 保留 \r）。
mkcopy "$TMP/crlf.yml"
python - "$TMP/crlf.yml" <<'PY'
import sys
p=sys.argv[1]
s=open(p,encoding='utf-8',newline=None).read()
open(p,'w',encoding='utf-8',newline='\r\n').write(s)
PY
if "$SCRIPT" --config "$TMP/crlf.yml" --offline >"$TMP/crlf.out" 2>&1; then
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

printf '\n'
if [ "$fails" -eq 0 ]; then echo "ALL PASSED"; exit 0; else echo "$fails FAILED"; exit 1; fi

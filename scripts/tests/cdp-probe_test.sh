#!/usr/bin/env bash
#
# scripts/cdp-probe.mjs 的离线自测（零依赖、不联网、不起 Chrome）。
#
# 覆盖 item 1229 新增的探针能力里「不需要浏览器就能验」的部分：
#   - 探针仍是零依赖 ESM，语法通过；
#   - plan 解析（--url / --viewport / --samples / --plan-file）与新增步骤/拦截字段不破坏既有用法；
#   - 拦截规则归一化与匹配（urlContains + method 精确匹配）；
#   - CLI 缺 --url / plan 非法 → 退出码 3 且输出 JSON 错误（供 spec-check 判「读数不足 → SKIP」）。
#
# 运行：bash scripts/tests/cdp-probe_test.sh
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$HERE/../.." && pwd)"
PROBE="$REPO_ROOT/scripts/cdp-probe.mjs"

fails=0
ok()  { printf 'ok   - %s\n' "$*"; }
bad() { printf 'FAIL - %s\n' "$*"; fails=$((fails+1)); }

[ -f "$PROBE" ] || { echo "找不到 $PROBE" >&2; exit 1; }

if ! command -v node >/dev/null 2>&1; then
  echo "SKIP: node 缺失，cdp-probe 自测跳过（不误报 FAIL）"
  echo "ALL PASSED"
  exit 0
fi

# 1) 语法
if node --check "$PROBE" >/dev/null 2>&1; then ok "cdp-probe.mjs 语法通过"; else bad "cdp-probe.mjs 语法错误"; fi

# 2) 纯函数：plan 解析 + 拦截规则归一化/匹配
# 注意：在仓库根用相对路径 import —— Git Bash 下 /m/... 这类 POSIX 路径不是合法的
# file:// URL（node 跑在 Windows 上），命令行路径参数则会被 MSYS 自动转换。
OUT="$(cd "$REPO_ROOT" && node --input-type=module -e "
import { buildPlan, parseArgs, normalizeIntercept, matchIntercept } from './scripts/cdp-probe.mjs';
const a = parseArgs(['node','cdp-probe.mjs','--url','http://127.0.0.1:5173/','--viewport','390x844','--mobile','--dpr','2','--samples','2','--sample-expr','document.title']);
const p = buildPlan(a);
const rules = normalizeIntercept([
  {urlContains:'/api/v1/public/products', method:'GET', action:'fail'},
  {urlContains:'/api/x', action:{status:200, body:'{}'}},
  {urlContains:'/api/y'},
]);
const hit1 = matchIntercept(rules,'GET','http://127.0.0.1:5173/api/v1/public/products?page=1');
const hit2 = matchIntercept(rules,'POST','http://127.0.0.1:5173/api/v1/public/products');
const hit3 = matchIntercept(rules,'GET','http://127.0.0.1:5173/api/x');
const hit4 = matchIntercept(rules,'GET','http://127.0.0.1:5173/api/z');
const res = {
  url: p.url,
  vw: p.viewport && p.viewport.width, vh: p.viewport && p.viewport.height,
  dsf: p.viewport && p.viewport.deviceScaleFactor, mobile: p.viewport && p.viewport.mobile,
  samples: p.samples && p.samples.count, sampleExpr: p.samples && p.samples.expr,
  rules: rules.length,
  r0: rules[0].action, r1: typeof rules[1].action, r2: rules[2].action,
  hit1: !!hit1, hit2: !!hit2, hit3: !!hit3, hit4: !!hit4,
};
console.log(JSON.stringify(res));
" 2>&1)"
if printf '%s' "$OUT" | grep -q '"url":"http://127.0.0.1:5173/"'; then
  ok "parseArgs/buildPlan 解析 --url"
else bad "parseArgs/buildPlan 解析 --url 失败：$OUT"; fi
if printf '%s' "$OUT" | grep -q '"vw":390.*"vh":844.*"dsf":2.*"mobile":true'; then
  ok "buildPlan 解析 --viewport/--mobile/--dpr（390x844@2, mobile）"
else bad "buildPlan 视口解析失败：$OUT"; fi
if printf '%s' "$OUT" | grep -q '"samples":2'; then
  ok "buildPlan 解析 --samples/--sample-expr（向后兼容 #183 既有用法）"
else bad "buildPlan samples 解析失败：$OUT"; fi
if printf '%s' "$OUT" | grep -q '"rules":3'; then
  ok "normalizeIntercept 归一化 3 条规则"
else bad "normalizeIntercept 规则数不对：$OUT"; fi
if printf '%s' "$OUT" | grep -q '"hit1":true.*"hit2":false.*"hit3":true.*"hit4":false'; then
  ok "matchIntercept：urlContains 命中、method 不符不命中、fulfill 规则命中、未覆盖 url 不命中"
else bad "matchIntercept 匹配结果不对：$OUT"; fi

# 3) CLI：缺 --url → 退出码 3 + JSON 错误
OUT="$(node "$PROBE" 2>&1)"; RC=$?
if [ "$RC" = "3" ] && printf '%s' "$OUT" | grep -q '"probe_ok":false'; then
  ok "缺 --url 时退出码 3 并输出 JSON 错误（供判据判 SKIP）"
else bad "缺 --url 时应退出 3（实际 $RC）：$OUT"; fi

# 4) CLI：plan 文件非法 JSON → 退出码 3
TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT
printf '{not json' > "$TMP/bad.json"
OUT="$(node "$PROBE" --plan-file "$TMP/bad.json" 2>&1)"; RC=$?
if [ "$RC" = "3" ] && printf '%s' "$OUT" | grep -q '"probe_ok":false'; then
  ok "plan 文件非法 JSON 时退出码 3 并输出 JSON 错误"
else bad "plan 非法 JSON 时应退出 3（实际 $RC）：$OUT"; fi

# 5) CLI：plan 文件无 url → 退出码 3
printf '{"settleMs":100}' > "$TMP/nourl.json"
OUT="$(node "$PROBE" --plan-file "$TMP/nourl.json" 2>&1)"; RC=$?
if [ "$RC" = "3" ] && printf '%s' "$OUT" | grep -q '"probe_ok":false'; then
  ok "plan 文件无 url 时退出码 3 并输出 JSON 错误"
else bad "plan 无 url 时应退出 3（实际 $RC）：$OUT"; fi

printf '\n'
if [ "$fails" -eq 0 ]; then echo "ALL PASSED"; exit 0; else echo "$fails FAILED"; exit 1; fi

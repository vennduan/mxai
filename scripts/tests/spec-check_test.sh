#!/usr/bin/env bash
#
# scripts/spec-check.sh 的离线自测。
# 不联网、不起服务：验证「真实判据 PASS」「故意破坏的判据 FAIL 且总退出码非 0」
# 「B 类 / 缺工具判 SKIP 且不影响退出码」。
# 运行：bash scripts/tests/spec-check_test.sh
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

run() { # 输出到 $OUT，返回脚本退出码
  OUT="$("$@" 2>&1)"; RC=$?
}

# 1) 语法
if bash -n "$SCRIPT"; then ok "scripts/spec-check.sh 语法通过"; else bad "scripts/spec-check.sh 语法错误"; fi

# 2) 真实判据 PASS（§S-ADMIN404.J1：仓内 grep，不依赖 node_modules）
run bash "$SCRIPT" --only S-ADMIN404.J1
[ "$RC" -eq 0 ] && ok "真实判据 PASS 时退出码 0" || bad "真实判据 PASS 时期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -q '§S-ADMIN404' && ok "输出包含节号 §S-ADMIN404" || bad "输出缺少节号 §S-ADMIN404"
printf '%s\n' "$OUT" | grep -qE 'J1 +路由表存在 catch-all +PASS' && ok "J1 判定为 PASS" || bad "J1 未判定为 PASS"
printf '%s\n' "$OUT" | grep -q 'PASS 1   FAIL 0   SKIP 0' && ok "汇总为 PASS 1 / FAIL 0 / SKIP 0" || bad "汇总数字不符：$(printf '%s\n' "$OUT" | tail -n 3 | tr '\n' '|')"
printf '%s\n' "$OUT" | grep -q '总退出码：0' && ok "输出总退出码 0" || bad "输出未写总退出码 0"
printf '%s\n' "$OUT" | grep -q '后端端口: 选定=http://127.0.0.1:[0-9]*' && ok "启动提示打印后端端口选定结果" || bad "启动提示未打印后端端口选定结果"

# 3) 故意破坏的判据判 FAIL，总退出码非 0（真实判据自身失败，无注入钩子）
BROKEN="$TMP/broken-repo"
mkdir -p "$BROKEN/scripts" "$BROKEN/frontend/admin/src/router"
cp "$SCRIPT" "$BROKEN/scripts/spec-check.sh"
# 写一个没有 catch-all 的路由表：§S-ADMIN404.J1 的 grep -c 会得到 0
printf 'const routes = [{ path: "/", component: () => import("x") }]\nexport default routes\n' \
  > "$BROKEN/frontend/admin/src/router/index.ts"

run bash "$BROKEN/scripts/spec-check.sh" --only S-ADMIN404.J1
[ "$RC" -eq 1 ] && ok "故意破坏的判据使总退出码非 0（=1）" || bad "故意破坏的判据应退出 1，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J1 +路由表存在 catch-all +FAIL' && ok "故意破坏的判据被判 FAIL" || bad "故意破坏的判据未判 FAIL"
printf '%s\n' "$OUT" | grep -q 'FAIL 1' && ok "汇总写明 FAIL 1" || bad "汇总未写明 FAIL 1"
printf '%s\n' "$OUT" | grep -q '总退出码：1' && ok "输出总退出码 1" || bad "输出未写总退出码 1"

# 4) 失败注入钩子同样判 FAIL（供自测 / 回归）
OUT="$(SPEC_CHECK_FORCE_FAIL="S-ADMIN404.J1" bash "$SCRIPT" --only S-ADMIN404.J1 2>&1)"; RC=$?
[ "$RC" -eq 1 ] && printf '%s\n' "$OUT" | grep -q 'SPEC_CHECK_FORCE_FAIL' \
  && ok "SPEC_CHECK_FORCE_FAIL 注入判 FAIL 且退出 1" \
  || bad "失败注入钩子未生效（退出 $RC）"

# 5) B 类（生产走查）判 SKIP，不影响退出码，说明里写明 127.0.0.1
run bash "$SCRIPT" --only S-PRODWALK.J1
[ "$RC" -eq 0 ] && ok "B 类 SKIP 不导致非 0 退出" || bad "B 类 SKIP 时期望退出 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J1 +生产基线读数.*SKIP' && ok "§S-PRODWALK.J1 判 SKIP" || bad "§S-PRODWALK.J1 未判 SKIP"
printf '%s\n' "$OUT" | grep -q '127\.0\.0\.1' && ok "SKIP 原因写明只允许 127.0.0.1" || bad "SKIP 原因未写 127.0.0.1"
printf '%s\n' "$OUT" | grep -q 'FAIL 0' && ok "SKIP 计入汇总且 FAIL 0" || bad "SKIP 时汇总不是 FAIL 0"

# 6) 缺 node_modules 的相关判据判 SKIP 而不是 FAIL
run bash "$BROKEN/scripts/spec-check.sh" --only S-ADMINVALIDATE.J3
[ "$RC" -eq 0 ] && ok "缺 node_modules 时退出码为 0（不误报 FAIL）" || bad "缺 node_modules 时退出 $RC（期望 0）"
printf '%s\n' "$OUT" | grep -qE 'J3 +单测锁死.*SKIP' && ok "缺 node_modules 的 vitest 判据判 SKIP" || bad "缺 node_modules 的 vitest 判据未判 SKIP"
printf '%s\n' "$OUT" | grep -q 'node_modules' && ok "SKIP 原因点名 node_modules" || bad "SKIP 原因未点名 node_modules"

# 7) SPEC_BACKEND 探测逻辑（不联网：stub http_code + curl）
# 7a) 8080 可达：优先选 8080（仓库口径）
out="$(env -u SPEC_BACKEND RESULT_PORT="http://127.0.0.1:8080" bash -c '
  source "$1"; PORT="$2"
  have() { [ "$1" = curl ]; }
  curl() { local last=""; for a in "$@"; do last="$a"; done
    case "${last}" in "http://127.0.0.1:8080/health"|"http://127.0.0.1:8081/health") printf 200 ;; *) printf 000 ;; esac; }
  resolve_backend; printf "%s|%s\n" "$SPEC_BACKEND" "$SPEC_BACKEND_SOURCE"
' _ "$SCRIPT" "http://127.0.0.1:8080")"
[ "${out%%|*}" = "http://127.0.0.1:8080" ] && ok "探测：8080/8081 都可达时优先 8080" || bad "探测：应优先 8080，实际 $out"
# 7b) 仅 8081 可达：选 8081（兼容历史端口）
out="$(env -u SPEC_BACKEND bash -c '
  source "$1"
  have() { [ "$1" = curl ]; }
  curl() { local last=""; for a in "$@"; do last="$a"; done
    case "${last}" in "http://127.0.0.1:8081/health") printf 200 ;; *) printf 000 ;; esac; }
  resolve_backend; printf "%s|%s\n" "$SPEC_BACKEND" "$SPEC_BACKEND_SOURCE"
' _ "$SCRIPT")"
[ "${out%%|*}" = "http://127.0.0.1:8081" ] && ok "探测：仅 8081 可达时选 8081" || bad "探测：仅 8081 可达时应选 8081，实际 $out"
# 7c) 都不可达：回落默认 8080
out="$(env -u SPEC_BACKEND bash -c '
  source "$1"
  have() { [ "$1" = curl ]; }
  curl() { printf 000; }
  resolve_backend; printf "%s|%s\n" "$SPEC_BACKEND" "$SPEC_BACKEND_SOURCE"
' _ "$SCRIPT")"
[ "${out%%|*}" = "http://127.0.0.1:8080" ] && ok "探测：都不可达时回落默认 8080" || bad "探测：都不可达时应回落 8080，实际 $out"
# 7d) 显式 SPEC_BACKEND 优先，不被探测覆盖
out="$(SPEC_BACKEND="http://127.0.0.1:9999" bash -c '
  source "$1"
  have() { [ "$1" = curl ]; }
  curl() { printf 200; }
  resolve_backend; printf "%s|%s\n" "$SPEC_BACKEND" "$SPEC_BACKEND_SOURCE"
' _ "$SCRIPT")"
[ "${out%%|*}" = "http://127.0.0.1:9999" ] && ok "探测：显式 SPEC_BACKEND 原样保留" || bad "探测：显式 SPEC_BACKEND 被覆盖，实际 $out"

# 8) 前置缺失 → SKIP 契约自测（item 1224；独立脚本，这里再跑一遍让 CI 覆盖到）
# CI 的 "Run spec-check self-tests" 步骤只列了本文件与其余两个自测，
# 故由本文件转调新自测，避免新回归只在本地跑。
PREREQ_TEST="$REPO_ROOT/scripts/tests/spec-check_prereq_test.sh"
if [ -f "$PREREQ_TEST" ]; then
  OUT="$(bash "$PREREQ_TEST" 2>&1)"; RC=$?
  [ "$RC" -eq 0 ] && ok "前置缺失 → SKIP 契约自测通过（spec-check_prereq_test.sh）" \
    || bad "spec-check_prereq_test.sh 退出码 $RC：$(printf '%s\n' "$OUT" | tail -n 5 | tr '\n' '|')"
  printf '%s\n' "$OUT" | grep -q 'ALL PASSED' && ok "前置缺失 → SKIP 契约自测输出 ALL PASSED" \
    || bad "spec-check_prereq_test.sh 未输出 ALL PASSED"
else
  bad "缺少 scripts/tests/spec-check_prereq_test.sh"
fi

# 9) §S-SRCSET J4 变异证据判据的契约自测（item 1226）
# CI 的 "Run spec-check self-tests" 步骤只列了本文件与其余两个自测，
# 故由本文件转调新自测，避免新回归只在本地跑。
J4_TEST="$REPO_ROOT/scripts/tests/spec-check_srcset_j4_test.sh"
if [ -f "$J4_TEST" ]; then
  OUT="$(bash "$J4_TEST" 2>&1)"; RC=$?
  [ "$RC" -eq 0 ] && ok "§S-SRCSET J4 变异证据契约自测通过（spec-check_srcset_j4_test.sh）" \
    || bad "spec-check_srcset_j4_test.sh 退出码 $RC：$(printf '%s\n' "$OUT" | tail -n 5 | tr '\n' '|')"
  printf '%s\n' "$OUT" | grep -q 'ALL PASSED' && ok "§S-SRCSET J4 自测输出 ALL PASSED" \
    || bad "spec-check_srcset_j4_test.sh 未输出 ALL PASSED"
else
  bad "缺少 scripts/tests/spec-check_srcset_j4_test.sh"
fi

# 10) CDP 探针自测（item 1229：探针扩成多页场景）
# CI 的 "Run spec-check self-tests" 步骤只列了本文件与其余两个自测，
# 故由本文件转调新自测，避免新回归只在本地跑。
PROBE_TEST="$REPO_ROOT/scripts/tests/cdp-probe_test.sh"
if [ -f "$PROBE_TEST" ]; then
  OUT="$(bash "$PROBE_TEST" 2>&1)"; RC=$?
  [ "$RC" -eq 0 ] && ok "CDP 探针自测通过（cdp-probe_test.sh）" \
    || bad "cdp-probe_test.sh 退出码 $RC：$(printf '%s\n' "$OUT" | tail -n 5 | tr '\n' '|')"
  printf '%s\n' "$OUT" | grep -q 'ALL PASSED' && ok "CDP 探针自测输出 ALL PASSED" \
    || bad "cdp-probe_test.sh 未输出 ALL PASSED"
else
  bad "缺少 scripts/tests/cdp-probe_test.sh"
fi

printf '\n'
if [ "$fails" -eq 0 ]; then echo "ALL PASSED"; exit 0; else echo "$fails FAILED"; exit 1; fi

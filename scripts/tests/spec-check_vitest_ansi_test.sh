#!/usr/bin/env bash
#
# scripts/spec-check.sh 里 vitest 判据的变异式自测。
#
# 背景：vitest 在 TTY / CI=true 下会给输出加 ANSI 颜色码，
# 而脚本原本按裸文本匹配 "Test Files 1 passed"，导致「用例其实全过」被误判成 FAIL。
#
# 这里构造三份 vitest 输出喂给同一套判定逻辑，要求：
#   带 ANSI 的输出 → PASS
#   不带 ANSI 的输出 → PASS
#   坏输出（Test Files 不是 1 passed）→ FAIL
# 外加：剥码前后对勾计数必须一致（剥码只删转义序列，不许删用例标记）。
#
# 运行：bash scripts/tests/spec-check_vitest_ansi_test.sh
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

CASE_NAME="示例本身能通过校验（一键填入后不会立刻变红）"

# --- 三份 vitest 输出 ---------------------------------------------------------
# 带码：计数行与用例名两侧都夹 ANSI 转义序列（vitest verbose reporter 的真实形态）
ANSI_OUT="$TMP/vitest-ansi.txt"
{
  printf ' \033[2m Test Files \033[22m \033[1m\033[32m1 passed\033[39m\033[22m\033[90m (1)\033[39m\n'
  printf ' \033[2m      Tests \033[22m \033[1m\033[32m25 passed\033[39m\033[22m\033[90m (25)\033[39m\n'
  printf ' \033[32m✓\033[39m src/utils/manualFormSchema.test.ts > buildManualFormExample > \033[2m示例本身能通过校验（一键填入后不会立刻变红）\033[22m 1ms\n'
} > "$ANSI_OUT"

# 无码：同样内容，不带转义序列
PLAIN_OUT="$TMP/vitest-plain.txt"
{
  printf '  Test Files  1 passed (1)\n'
  printf '       Tests  25 passed (25)\n'
  printf ' ✓ src/utils/manualFormSchema.test.ts > buildManualFormExample > 示例本身能通过校验（一键填入后不会立刻变红） 1ms\n'
} > "$PLAIN_OUT"

# 坏输出：这个测试文件没过（计数行不是 1 passed）
BAD_OUT="$TMP/vitest-bad.txt"
{
  printf ' \033[2m Test Files \033[22m \033[1m\033[31m1 failed\033[39m\033[22m\033[90m (1)\033[39m\n'
  printf ' \033[31m×\033[39m src/utils/manualFormSchema.test.ts > buildManualFormExample > %s 1ms\n' "${CASE_NAME}"
} > "$BAD_OUT"

# --- 1) 剥码逻辑本身（source 脚本拿到 strip_ansi / count_check_marks）--------
CWD_BEFORE="$PWD"
# shellcheck disable=SC1090
source "$SCRIPT"
cd "$CWD_BEFORE" || exit 1

PLAIN_ANSI="$(strip_ansi "$(cat "$ANSI_OUT")")"
if printf '%s' "$PLAIN_ANSI" | grep -q $'\x1b'; then
  bad "strip_ansi 之后仍有 ANSI 转义序列"
else
  ok "strip_ansi 去掉了全部 ANSI 转义序列"
fi
if printf '%s\n' "$PLAIN_ANSI" | grep -qE 'Test Files[[:space:]]+1 passed'; then
  ok "剥码后能匹配到 'Test Files 1 passed'"
else
  bad "剥码后匹配不到 'Test Files 1 passed'：$(printf '%s\n' "$PLAIN_ANSI" | tr '\n' '|')"
fi
RAW_MARKS="$(count_check_marks "$(cat "$ANSI_OUT")")"
PLAIN_MARKS="$(count_check_marks "$PLAIN_ANSI")"
if [ "$RAW_MARKS" = "$PLAIN_MARKS" ]; then
  ok "剥码前后对勾计数一致（${RAW_MARKS}）"
else
  bad "剥码前后对勾计数不一致：${RAW_MARKS} vs ${PLAIN_MARKS}"
fi

# --- 2) 同一套判定逻辑吃三种输入 --------------------------------------------
judge() { # 文件 期望(0/1) 说明
  local f="$1" want="$2" desc="$3" out rc=0
  out="$(vitest_judge "$(cat "$f")" "${CASE_NAME}")" || rc=$?
  if [ "$rc" = "$want" ]; then
    ok "${desc}（判定返回 ${rc}）"
  else
    bad "${desc}：期望 ${want}，实际 ${rc}；摘要=${out}"
  fi
}
judge "$ANSI_OUT"  0 "带 ANSI 的 vitest 输出判 PASS"
judge "$PLAIN_OUT" 0 "不带 ANSI 的 vitest 输出判 PASS"
judge "$BAD_OUT"   1 "坏输出（Test Files 不是 1 passed）判 FAIL"

# --- 3) 端到端：整条判据的汇总行也要对 --------------------------------------
FAKE="$TMP/repo"
mkdir -p "$FAKE/scripts"
cp "$SCRIPT" "$FAKE/scripts/spec-check.sh"

run_stub() { # 文件 期望退出码 期望FAIL数 说明
  local f="$1" want_rc="$2" want_fail="$3" desc="$4" out rc=0
  out="$(SPEC_CHECK_VITEST_STUB="$f" bash "$FAKE/scripts/spec-check.sh" --only S-MANUALFORM.J2 2>&1)" || rc=$?
  local summary
  summary="$(printf '%s\n' "$out" | grep -E '^PASS [0-9]+ +FAIL [0-9]+ +SKIP [0-9]+$' | tail -n1)"
  local fail_n
  fail_n="$(printf '%s\n' "$summary" | sed -n 's/.*FAIL \([0-9]\+\).*/\1/p')"
  if [ "$rc" = "$want_rc" ] && [ "$fail_n" = "$want_fail" ]; then
    ok "${desc}（退出码 ${rc}，汇总：${summary:-无汇总行}）"
  else
    bad "${desc}：期望退出码 ${want_rc}/FAIL ${want_fail}，实际退出码 ${rc}/FAIL ${fail_n:-?}；输出=${out}"
  fi
}
run_stub "$ANSI_OUT"  0 0 "带 ANSI 的输出跑完整条判据 → 汇总 PASS"
run_stub "$PLAIN_OUT" 0 0 "不带 ANSI 的输出跑完整条判据 → 汇总 PASS"
run_stub "$BAD_OUT"   1 1 "坏输出跑完整条判据 → 汇总 FAIL 且退出码非 0"

printf '\n'
if [ "$fails" -eq 0 ]; then echo "ALL PASSED"; exit 0; else echo "$fails FAILED"; exit 1; fi

#!/usr/bin/env bash
#
# scripts/srcset-j4-mutation.sh —— §S-SRCSET J4「变异证据」harness（item 1226）。
#
# 背景：docs/spec/s-srcset-no-table.md 的 J4 要求证明 J1/J2 的断言**非空**——
# 把 getImageSrcSet 的「无表 ⇒ 空串」分支改回旧推导（按 IMAGE_VARIANT_WIDTHS
# 逐档 getImageVariantUrl 推导）后，跑 J1 命令必须出现**具体断言消息**（不是
# 文件级红），且用例计数不变。这条判据原先在 scripts/spec-check.sh 里是永久
# skip_criterion（要人工改代码再还原）。
#
# 本 harness 只负责「做变异 + 取读数」；判定（PASS / FAIL / SKIP）在
# scripts/spec-check.sh 的 chk_SRCSET_J4 里，判据判定条件一字不改，
# 见 docs/spec/s-srcset-no-table.md 的 J4。
#
# 流程：
#   1. 工具自检（git / node）；缺任一 ⇒ 不可用（判定层判 SKIP，不判 FAIL/PASS）。
#   2. 建**一次性 git worktree**（系统临时目录，base = origin/main，取不到回落 HEAD）。
#      worktree 里覆盖当前工作区的 frontend/user/src 与 frontend/user/tests，
#      保证被验证的正是「当前这份代码」。
#   3. 变异前基线：在干净 worktree 上跑 J1 命令，记 tests/pass/fail 计数 + 退出码。
#   4. 施加变异：只改 getImageSrcSet 的「无表 ⇒ 空串」分支，改回按
#      IMAGE_VARIANT_WIDTHS 逐档推导（IMAGE_VARIANT_WIDTHS 导出保留不动）。
#   5. 变异后：跑同一条 J1 命令，记计数 + 退出码 + 原始输出。
#   6. 清理：git worktree remove --force（任何情况下都执行）+ 删临时目录。
#      主工作区任何情况下都不留改动、不留 worktree 注册。
#
# 边界：不联网、不起服务、不改主工作区文件、不新增依赖（只用 bash + git + node）。
#
# 用法：bash scripts/srcset-j4-mutation.sh [--base <git-ref>]
#
# stdout 契约（判定层按这个解析，无需跨平台路径）：
#   === FACTS ===
#   STATUS=ok|unavailable
#   REASON=<不可用原因>
#   BASE=<base>            BASE_COMMIT=<sha>
#   BASELINE_EXIT=0        BASELINE_TESTS=15 BASELINE_PASS=15 BASELINE_FAIL=0
#   MUTATED_EXIT=1         MUTATED_TESTS=15 MUTATED_PASS=11 MUTATED_FAIL=4
#   === BASELINE OUTPUT ===
#   <变异前 J1 命令的原始输出（已剥 ANSI）>
#   === MUTATED OUTPUT ===
#   <变异后 J1 命令的原始输出（已剥 ANSI）>
#   === END ===
#
# 退出码：0 = 读数已取到；3 = harness 自身不可用（工具缺失 / worktree 建不出 /
# 计数取不到 / 变异锚点未命中）。判定层把 3 与其它非 0 都映射成 SKIP。
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${HERE}/.." && pwd)"

# J1 命令的工作目录与参数（与 docs/spec/s-srcset-no-table.md 的 J1 命令一致）。
J1_CWD_REL="frontend/user"
J1_ARGS=(--experimental-strip-types --test tests/imageVariants.test.ts)

# 被变异的文件（相对 worktree 根）。
TARGET_REL="frontend/user/src/utils/image.ts"

# 从当前工作区覆盖到 worktree 的目录（保证被验证的是当前这份代码）。
OVERLAY_REL_DIRS=("frontend/user/src" "frontend/user/tests")

BASE=""
while [ $# -gt 0 ]; do
  case "$1" in
    --base) BASE="${2:-}"; shift 2 ;;
    --base=*) BASE="${1#--base=}"; shift ;;
    *) shift ;;
  esac
done

FACTS_STATUS="unavailable"
FACTS_REASON=""
FACTS_BASE=""
FACTS_BASE_COMMIT=""
FACTS_BASELINE_EXIT=""
FACTS_BASELINE_TESTS=""
FACTS_BASELINE_PASS=""
FACTS_BASELINE_FAIL=""
FACTS_MUTATED_EXIT=""
FACTS_MUTATED_TESTS=""
FACTS_MUTATED_PASS=""
FACTS_MUTATED_FAIL=""
BASELINE_OUT=""
MUTATED_OUT=""

WT=""
TMP_ROOT=""
CLEANED=0

# --- 清理：任何退出路径都要执行（worktree 必须移除，主工作区不留改动）--------
cleanup() {
  if [ "${CLEANED}" -eq 1 ]; then return 0; fi
  CLEANED=1
  if [ -n "${WT}" ] && [ -d "${WT}" ]; then
    # 只移除自己建的那个 worktree；不跑 `git worktree prune`（那是全局操作，
    # 会连带清掉同一仓库其它会话的注册）。
    git -C "${REPO_ROOT}" worktree remove --force "${WT}" >/dev/null 2>&1
  fi
  if [ -n "${TMP_ROOT}" ] && [ -d "${TMP_ROOT}" ]; then
    rm -rf "${TMP_ROOT}" >/dev/null 2>&1
  fi
}
trap cleanup EXIT

# --- 剥 ANSI：node --test 在 TTY / CI 下会加颜色码，不剥会把读数判错 ----------
strip_ansi() {
  sed -e $'s/\x1b\\[[0-9;:<=>?]*[!-~]//g' \
      -e $'s/\x1b\\][^\x07]*\x07//g' \
      -e $'s/\x1b\\][^\x1b]*\x1b\\\\//g' \
      -e $'s/\x1b[()][0-9A-Za-z]//g'
}

# 从 node --test 输出里取计数（spec reporter：ℹ tests 15；tap reporter：# tests 15）。
# 前缀用「非字母数字」类匹配，兼容 ℹ / # 两种 reporter，也避开 locale 差异
# （ℹ 在 C locale 是 3 字节、在 UTF-8 locale 是 1 字符，都落在 1-6 的窗口内）。
count_of() {  # key text
  printf '%s\n' "$2" | sed -n "s/^[^0-9A-Za-z]\{1,6\} $1 \([0-9][0-9]*\)\$/\\1/p" | head -n 1
}

emit() {
  printf '=== FACTS ===\n'
  printf 'STATUS=%s\n' "${FACTS_STATUS}"
  printf 'REASON=%s\n' "${FACTS_REASON}"
  printf 'BASE=%s\n' "${FACTS_BASE}"
  printf 'BASE_COMMIT=%s\n' "${FACTS_BASE_COMMIT}"
  printf 'BASELINE_EXIT=%s\n' "${FACTS_BASELINE_EXIT}"
  printf 'BASELINE_TESTS=%s\n' "${FACTS_BASELINE_TESTS}"
  printf 'BASELINE_PASS=%s\n' "${FACTS_BASELINE_PASS}"
  printf 'BASELINE_FAIL=%s\n' "${FACTS_BASELINE_FAIL}"
  printf 'MUTATED_EXIT=%s\n' "${FACTS_MUTATED_EXIT}"
  printf 'MUTATED_TESTS=%s\n' "${FACTS_MUTATED_TESTS}"
  printf 'MUTATED_PASS=%s\n' "${FACTS_MUTATED_PASS}"
  printf 'MUTATED_FAIL=%s\n' "${FACTS_MUTATED_FAIL}"
  printf '=== BASELINE OUTPUT ===\n'
  printf '%s' "${BASELINE_OUT}"
  case "${BASELINE_OUT}" in
    '') : ;;
    *$'\n') : ;;
    *) printf '\n' ;;
  esac
  printf '=== MUTATED OUTPUT ===\n'
  printf '%s' "${MUTATED_OUT}"
  case "${MUTATED_OUT}" in
    '') : ;;
    *$'\n') : ;;
    *) printf '\n' ;;
  esac
  printf '=== END ===\n'
}

fail_unavailable() {  # reason
  FACTS_STATUS="unavailable"
  FACTS_REASON="$1"
  emit
  exit 3
}

# --- 1) 工具自检 --------------------------------------------------------------
if ! command -v git >/dev/null 2>&1 || ! git --version >/dev/null 2>&1; then
  fail_unavailable 'git 缺失或不可用（无法创建一次性 worktree 做变异）'
fi
if ! command -v node >/dev/null 2>&1 || ! node --version >/dev/null 2>&1; then
  fail_unavailable 'node 缺失或不可用（无法运行 J1 命令）'
fi

# --- 2) base：优先 origin/main（spec 事实源），取不到回落 HEAD -----------------
if [ -z "${BASE}" ]; then
  if git -C "${REPO_ROOT}" rev-parse --verify --quiet origin/main >/dev/null 2>&1; then
    BASE="origin/main"
  else
    BASE="HEAD"
  fi
fi
if ! FACTS_BASE_COMMIT="$(git -C "${REPO_ROOT}" rev-parse --verify --quiet "${BASE}" 2>/dev/null)"; then
  fail_unavailable "base 引用无法解析：${BASE}"
fi
FACTS_BASE="${BASE}"

# --- 3) 一次性 worktree（建在仓库外的系统临时目录，不碰主工作区）--------------
TMP_ROOT="$(mktemp -d 2>/dev/null)" || fail_unavailable '临时目录创建失败'
WT="${TMP_ROOT}/wt"
if ! git -C "${REPO_ROOT}" worktree add --detach "${WT}" "${BASE}" >/dev/null 2>&1; then
  fail_unavailable "一次性 worktree 创建失败（git worktree add ${BASE}）"
fi

# 覆盖当前工作区的源码与用例（worktree 的其余部分仍来自 base）。
for rel in "${OVERLAY_REL_DIRS[@]}"; do
  [ -d "${REPO_ROOT}/${rel}" ] || continue
  rm -rf "${WT:?}/${rel}" >/dev/null 2>&1
  mkdir -p "$(dirname "${WT}/${rel}")" >/dev/null 2>&1
  cp -R "${REPO_ROOT}/${rel}" "${WT}/${rel}" >/dev/null 2>&1
done

# --- 4) 变异前基线（干净树 = 刚建好、尚未施加任何改动的 worktree）--------------
BASE_OUT=""
BASE_RC=0
BASE_OUT="$(cd "${WT}/${J1_CWD_REL}" && node "${J1_ARGS[@]}" 2>&1)" || BASE_RC=$?
BASE_OUT="$(printf '%s' "${BASE_OUT}" | strip_ansi)"
BASELINE_OUT="${BASE_OUT}"
FACTS_BASELINE_EXIT="${BASE_RC}"
FACTS_BASELINE_TESTS="$(count_of tests "${BASE_OUT}")"
FACTS_BASELINE_PASS="$(count_of pass "${BASE_OUT}")"
FACTS_BASELINE_FAIL="$(count_of fail "${BASE_OUT}")"
if [ -z "${FACTS_BASELINE_TESTS}" ]; then
  fail_unavailable "变异前基线取不到用例计数（node 退出码 ${BASE_RC}）"
fi

# --- 5) 施加变异 --------------------------------------------------------------
# 变异：把「if (explicit.length === 0) return ''」+「return explicit.map(...)」
# 两行换成旧推导（等价于 61a5b80a^ 的实现；IMAGE_VARIANT_WIDTHS 导出保留不动）。
TARGET="${WT}/${TARGET_REL}"
[ -f "${TARGET}" ] || fail_unavailable "读不到被变异文件 ${TARGET_REL}"
ANCHOR_LINE=""
ANCHOR_N="$(grep -n -F "if (explicit.length === 0) return ''" "${TARGET}" 2>/dev/null | head -n 1 | cut -d: -f1)"
if [ -z "${ANCHOR_N}" ]; then
  fail_unavailable "变异锚点未命中（${TARGET_REL} 的「无表 ⇒ 空串」分支已变形，变异施加不了）"
fi
NEXT_N=$((ANCHOR_N + 1))
NEXT_LINE="$(sed -n "${NEXT_N}p" "${TARGET}" 2>/dev/null)"
case "${NEXT_LINE}" in
  *"return explicit.map((ref) =>"*) : ;;
  *) fail_unavailable "变异锚点未命中（${TARGET_REL} 的「无表 ⇒ 空串」分支已变形，变异施加不了）" ;;
esac
ANCHOR_LINE="${ANCHOR_N}"

MUTANT_BLOCK="${TMP_ROOT}/mutant-block"
cat > "${MUTANT_BLOCK}" <<'MUTANT'
    if (explicit.length > 0) {
        return explicit.map((ref) => `${getImageUrl(ref.url)} ${ref.width}w`).join(', ')
    }
    const entries: string[] = []
    for (const width of IMAGE_VARIANT_WIDTHS) {
        const url = getImageVariantUrl(path, width)
        if (url) entries.push(`${url} ${width}w`)
    }
    return entries.join(', ')
MUTANT

MUTATED_FILE="${TMP_ROOT}/mutated-image.ts"
{
  head -n "$((ANCHOR_LINE - 1))" "${TARGET}"
  cat "${MUTANT_BLOCK}"
  tail -n "+$((ANCHOR_LINE + 2))" "${TARGET}"
} > "${MUTATED_FILE}"
cp "${MUTATED_FILE}" "${TARGET}" || fail_unavailable "变异写回失败（${TARGET_REL}）"

# --- 6) 变异后跑同一条 J1 命令 -----------------------------------------------
MUT_RC=0
MUTATED_OUT="$(cd "${WT}/${J1_CWD_REL}" && node "${J1_ARGS[@]}" 2>&1)" || MUT_RC=$?
MUTATED_OUT="$(printf '%s' "${MUTATED_OUT}" | strip_ansi)"
FACTS_MUTATED_EXIT="${MUT_RC}"
FACTS_MUTATED_TESTS="$(count_of tests "${MUTATED_OUT}")"
FACTS_MUTATED_PASS="$(count_of pass "${MUTATED_OUT}")"
FACTS_MUTATED_FAIL="$(count_of fail "${MUTATED_OUT}")"
if [ -z "${FACTS_MUTATED_TESTS}" ]; then
  fail_unavailable "变异后取不到用例计数（node 退出码 ${MUT_RC}）"
fi

FACTS_STATUS="ok"
FACTS_REASON=""
emit
exit 0

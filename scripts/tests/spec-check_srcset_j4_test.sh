#!/usr/bin/env bash
#
# scripts/spec-check.sh 的 §S-SRCSET J4「变异证据」判据回归自测（item 1226）。
#
# 契约：
#   - harness 正常（断言全中）⇒ J4 判 PASS，退出码 0，汇总 FAIL 0；
#   - harness 不可用（缺 node / 缺 git / worktree 建不出）⇒ J4 判 SKIP，
#     **不许冒充 PASS、也不许冒充 FAIL**，汇总 FAIL 0，退出码 0；
#   - harness 跑成但断言不全中（缺 J4 指定的 ✖ 消息 / 用例计数变了 /
#     退出码仍为 0）⇒ J4 判 FAIL，总退出码 1，汇总 FAIL 1。
#     （这一条必须有，否则判据没有牙齿。）
#
# 不联网、不起服务、不真建 worktree：用 PATH 前置的假 node / 假 git 与
# SPEC_CHECK_J4_STUB 桩输出驱动判定层。
#
# 运行：bash scripts/tests/spec-check_srcset_j4_test.sh
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$HERE/../.." && pwd)"
SCRIPT="$REPO_ROOT/scripts/spec-check.sh"
HARNESS="$REPO_ROOT/scripts/srcset-j4-mutation.sh"
[ -f "$SCRIPT" ] || { echo "找不到 $SCRIPT" >&2; exit 1; }

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
fails=0
ok()  { printf 'ok   - %s\n' "$*"; }
bad() { printf 'FAIL - %s\n' "$*"; fails=$((fails+1)); }

run() { # 命令 → OUT / RC
  OUT="$("$@" 2>&1)"; RC=$?
}

# ---------------------------------------------------------------------------
# 桩输出（harness stdout 契约）
# ---------------------------------------------------------------------------

# 正常桩：三条断言全中（tests 计数不变、退出码非 0、J4 指定的 ✖ 消息齐全）。
make_good_stub() {
  cat > "$1" <<'STUB'
=== FACTS ===
STATUS=ok
REASON=
BASE=origin/main
BASE_COMMIT=0000000000000000000000000000000000000000
BASELINE_EXIT=0
BASELINE_TESTS=15
BASELINE_PASS=15
BASELINE_FAIL=0
MUTATED_EXIT=1
MUTATED_TESTS=15
MUTATED_PASS=11
MUTATED_FAIL=4
=== BASELINE OUTPUT ===
✔ srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2） (0.3ms)
ℹ tests 15
ℹ pass 15
ℹ fail 0
=== MUTATED OUTPUT ===
✖ srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2） (0.3ms)
  AssertionError [ERR_ASSERTION]: 无表时 srcset 必须是空串，不能回落 IMAGE_VARIANT_WIDTHS 推导
  + actual - expected

  + '/uploads/product/2026/12/uuid-64.png 64w, /uploads/product/2026/12/uuid-960.png 960w, /uploads/product/2026/12/uuid-1280.png 1280w, /uploads/product/2026/12/uuid-1600.png 1600w'
  - ''

ℹ tests 15
ℹ pass 11
ℹ fail 4
=== END ===
STUB
}

# 缺 ✖ 断言消息的桩：只有文件级红，没有 J4 指定的具体断言消息。
make_missing_assertion_stub() {
  cat > "$1" <<'STUB'
=== FACTS ===
STATUS=ok
REASON=
BASE=origin/main
BASE_COMMIT=0000000000000000000000000000000000000000
BASELINE_EXIT=0
BASELINE_TESTS=15
BASELINE_PASS=15
BASELINE_FAIL=0
MUTATED_EXIT=1
MUTATED_TESTS=15
MUTATED_PASS=11
MUTATED_FAIL=4
=== BASELINE OUTPUT ===
✔ srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2） (0.3ms)
ℹ tests 15
ℹ pass 15
ℹ fail 0
=== MUTATED OUTPUT ===
✖ srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2） (0.3ms)
  Error: 别的失败，与 J4 指定的断言消息无关
ℹ tests 15
ℹ pass 11
ℹ fail 4
=== END ===
STUB
}

# 计数变化的桩：变异后 tests 计数与变异前不一致（文件没跑起来）。
make_count_changed_stub() {
  cat > "$1" <<'STUB'
=== FACTS ===
STATUS=ok
REASON=
BASE=origin/main
BASE_COMMIT=0000000000000000000000000000000000000000
BASELINE_EXIT=0
BASELINE_TESTS=15
BASELINE_PASS=15
BASELINE_FAIL=0
MUTATED_EXIT=1
MUTATED_TESTS=1
MUTATED_PASS=0
MUTATED_FAIL=1
=== BASELINE OUTPUT ===
✔ srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2） (0.3ms)
ℹ tests 15
ℹ pass 15
ℹ fail 0
=== MUTATED OUTPUT ===
✖ srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2） (0.3ms)
  AssertionError [ERR_ASSERTION]: 无表时 srcset 必须是空串，不能回落 IMAGE_VARIANT_WIDTHS 推导
  + '/uploads/product/2026/12/uuid-1280.png 1280w, /uploads/product/2026/12/uuid-1600.png 1600w'
  - ''
ℹ tests 1
ℹ pass 0
ℹ fail 1
=== END ===
STUB
}

# fail 计数为 0 的桩：退出码非 0 但没有一条用例记为 fail（spec 期望 fail ≥1）。
make_zero_fail_stub() {
  cat > "$1" <<'STUB'
=== FACTS ===
STATUS=ok
REASON=
BASE=origin/main
BASE_COMMIT=0000000000000000000000000000000000000000
BASELINE_EXIT=0
BASELINE_TESTS=15
BASELINE_PASS=15
BASELINE_FAIL=0
MUTATED_EXIT=1
MUTATED_TESTS=15
MUTATED_PASS=15
MUTATED_FAIL=0
=== BASELINE OUTPUT ===
✔ srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2） (0.3ms)
ℹ tests 15
ℹ pass 15
ℹ fail 0
=== MUTATED OUTPUT ===
✖ srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2） (0.3ms)
  AssertionError [ERR_ASSERTION]: 无表时 srcset 必须是空串，不能回落 IMAGE_VARIANT_WIDTHS 推导
  + '/uploads/product/2026/12/uuid-1280.png 1280w, /uploads/product/2026/12/uuid-1600.png 1600w'
  - ''
ℹ tests 15
ℹ pass 15
ℹ fail 0
=== END ===
STUB
}

# 缺推导档位的桩：✖ 消息在，但看不到凭空推导出的 1280/1600 档。
make_missing_widths_stub() {
  cat > "$1" <<'STUB'
=== FACTS ===
STATUS=ok
REASON=
BASE=origin/main
BASE_COMMIT=0000000000000000000000000000000000000000
BASELINE_EXIT=0
BASELINE_TESTS=15
BASELINE_PASS=15
BASELINE_FAIL=0
MUTATED_EXIT=1
MUTATED_TESTS=15
MUTATED_PASS=14
MUTATED_FAIL=1
=== BASELINE OUTPUT ===
✔ srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2） (0.3ms)
ℹ tests 15
ℹ pass 15
ℹ fail 0
=== MUTATED OUTPUT ===
✖ srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2） (0.3ms)
  AssertionError [ERR_ASSERTION]: 无表时 srcset 必须是空串，不能回落 IMAGE_VARIANT_WIDTHS 推导
  + '/uploads/product/2026/12/uuid-64.png 64w'
  - ''
ℹ tests 15
ℹ pass 14
ℹ fail 1
=== END ===
STUB
}

# 变异前就已红的桩：目标用例在变异前就是红的（变异没把它打红 ⇒ 证据不成立）。
make_already_red_stub() {
  cat > "$1" <<'STUB'
=== FACTS ===
STATUS=ok
REASON=
BASE=origin/main
BASE_COMMIT=0000000000000000000000000000000000000000
BASELINE_EXIT=1
BASELINE_TESTS=15
BASELINE_PASS=14
BASELINE_FAIL=1
MUTATED_EXIT=1
MUTATED_TESTS=15
MUTATED_PASS=11
MUTATED_FAIL=4
=== BASELINE OUTPUT ===
✖ srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2） (0.3ms)
  AssertionError [ERR_ASSERTION]: 无表时 srcset 必须是空串，不能回落 IMAGE_VARIANT_WIDTHS 推导
  + '/uploads/product/2026/12/uuid-1280.png 1280w, /uploads/product/2026/12/uuid-1600.png 1600w'
  - ''
ℹ tests 15
ℹ pass 14
ℹ fail 1
=== MUTATED OUTPUT ===
✖ srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2） (0.3ms)
  AssertionError [ERR_ASSERTION]: 无表时 srcset 必须是空串，不能回落 IMAGE_VARIANT_WIDTHS 推导
  + '/uploads/product/2026/12/uuid-1280.png 1280w, /uploads/product/2026/12/uuid-1600.png 1600w'
  - ''
ℹ tests 15
ℹ pass 11
ℹ fail 4
=== END ===
STUB
}

# 退出码仍为 0 的桩：变异没把用例打红。
make_zero_exit_stub() {
  cat > "$1" <<'STUB'
=== FACTS ===
STATUS=ok
REASON=
BASE=origin/main
BASE_COMMIT=0000000000000000000000000000000000000000
BASELINE_EXIT=0
BASELINE_TESTS=15
BASELINE_PASS=15
BASELINE_FAIL=0
MUTATED_EXIT=0
MUTATED_TESTS=15
MUTATED_PASS=15
MUTATED_FAIL=0
=== BASELINE OUTPUT ===
✔ srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2） (0.3ms)
ℹ tests 15
ℹ pass 15
ℹ fail 0
=== MUTATED OUTPUT ===
✔ srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2） (0.3ms)
ℹ tests 15
ℹ pass 15
ℹ fail 0
=== END ===
STUB
}

# harness 不可用的桩：工具缺失 / worktree 建不出。
make_unavailable_stub() {
  cat > "$1" <<'STUB'
=== FACTS ===
STATUS=unavailable
REASON=git 缺失或不可用（无法创建一次性 worktree 做变异）
=== MUTATED OUTPUT ===
=== END ===
STUB
}

# ---------------------------------------------------------------------------
# 假工具（PATH 前置）
# ---------------------------------------------------------------------------

mkdir -p "$TMP/bin"
# 假 node：J1 命令返回桩输出（不进真实用例）；--version 正常。
cat > "$TMP/bin/node" <<'STUB'
#!/bin/sh
for a in "$@"; do
  if [ "$a" = "--version" ]; then
    echo "v24.0.0-stub"
    exit 0
  fi
done
echo "✖ stub 用例 (0.1ms)"
echo "ℹ tests 1"
echo "ℹ pass 0"
echo "ℹ fail 1"
exit 1
STUB
chmod +x "$TMP/bin/node"

# 假 git：worktree add 失败（模拟一次性 worktree 建不出）。
cat > "$TMP/bin/git" <<'STUB'
#!/bin/sh
# 假 git：只让 worktree add 失败（模拟一次性 worktree 建不出），其余透传。
for a in "$@"; do
  if [ "$a" = "--version" ]; then
    echo "git version 2.99.0-stub"
    exit 0
  fi
done
prev=""
for a in "$@"; do
  if [ "$prev" = "worktree" ] && [ "$a" = "add" ]; then
    echo "stub git: worktree add 不可用" >&2
    exit 1
  fi
  prev="$a"
done
exit 0
STUB
chmod +x "$TMP/bin/git"

# ---------------------------------------------------------------------------
# 1) 语法
# ---------------------------------------------------------------------------

if bash -n "$SCRIPT"; then ok "scripts/spec-check.sh 语法通过"; else bad "scripts/spec-check.sh 语法错误"; fi
if [ -f "$HARNESS" ]; then ok "变异 harness 存在：scripts/srcset-j4-mutation.sh"; else bad "缺少 scripts/srcset-j4-mutation.sh"; fi
if bash -n "$HARNESS"; then ok "变异 harness 语法通过"; else bad "变异 harness 语法错误"; fi

# ---------------------------------------------------------------------------
# 2) harness 正常 ⇒ J4 判 PASS（退出码 0、汇总 FAIL 0）
# ---------------------------------------------------------------------------

GOOD="$TMP/good.stub"
make_good_stub "${GOOD}"
run env SPEC_CHECK_J4_STUB="${GOOD}" bash "$SCRIPT" --only S-SRCSET.J4
[ "$RC" -eq 0 ] && ok "断言全中时总退出码 0（=${RC}）" || bad "断言全中时期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J4 +变异证据.*PASS' && ok "断言全中时 J4 判 PASS" \
  || bad "断言全中时 J4 未判 PASS：$(printf '%s\n' "$OUT" | grep 'S-SRCSET' | tr '\n' '|')"
printf '%s\n' "$OUT" | grep -q 'FAIL 0' && ok "断言全中时汇总 FAIL 0" || bad "断言全中时汇总不是 FAIL 0"
printf '%s\n' "$OUT" | grep -q '变异前 tests=15 pass=15 fail=0' && ok "PASS 摘要带变异前计数" || bad "PASS 摘要缺变异前计数"
printf '%s\n' "$OUT" | grep -q '变异后 tests=15' && ok "PASS 摘要带变异后计数" || bad "PASS 摘要缺变异后计数"
printf '%s\n' "$OUT" | grep -q '总退出码：0' && ok "断言全中时总退出码 0（无 FAIL）" || bad "断言全中时未写总退出码 0"

# ---------------------------------------------------------------------------
# 3) harness 不可用 ⇒ J4 判 SKIP，汇总 FAIL 0，退出码 0（不冒充 FAIL）
# ---------------------------------------------------------------------------

UNAVAIL="$TMP/unavail.stub"
make_unavailable_stub "${UNAVAIL}"
run env SPEC_CHECK_J4_STUB="${UNAVAIL}" bash "$SCRIPT" --only S-SRCSET.J4
[ "$RC" -eq 0 ] && ok "harness 不可用时退出码 0（无 FAIL，=${RC}）" || bad "harness 不可用时期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J4 +变异证据.*SKIP' && ok "harness 不可用时 J4 判 SKIP" \
  || bad "harness 不可用时 J4 未判 SKIP：$(printf '%s\n' "$OUT" | grep 'S-SRCSET' | tr '\n' '|')"
printf '%s\n' "$OUT" | grep -qE 'J4 +变异证据.*FAIL' && bad "harness 不可用时 J4 冒充 FAIL" || ok "harness 不可用时 J4 未冒充 FAIL"
printf '%s\n' "$OUT" | grep -qE 'J4 +变异证据.*PASS' && bad "harness 不可用时 J4 冒充 PASS" || ok "harness 不可用时 J4 未冒充 PASS"
printf '%s\n' "$OUT" | grep -q 'FAIL 0' && ok "harness 不可用时汇总 FAIL 0" || bad "harness 不可用时汇总不是 FAIL 0"
printf '%s\n' "$OUT" | grep -q '变异 harness 不可用' && ok "SKIP 原因写明 harness 不可用" || bad "SKIP 原因未写明 harness 不可用"

# 3a) node 缺失 ⇒ SKIP（不冒充 FAIL）
NODE_STUB_DIR="$TMP/nonode-bin"
mkdir -p "$NODE_STUB_DIR"
printf '#!/bin/sh\nexit 127\n' > "$NODE_STUB_DIR/node"
chmod +x "$NODE_STUB_DIR/node"
run env PATH="${NODE_STUB_DIR}:${PATH}" bash "$SCRIPT" --only S-SRCSET.J4
[ "$RC" -eq 0 ] && ok "node 缺失时退出码 0（=${RC}）" || bad "node 缺失时期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J4 +变异证据.*SKIP' && ok "node 缺失时 J4 判 SKIP" \
  || bad "node 缺失时 J4 未判 SKIP：$(printf '%s\n' "$OUT" | grep 'S-SRCSET' | tr '\n' '|')"
printf '%s\n' "$OUT" | grep -q 'node 缺失或不可用' && ok "node 缺失时 SKIP 原因点名 node" || bad "node 缺失时 SKIP 原因未点名 node"
printf '%s\n' "$OUT" | grep -q 'FAIL 0' && ok "node 缺失时汇总 FAIL 0" || bad "node 缺失时汇总不是 FAIL 0"

# 3b) git 缺失 ⇒ SKIP（不冒充 FAIL）
GIT_STUB_DIR="$TMP/nogit-bin"
mkdir -p "$GIT_STUB_DIR"
printf '#!/bin/sh\nexit 127\n' > "$GIT_STUB_DIR/git"
chmod +x "$GIT_STUB_DIR/git"
run env PATH="${GIT_STUB_DIR}:${PATH}" bash "$SCRIPT" --only S-SRCSET.J4
[ "$RC" -eq 0 ] && ok "git 缺失时退出码 0（=${RC}）" || bad "git 缺失时期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J4 +变异证据.*SKIP' && ok "git 缺失时 J4 判 SKIP" \
  || bad "git 缺失时 J4 未判 SKIP：$(printf '%s\n' "$OUT" | grep 'S-SRCSET' | tr '\n' '|')"
printf '%s\n' "$OUT" | grep -q 'git 缺失或不可用' && ok "git 缺失时 SKIP 原因点名 git" || bad "git 缺失时 SKIP 原因未点名 git"
printf '%s\n' "$OUT" | grep -q 'FAIL 0' && ok "git 缺失时汇总 FAIL 0" || bad "git 缺失时汇总不是 FAIL 0"

# 3c) worktree 建不出（假 git 让 worktree add 失败）⇒ harness 不可用 ⇒ SKIP
run env PATH="${TMP}/bin:${PATH}" bash "$SCRIPT" --only S-SRCSET.J4
[ "$RC" -eq 0 ] && ok "worktree 建不出时退出码 0（=${RC}）" || bad "worktree 建不出时期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J4 +变异证据.*SKIP' && ok "worktree 建不出时 J4 判 SKIP" \
  || bad "worktree 建不出时 J4 未判 SKIP：$(printf '%s\n' "$OUT" | grep 'S-SRCSET' | tr '\n' '|')"
printf '%s\n' "$OUT" | grep -q 'worktree' && ok "SKIP 原因点名 worktree 建不出" || bad "SKIP 原因未点名 worktree"
printf '%s\n' "$OUT" | grep -q 'FAIL 0' && ok "worktree 建不出时汇总 FAIL 0" || bad "worktree 建不出时汇总不是 FAIL 0"

# ---------------------------------------------------------------------------
# 4) harness 跑成但断言不全中 ⇒ J4 判 FAIL、总退出码 1、汇总 FAIL 1
# ---------------------------------------------------------------------------

MISS="$TMP/missing-assertion.stub"
make_missing_assertion_stub "${MISS}"
run env SPEC_CHECK_J4_STUB="${MISS}" bash "$SCRIPT" --only S-SRCSET.J4
[ "$RC" -eq 1 ] && ok "缺 ✖ 断言消息时总退出码 1（=${RC}）" || bad "缺 ✖ 断言消息时期望退出码 1，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J4 +变异证据.*FAIL' && ok "缺 ✖ 断言消息时 J4 判 FAIL" \
  || bad "缺 ✖ 断言消息时 J4 未判 FAIL：$(printf '%s\n' "$OUT" | grep 'S-SRCSET' | tr '\n' '|')"
printf '%s\n' "$OUT" | grep -q 'FAIL 1' && ok "缺 ✖ 断言消息时汇总 FAIL 1" || bad "缺 ✖ 断言消息时汇总不是 FAIL 1"
printf '%s\n' "$OUT" | grep -q '总退出码：1' && ok "缺 ✖ 断言消息时总退出码 1" || bad "缺 ✖ 断言消息时未写总退出码 1"
printf '%s\n' "$OUT" | grep -q '缺断言消息' && ok "FAIL 原因写明缺哪条断言" || bad "FAIL 原因未写明缺哪条断言"

CNT="$TMP/count-changed.stub"
make_count_changed_stub "${CNT}"
run env SPEC_CHECK_J4_STUB="${CNT}" bash "$SCRIPT" --only S-SRCSET.J4
[ "$RC" -eq 1 ] && ok "用例计数变化时总退出码 1（=${RC}）" || bad "用例计数变化时期望退出码 1，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J4 +变异证据.*FAIL' && ok "用例计数变化时 J4 判 FAIL" \
  || bad "用例计数变化时 J4 未判 FAIL：$(printf '%s\n' "$OUT" | grep 'S-SRCSET' | tr '\n' '|')"
printf '%s\n' "$OUT" | grep -q 'FAIL 1' && ok "用例计数变化时汇总 FAIL 1" || bad "用例计数变化时汇总不是 FAIL 1"
printf '%s\n' "$OUT" | grep -q '计数变了' && ok "FAIL 原因写明计数变了" || bad "FAIL 原因未写明计数变了"

ZERO="$TMP/zero-exit.stub"
make_zero_exit_stub "${ZERO}"
run env SPEC_CHECK_J4_STUB="${ZERO}" bash "$SCRIPT" --only S-SRCSET.J4
[ "$RC" -eq 1 ] && ok "退出码仍为 0 时总退出码 1（=${RC}）" || bad "退出码仍为 0 时期望退出码 1，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J4 +变异证据.*FAIL' && ok "退出码仍为 0 时 J4 判 FAIL" \
  || bad "退出码仍为 0 时 J4 未判 FAIL：$(printf '%s\n' "$OUT" | grep 'S-SRCSET' | tr '\n' '|')"
printf '%s\n' "$OUT" | grep -q '退出码为0' && ok "FAIL 原因写明退出码为 0" || bad "FAIL 原因未写明退出码为 0"

ZEROFAIL="$TMP/zero-fail.stub"
make_zero_fail_stub "${ZEROFAIL}"
run env SPEC_CHECK_J4_STUB="${ZEROFAIL}" bash "$SCRIPT" --only S-SRCSET.J4
[ "$RC" -eq 1 ] && ok "fail 计数为 0 时总退出码 1（=${RC}）" || bad "fail 计数为 0 时期望退出码 1，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J4 +变异证据.*FAIL' && ok "fail 计数为 0 时 J4 判 FAIL" \
  || bad "fail 计数为 0 时 J4 未判 FAIL：$(printf '%s\n' "$OUT" | grep 'S-SRCSET' | tr '\n' '|')"
printf '%s\n' "$OUT" | grep -q 'fail<1' && ok "FAIL 原因写明 fail 计数不足 1" || bad "FAIL 原因未写明 fail 计数不足 1"

NOWIDTHS="$TMP/missing-widths.stub"
make_missing_widths_stub "${NOWIDTHS}"
run env SPEC_CHECK_J4_STUB="${NOWIDTHS}" bash "$SCRIPT" --only S-SRCSET.J4
[ "$RC" -eq 1 ] && ok "缺推导档位时总退出码 1（=${RC}）" || bad "缺推导档位时期望退出码 1，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J4 +变异证据.*FAIL' && ok "缺推导档位时 J4 判 FAIL" \
  || bad "缺推导档位时 J4 未判 FAIL：$(printf '%s\n' "$OUT" | grep 'S-SRCSET' | tr '\n' '|')"
printf '%s\n' "$OUT" | grep -q '缺推导档位' && ok "FAIL 原因写明缺推导档位" || bad "FAIL 原因未写明缺推导档位"

ALREADY="$TMP/already-red.stub"
make_already_red_stub "${ALREADY}"
run env SPEC_CHECK_J4_STUB="${ALREADY}" bash "$SCRIPT" --only S-SRCSET.J4
[ "$RC" -eq 1 ] && ok "变异前已红时总退出码 1（=${RC}）" || bad "变异前已红时期望退出码 1，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J4 +变异证据.*FAIL' && ok "变异前已红时 J4 判 FAIL" \
  || bad "变异前已红时 J4 未判 FAIL：$(printf '%s\n' "$OUT" | grep 'S-SRCSET' | tr '\n' '|')"
printf '%s\n' "$OUT" | grep -q '变异前已红' && ok "FAIL 原因写明变异前已红" || bad "FAIL 原因未写明变异前已红"

# 4b) 桩文件不存在 ⇒ SKIP（不是 FAIL）
run env SPEC_CHECK_J4_STUB="${TMP}/nonexistent.stub" bash "$SCRIPT" --only S-SRCSET.J4
[ "$RC" -eq 0 ] && ok "桩文件不存在时退出码 0（=${RC}）" || bad "桩文件不存在时期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J4 +变异证据.*SKIP' && ok "桩文件不存在时 J4 判 SKIP" \
  || bad "桩文件不存在时 J4 未判 SKIP"

# ---------------------------------------------------------------------------
# 5) 端到端：真跑 harness（真建 worktree、真跑 node）⇒ J4 判 PASS
#
# 桩只验证了判定层；这一条验证「harness 真的能跑成、真的能取到读数」。
# 不联网、不起服务，但需要 git + node；缺任一 ⇒ 本条记为跳过（不算失败）。
# ---------------------------------------------------------------------------

if command -v git >/dev/null 2>&1 && command -v node >/dev/null 2>&1; then
  WT_BEFORE="$(git -C "$REPO_ROOT" worktree list | wc -l | tr -d ' ')"
  STATUS_BEFORE="$(git -C "$REPO_ROOT" status --porcelain)"
  run bash "$SCRIPT" --only S-SRCSET.J4
  [ "$RC" -eq 0 ] && ok "端到端：真跑 harness 时总退出码 0（=${RC}）" \
    || bad "端到端：真跑 harness 时期望退出码 0，实际 $RC：$(printf '%s\n' "$OUT" | grep 'S-SRCSET' | tr '\n' '|')"
  printf '%s\n' "$OUT" | grep -qE 'J4 +变异证据.*PASS' && ok "端到端：真跑 harness 时 J4 判 PASS" \
    || bad "端到端：真跑 harness 时 J4 未判 PASS：$(printf '%s\n' "$OUT" | grep 'S-SRCSET' | tr '\n' '|')"
  printf '%s\n' "$OUT" | grep -q '变异前 tests=' && ok "端到端：PASS 摘要带变异前后计数" \
    || bad "端到端：PASS 摘要缺变异前后计数"
  printf '%s\n' "$OUT" | grep -q 'FAIL 0' && ok "端到端：真跑 harness 时汇总 FAIL 0" \
    || bad "端到端：真跑 harness 时汇总不是 FAIL 0"
  WT_AFTER="$(git -C "$REPO_ROOT" worktree list | wc -l | tr -d ' ')"
  [ "${WT_BEFORE}" = "${WT_AFTER}" ] && ok "端到端：跑完不留临时 worktree（${WT_BEFORE} → ${WT_AFTER}）" \
    || bad "端到端：跑完留下临时 worktree（${WT_BEFORE} → ${WT_AFTER}）"
  # 主工作区不得留下任何改动（harness 只在一次性 worktree 里改文件）：
  # status --porcelain 跑 harness 前后必须逐字相同。
  STATUS_AFTER="$(git -C "$REPO_ROOT" status --porcelain)"
  [ "${STATUS_BEFORE}" = "${STATUS_AFTER}" ] && ok "端到端：主工作区 git status 跑 harness 前后逐字相同" \
    || bad "端到端：主工作区被改动了（前：$(printf '%s' "${STATUS_BEFORE}" | tr '\n' '|')；后：$(printf '%s' "${STATUS_AFTER}" | tr '\n' '|')）"
else
  printf 'skip - 端到端真跑（缺 git 或 node，本机不覆盖）\n'
fi

printf '\n'
if [ "$fails" -eq 0 ]; then echo "ALL PASSED"; exit 0; else echo "$fails FAILED"; exit 1; fi

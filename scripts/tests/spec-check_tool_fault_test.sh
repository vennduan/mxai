#!/usr/bin/env bash
#
# scripts/spec-check.sh 的「工具故障」契约回归自测（item 1218）。
# 契约：工具缺失/失效时宁可明说没跑，也不许冒充 FAIL，也不许冒充全绿。
#   - node_test_expect 返回 2（SKIP）时 §S-HOMEHERO J6.static 必须判 SKIP，
#     不得被 ! 取反成 FAIL；
#   - grep 缺失/不可用（探针对不上哨兵）时脚本显式报工具故障并非 0 退出，
#     不得继续跑出一屏假红；真实 grep 无匹配返回 1 属正常语义，不算故障；
#   - 覆盖率塌陷（SKIP 占比 ≥ 50% 或 A 类实际跑出结论不足一半）时汇总后
#     追加提示，且不改变退出码语义。
# 运行：bash scripts/tests/spec-check_tool_fault_test.sh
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

# 构造不含 node / pnpm / npx 的 PATH；若 node 与 coreutils 同目录导致剔除后
# 缺基础工具，则退回「失效 node/pnpm shim 顶在 PATH 最前」等价形态。
make_nono_path() {
  local out="" d oldifs="$IFS"
  IFS=':'
  for d in $PATH; do
    [ -n "$d" ] || continue
    if [ -e "$d/node" ] || [ -e "$d/node.exe" ] || [ -e "$d/pnpm" ] || [ -e "$d/pnpm.exe" ] \
      || [ -e "$d/npx" ] || [ -e "$d/npx.exe" ]; then
      continue
    fi
    out="${out:+$out:}$d"
  done
  IFS="$oldifs"
  if PATH="$out" bash -c 'command -v grep >/dev/null && command -v sed >/dev/null && command -v awk >/dev/null' 2>/dev/null; then
    printf '%s' "$out"
    return 0
  fi
  mkdir -p "$TMP/nonode-bin"
  printf '#!/bin/sh\nexit 127\n' > "$TMP/nonode-bin/node"
  printf '#!/bin/sh\nexit 127\n' > "$TMP/nonode-bin/pnpm"
  chmod +x "$TMP/nonode-bin/node" "$TMP/nonode-bin/pnpm"
  printf '%s:%s' "$TMP/nonode-bin" "$PATH"
}

# 1) 语法
if bash -n "$SCRIPT"; then ok "scripts/spec-check.sh 语法通过"; else bad "scripts/spec-check.sh 语法错误"; fi

# 2) 真实 grep（含无匹配返回 1 的正常语义）不得被误报成工具故障
run bash "$SCRIPT" --only S-ADMIN404.J1
[ "$RC" -eq 0 ] && ok "真实 grep 下自检通过，正常判据退出码 0" || bad "真实 grep 下期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -q '工具自检: grep=ok' && ok "工具自检行确认 grep=ok" || bad "工具自检行未确认 grep=ok"
printf '%s\n' "$OUT" | grep -qE 'J1 +路由表存在 catch-all +PASS' && ok "正常判据仍判 PASS" || bad "正常判据未判 PASS"
printf '%s\n' "$OUT" | grep -q '工具故障' && bad "真实 grep 下不应报工具故障" || ok "真实 grep 下未误报工具故障"

# 3) 假 grep（exit 1）：直接报工具故障 + 非 0 退出，不得产出假红
mkdir -p "$TMP/fake-grep"
printf '#!/bin/sh\nexit 1\n' > "$TMP/fake-grep/grep"
chmod +x "$TMP/fake-grep/grep"
OUT="$(PATH="$TMP/fake-grep:$PATH" bash "$SCRIPT" --only S-ADMIN404.J1 2>&1)"; RC=$?
[ "$RC" -ne 0 ] && ok "假 grep（exit 1）时退出码非 0（=$RC）" || bad "假 grep（exit 1）时期望非 0 退出，实际 0"
printf '%s\n' "$OUT" | grep -q '工具故障' && ok "假 grep 时显式报工具故障" || bad "假 grep 时未报工具故障：$OUT"
printf '%s\n' "$OUT" | grep -q 'grep 自检失败' && ok "工具故障点名 grep 自检失败" || bad "工具故障未点名 grep"
printf '%s\n' "$OUT" | grep -q '§S-' && bad "假 grep 时仍执行了判据（产出假红）" || ok "假 grep 时未执行任何判据"
printf '%s\n' "$OUT" | grep -qE '(^|[[:space:]])FAIL([[:space:]]|$)' && bad "假 grep 时输出了 FAIL 假红" || ok "假 grep 时没有 FAIL 假红"

# 4) 假 grep 输出对不上哨兵（exit 0 但输出错）：同样报工具故障并非 0 退出
mkdir -p "$TMP/bad-grep"
printf '#!/bin/sh\necho x\n' > "$TMP/bad-grep/grep"
chmod +x "$TMP/bad-grep/grep"
OUT="$(PATH="$TMP/bad-grep:$PATH" bash "$SCRIPT" --only S-ADMIN404.J1 2>&1)"; RC=$?
[ "$RC" -ne 0 ] && ok "哨兵不符的 grep 时退出码非 0（=$RC）" || bad "哨兵不符的 grep 时期望非 0 退出，实际 0"
printf '%s\n' "$OUT" | grep -q '工具故障' && ok "哨兵不符的 grep 时显式报工具故障" || bad "哨兵不符的 grep 时未报工具故障：$OUT"
printf '%s\n' "$OUT" | grep -q '§S-' && bad "哨兵不符的 grep 时仍执行了判据" || ok "哨兵不符的 grep 时未执行任何判据"

# 5) 正常环境：§S-HOMEHERO J6.static 仍 PASS（PASS 条件未降）
run bash "$SCRIPT" --only S-HOMEHERO.J6.static
[ "$RC" -eq 0 ] && ok "正常环境 J6.static 退出码 0" || bad "正常环境 J6.static 期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J6\.static .*PASS .*J6 静态用例通过' \
  && ok "正常环境 J6.static 判 PASS（静态断言 + node 用例均通过）" \
  || bad "正常环境 J6.static 未判 PASS：$OUT"
printf '%s\n' "$OUT" | grep -q '覆盖率塌陷' && bad "正常环境单条 PASS 不应报覆盖率塌陷" || ok "正常环境单条 PASS 未误报覆盖率塌陷"

# 6) node 不在 PATH：J6.static 判 SKIP（不得冒充 FAIL），退出码仍 0
NONO_PATH="$(make_nono_path)"
OUT="$(PATH="$NONO_PATH" bash "$SCRIPT" --only S-HOMEHERO 2>&1)"; RC=$?
[ "$RC" -eq 0 ] && ok "node 缺失时退出码 0（无 FAIL）" || bad "node 缺失时期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J6\.static .*SKIP' && ok "node 缺失时 J6.static 判 SKIP" || bad "node 缺失时 J6.static 未判 SKIP：$OUT"
printf '%s\n' "$OUT" | grep -q 'homeHero.test.ts 的 J6 静态用例未通过' && bad "node 缺失时 J6.static 仍冒充 FAIL" || ok "node 缺失时 J6.static 未冒充 FAIL"
printf '%s\n' "$OUT" | grep -qE 'J1 .*SKIP' && ok "node 缺失时其余 node 判据（J1）判 SKIP" || bad "node 缺失时 J1 未判 SKIP：$OUT"
printf '%s\n' "$OUT" | grep -q 'FAIL 0' && ok "node 缺失时汇总 FAIL 0" || bad "node 缺失时汇总不是 FAIL 0：$OUT"
printf '%s\n' "$OUT" | grep -q '覆盖率塌陷' && ok "node 缺失时汇总后提示覆盖率塌陷" || bad "node 缺失时未提示覆盖率塌陷：$OUT"
printf '%s\n' "$OUT" | grep -q '退出码 0 不代表判据成立' && ok "覆盖率塌陷提示写明退出码 0 不代表判据成立" || bad "覆盖率塌陷提示措辞缺失"

# 7) awk 失效：J6.static 判 SKIP 而不是 FAIL
mkdir -p "$TMP/fake-awk"
printf '#!/bin/sh\nexit 1\n' > "$TMP/fake-awk/awk"
chmod +x "$TMP/fake-awk/awk"
OUT="$(PATH="$TMP/fake-awk:$PATH" bash "$SCRIPT" --only S-HOMEHERO.J6.static 2>&1)"; RC=$?
[ "$RC" -eq 0 ] && ok "awk 失效时退出码 0" || bad "awk 失效时期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J6\.static .*SKIP' && ok "awk 失效时 J6.static 判 SKIP" || bad "awk 失效时 J6.static 未判 SKIP：$OUT"
printf '%s\n' "$OUT" | grep -q 'awk 缺失或不可用' && ok "SKIP 原因点名 awk 缺失或不可用" || bad "SKIP 原因未点名 awk"

# 8) sed 失效：node 判据判 SKIP 而不是 FAIL
mkdir -p "$TMP/fake-sed"
printf '#!/bin/sh\nexit 1\n' > "$TMP/fake-sed/sed"
chmod +x "$TMP/fake-sed/sed"
OUT="$(PATH="$TMP/fake-sed:$PATH" bash "$SCRIPT" --only S-HOMEHERO.J6.static 2>&1)"; RC=$?
[ "$RC" -eq 0 ] && ok "sed 失效时退出码 0" || bad "sed 失效时期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J6\.static .*SKIP' && ok "sed 失效时 J6.static 判 SKIP" || bad "sed 失效时 J6.static 未判 SKIP：$OUT"

# 9) go 缺失：§S-STATICHEAD J3 判 SKIP（不得被 `|| return 1` 压成 FAIL）
mkdir -p "$TMP/fake-go"
printf '#!/bin/sh\nexit 127\n' > "$TMP/fake-go/go"
chmod +x "$TMP/fake-go/go"
OUT="$(PATH="$TMP/fake-go:$PATH" bash "$SCRIPT" --only S-STATICHEAD.J3 2>&1)"; RC=$?
[ "$RC" -eq 0 ] && ok "go 缺失时 STATICHEAD J3 退出码 0（无 FAIL）" || bad "go 缺失时期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J3 .*SKIP' && ok "go 缺失时 STATICHEAD J3 判 SKIP" || bad "go 缺失时 STATICHEAD J3 未判 SKIP：$OUT"
printf '%s\n' "$OUT" | grep -q 'go 缺失或不可用' && ok "SKIP 原因点名 go 缺失或不可用" || bad "SKIP 原因未点名 go"
printf '%s\n' "$OUT" | grep -qE 'J3 .*FAIL' && bad "go 缺失时 STATICHEAD J3 冒充 FAIL" || ok "go 缺失时 STATICHEAD J3 未冒充 FAIL"
printf '%s\n' "$OUT" | grep -q 'FAIL 0' && ok "go 缺失时汇总 FAIL 0" || bad "go 缺失时汇总不是 FAIL 0：$OUT"

# 10) python3 缺失：§S-RELMAT J7 判 SKIP（不得把自测脚本找不到 python3 报成 FAIL）
mkdir -p "$TMP/fake-py"
printf '#!/bin/sh\nexit 127\n' > "$TMP/fake-py/python"
printf '#!/bin/sh\nexit 127\n' > "$TMP/fake-py/python3"
chmod +x "$TMP/fake-py/python" "$TMP/fake-py/python3"
OUT="$(PATH="$TMP/fake-py:$PATH" bash "$SCRIPT" --only S-RELMAT.J7 2>&1)"; RC=$?
[ "$RC" -eq 0 ] && ok "python3 缺失时 RELMAT J7 退出码 0（无 FAIL）" || bad "python3 缺失时期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -qE 'J7 .*SKIP' && ok "python3 缺失时 RELMAT J7 判 SKIP" || bad "python3 缺失时 RELMAT J7 未判 SKIP：$OUT"
printf '%s\n' "$OUT" | grep -q 'python3 缺失或不可用' && ok "SKIP 原因点名 python3 缺失或不可用" || bad "SKIP 原因未点名 python3"
printf '%s\n' "$OUT" | grep -qE 'J7 .*FAIL' && bad "python3 缺失时 RELMAT J7 冒充 FAIL" || ok "python3 缺失时 RELMAT J7 未冒充 FAIL"
printf '%s\n' "$OUT" | grep -q 'deploy-preflight_test 退出码' && bad "python3 缺失时仍把自测脚本退出码当判据 FAIL" || ok "python3 缺失时未冒充 deploy-preflight_test FAIL"
printf '%s\n' "$OUT" | grep -q 'FAIL 0' && ok "python3 缺失时汇总 FAIL 0" || bad "python3 缺失时汇总不是 FAIL 0：$OUT"

# 11) PATH 收紧到无 node/go/pnpm/python：全量跑 FAIL 0，退出码 0
make_thin_path() {
  local out="" d oldifs="$IFS"
  IFS=':'
  for d in $PATH; do
    [ -n "$d" ] || continue
    if [ -e "$d/node" ] || [ -e "$d/node.exe" ] || [ -e "$d/go" ] || [ -e "$d/go.exe" ] \
      || [ -e "$d/pnpm" ] || [ -e "$d/pnpm.exe" ] || [ -e "$d/npx" ] || [ -e "$d/npx.exe" ] \
      || [ -e "$d/python" ] || [ -e "$d/python.exe" ] || [ -e "$d/python3" ] || [ -e "$d/python3.exe" ]; then
      continue
    fi
    out="${out:+$out:}$d"
  done
  IFS="$oldifs"
  if PATH="$out" bash -c 'command -v grep >/dev/null && command -v sed >/dev/null && command -v awk >/dev/null' 2>/dev/null \
    && ! PATH="$out" bash -c 'command -v node >/dev/null || command -v go >/dev/null || command -v pnpm >/dev/null || command -v python >/dev/null || command -v python3 >/dev/null'; then
    printf '%s' "$out"
    return 0
  fi
  mkdir -p "$TMP/thin-bin"
  local t
  for t in node go pnpm npx python python3; do
    printf '#!/bin/sh\nexit 127\n' > "$TMP/thin-bin/$t"
    chmod +x "$TMP/thin-bin/$t"
  done
  printf '%s:%s' "$TMP/thin-bin" "$PATH"
}
THIN_PATH="$(make_thin_path)"
OUT="$(PATH="$THIN_PATH" bash "$SCRIPT" 2>&1)"; RC=$?
[ "$RC" -eq 0 ] && ok "无 node/go/pnpm/python 全量跑退出码 0" || bad "无 node/go/pnpm/python 全量跑期望退出码 0，实际 $RC"
printf '%s\n' "$OUT" | grep -q 'FAIL 0' && ok "无 node/go/pnpm/python 全量跑汇总 FAIL 0" || bad "无 node/go/pnpm/python 全量跑汇总不是 FAIL 0：$(printf '%s\n' "$OUT" | tail -n 4 | tr '\n' '|')"
printf '%s\n' "$OUT" | grep -qE 'J3 .*STATICHEAD|S-STATICHEAD.*J3 .*SKIP' && ok "无 node/go/pnpm/python 时 STATICHEAD J3 判 SKIP" || bad "无 node/go/pnpm/python 时 STATICHEAD J3 未判 SKIP"
printf '%s\n' "$OUT" | grep -qE 'J7 .*deploy-preflight 回归自测 +SKIP' && ok "无 node/go/pnpm/python 时 RELMAT J7 判 SKIP" || bad "无 node/go/pnpm/python 时 RELMAT J7 未判 SKIP：$(printf '%s\n' "$OUT" | grep 'RELMAT' | tr '\n' '|')"
printf '%s\n' "$OUT" | grep -q '工具故障' && bad "无 node/go/pnpm/python 时误报工具故障（grep 尚在）" || ok "无 node/go/pnpm/python 时未误报工具故障"

printf '\n'
if [ "$fails" -eq 0 ]; then echo "ALL PASSED"; exit 0; else echo "$fails FAILED"; exit 1; fi

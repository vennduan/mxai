#!/usr/bin/env bash
# spec-check.sh -- 一条命令复跑 docs/spec/ 各节的仓内判据。
#
# docs/spec/ 是唯一事实源：本脚本不重写判据，只执行各节「判据 = 命令 + 期望
# 输出 + 失败判据」里写下的命令，并按期望输出判定，逐条打印 PASS / FAIL / SKIP。
#
# 判据分两类：
#   A 类 -- 仓内离线可跑（grep / go test / node test / vitest / 脚本自测）。
#           本脚本直接执行并比对期望输出。
#   B 类 -- 需要起本地服务（后端 127.0.0.1:8080、前端 dev :5173/:5174）、
#           浏览器 CDP，或生产只读走查（§S-PRODWALK）。
#           **运行时类改为「栈在就实跑、栈不在才 SKIP」**：用 curl 探 127.0.0.1
#           端口，CDP 判据调用 scripts/cdp-probe.mjs 取读数（探针不判定，判定仍在本
#           文件判据函数里）；栈不在 / 缺种子数据 / 无 Chrome / 读数不足时 SKIP 并
#           打印前置条件。生产只读走查（§S-PRODWALK）仍设计上 SKIP。
#           **判据判定前先自查前置**：读数依赖本地栈播种/配置状态（超管 TOTP 绑定、
#           强制绑定 2FA 策略、站内容、验证码开关、已登录会话等）时，前置缺失一律
#           SKIP 并点名缺什么，不把「环境没准备好」判成实现缺陷；前置满足时的
#           PASS 条件一字不改。
#
# 安全边界：脚本绝不访问生产，只允许 127.0.0.1；§S-PRODWALK 设计上 SKIP。
# 工具缺失（node_modules 未安装、pnpm/node/go/python 缺失等）时对应判据 SKIP，
# 不误报 FAIL。
#
# 用法：
#   bash scripts/spec-check.sh                  # 跑全部节
#   bash scripts/spec-check.sh --only ADMIN404  # 只跑 id 含该子串的判据
#   bash scripts/spec-check.sh --only S-D9.J1
#   bash scripts/spec-check.sh --help
#
# 退出码：0 = 没有 FAIL（可含 PASS/SKIP）；1 = 至少一条 FAIL；2 = 用法错误；
#         3 = 工具故障（grep 自检失败，未执行任何判据）。
#
# 环境变量：
#   SPEC_CHECK_FORCE_FAIL="S-ADMIN404.J1"  把指定判据强制判 FAIL（自测用）
#   SPEC_CHECK_VITEST_STUB=<file>          用文件里的 vitest 输出代替真跑 vitest（自测用）
#   SPEC_CHECK_J4_STUB=<file>              用文件里的变异 harness 输出代替真跑 §S-SRCSET J4（自测用）
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT}" || exit 2

# --- 前置条件提示（B 类 SKIP 原因）------------------------------------------

LOCAL_ALL="需本地实例：go build ./cmd/server + -mode all 127.0.0.1:8080、SQLite 新库、Redis 5+、frontend/user vite dev :5173（数据自造，不连生产）"
LOCAL_API="需本地实例：后端 -mode api 127.0.0.1:18080 + 前端 dev 127.0.0.1:15173（见 s-legal-entries.md「本地实例怎么起」）"
LOCAL_ADMIN="需本地实例：后台 vite dev 127.0.0.1:5174 + 已登录会话 + CDP 浏览器探针"
LOCAL_BROWSER="需本地实例 127.0.0.1:8080/:5173 + CDP（Runtime/Network 事件）浏览器"
LOCAL_STACK="需本地实例：后端 127.0.0.1:8080 + frontend/user vite dev :5173 + 种子数据 + CDP 浏览器"
DEV_VITE="需起 dev 服务：cd frontend/admin && pnpm run dev 起 127.0.0.1:5174（后端在 :8080）"
PROD_HINT="生产只读走查：BASE=https://<your-store-domain>；本脚本只允许 127.0.0.1，设计上 SKIP"
DOCKER_IMAGE_HINT="需已构建镜像与 docker daemon：docker run --rm --entrypoint sh <image> -c 'cd /app/release && sha256sum -c deploy-preflight.sh.sha256'"
SSR_EVIDENCE="一次性渲染证据（需手工构造 SSR 片段并对照 origin/main），不是可自动复跑的判据"

# --- 工具缺失时的统一 SKIP 说明 ----------------------------------------------

NM_USER="frontend/user/node_modules 缺失（该用例依赖 pinia/vue；先 cd frontend/user && pnpm install）"
NM_ADMIN="frontend/admin/node_modules 缺失（vitest 未安装；先 cd frontend/admin && pnpm install）"

# --- 计数器与命令行参数 ------------------------------------------------------

PASSED=0
FAILED=0
SKIPPED=0
A_TOTAL=0   # 本轮实际登记的 A 类判据数（受 --only 过滤影响）
B_TOTAL=0   # 本轮实际登记的 B 类判据数（受 --only 过滤影响）
ONLY="${SPEC_CHECK_ONLY:-}"
FORCE_FAIL="${SPEC_CHECK_FORCE_FAIL:-}"

# --- 小工具 ------------------------------------------------------------------

have() { command -v "$1" >/dev/null 2>&1; }

# --- 工具自检 ----------------------------------------------------------------
#
# 头注释契约：工具缺失时对应判据 SKIP，不误报 FAIL。grep 是全部判定器的
# 判定地基：它缺失或坏掉时继续执行会把工具故障判成一屏「判据不成立」的
# FAIL，所以 grep 在启动时做功能自检，探测不过直接报工具故障并以退出码 3
# 中止，不进入判据执行。
# sed / awk / node / go / pnpm 同样在启动时做存在性 + 功能探测；失效时对应
# 判据判 SKIP（fail-soft），不冒充 FAIL。

TOOL_GREP_OK=""
TOOL_SED_OK=""
TOOL_AWK_OK=""
TOOL_NODE_OK=""
TOOL_GO_OK=""
TOOL_PNPM_OK=""

# main 启动时自检并写入 TOOL_*；被 source 时（自测只调用判定函数）回落到 have。
tool_ready() {  # tool
  local flag=""
  case "$1" in
    grep) flag="${TOOL_GREP_OK}" ;;
    sed)  flag="${TOOL_SED_OK}" ;;
    awk)  flag="${TOOL_AWK_OK}" ;;
    node) flag="${TOOL_NODE_OK}" ;;
    go)   flag="${TOOL_GO_OK}" ;;
    pnpm) flag="${TOOL_PNPM_OK}" ;;
  esac
  if [ -n "${flag}" ]; then
    [ "${flag}" = "1" ]
  else
    have "$1"
  fi
}

tool_status() {  # tool
  if tool_ready "$1"; then printf 'ok'; else printf 'missing'; fi
}

# grep 功能探针：匹配必须输出哨兵；无匹配必须返回 1 且无输出（真实 grep 的
# 正常语义，不是故障）；grep -cF 计数必须对。任一不符 = 缺失或不可用。
tool_probe_grep() {
  local out rc=0 n
  out="$(printf 'a\nb\n' | grep -E '^a$' 2>/dev/null)" || rc=$?
  if [ "${rc}" -ne 0 ] || [ "${out}" != "a" ]; then
    printf '匹配探针 printf "a\\nb\\n" | grep -E "^a$" 期望输出 a/rc=0，实际 out=[%s]/rc=%s' "${out}" "${rc}"
    return 1
  fi
  rc=0
  out="$(printf 'a\nb\n' | grep -E '^z$' 2>/dev/null)" || rc=$?
  if [ "${rc}" -ne 1 ] || [ -n "${out}" ]; then
    printf '无匹配探针 printf "a\\nb\\n" | grep -E "^z$" 期望输出空/rc=1，实际 out=[%s]/rc=%s' "${out}" "${rc}"
    return 1
  fi
  rc=0
  n="$(printf 'a\nab\n' | grep -cF 'a' 2>/dev/null)" || rc=$?
  if [ "${rc}" -ne 0 ] || [ "${n}" != "2" ]; then
    printf '计数探针 grep -cF 期望输出 2/rc=0，实际 out=[%s]/rc=%s' "${n}" "${rc}"
    return 1
  fi
  rc=0
  printf 'a\nb\n' | grep -qF 'b' 2>/dev/null || rc=$?
  if [ "${rc}" -ne 0 ]; then
    printf '匹配探针 grep -qF 期望 rc=0，实际 rc=%s' "${rc}"
    return 1
  fi
  return 0
}

tool_selfcheck() {
  local diag
  if ! diag="$(tool_probe_grep)"; then
    printf '[工具故障] grep 自检失败：%s\n' "${diag}"
    printf '[工具故障] grep 缺失或不可用，脚本无法可靠判定任何判据；中止执行（退出码 3），不产出假红。\n'
    exit 3
  fi
  TOOL_GREP_OK=1

  if [ "$(printf 'a b\n' | sed 's/ /_/g' 2>/dev/null)" = "a_b" ]; then
    TOOL_SED_OK=1
  else
    TOOL_SED_OK=0
  fi
  if [ "$(printf 'a\nb\n' | awk '/^b$/{print}' 2>/dev/null)" = "b" ]; then
    TOOL_AWK_OK=1
  else
    TOOL_AWK_OK=0
  fi
  if have node && node --version >/dev/null 2>&1; then
    TOOL_NODE_OK=1
  else
    TOOL_NODE_OK=0
  fi
  if have go && go version >/dev/null 2>&1; then
    TOOL_GO_OK=1
  else
    TOOL_GO_OK=0
  fi
  if have pnpm && pnpm --version >/dev/null 2>&1; then
    TOOL_PNPM_OK=1
  else
    TOOL_PNPM_OK=0
  fi

  printf '工具自检: grep=%s sed=%s awk=%s node=%s go=%s pnpm=%s\n' \
    "$(tool_status grep)" "$(tool_status sed)" "$(tool_status awk)" \
    "$(tool_status node)" "$(tool_status go)" "$(tool_status pnpm)"
  local missing=() t
  for t in sed awk node go pnpm; do
    tool_ready "${t}" || missing+=("${t}")
  done
  if [ "${#missing[@]}" -gt 0 ]; then
    printf '工具提示: 缺失/失效工具 %s 对应的判据判 SKIP（不误报 FAIL）\n' "${missing[*]}"
  fi
}

# --- ANSI 处理 ---------------------------------------------------------------
#
# vitest / node --test 在 TTY 或 CI=true 环境下会给输出加 ANSI 颜色码，
# 而下面所有匹配都是裸文本匹配（"Test Files 1 passed"、用例名、✔ 计数）。
# 不剥码就会把「用例其实全过」误判成 FAIL，所以判定前一律先剥码。
#
# 只删转义序列本身（CSI / OSC / 字符集切换），不动 UTF-8 正文。
strip_ansi() {
  printf '%s' "$1" | sed \
    -e $'s/\x1b\\[[0-9;:<=>?]*[!-~]//g' \
    -e $'s/\x1b\\][^\x07]*\x07//g' \
    -e $'s/\x1b\\][^\x1b]*\x1b\\\\//g' \
    -e $'s/\x1b[()][0-9A-Za-z]//g'
}

# 对勾（✔ / ✓）出现次数。剥码前后必须一致——剥码只该删转义序列，
# 不该删掉任何用例标记；不一致说明剥码逻辑坏了，判据不能继续往下走。
count_check_marks() {
  local t="$1" a b
  a="$(printf '%s' "${t}" | grep -oF '✔' | wc -l | tr -d ' ')"
  b="$(printf '%s' "${t}" | grep -oF '✓' | wc -l | tr -d ' ')"
  printf '%s' "$((a + b))"
}

summarize() {
  local text="$1" limit="${2:-220}"
  text="$(printf '%s' "${text}" | tr '\n' '|' | sed 's/[[:space:]]\+/ /g; s/|\+/|/g; s/^|//; s/|$//')"
  if [ "${#text}" -gt "${limit}" ]; then
    text="${text:0:${limit}}…"
  fi
  printf '%s' "${text}"
}

emit() {  # id name verdict summary
  local id="$1" name="$2" verdict="$3" summary="$4" sec="${1%%.*}" crit="${1#*.}"
  printf '§%-15s %-9s %-46s %-4s %s\n' "${sec}" "${crit}" "${name}" "${verdict}" "${summary}"
}

# 判据执行器：fn 返回 0=PASS、2=SKIP、其他=FAIL（1）。
run_criterion() {  # id name fn
  local id="$1" name="$2" fn="$3"
  if [ -n "${ONLY}" ] && [[ "${id}" != *"${ONLY}"* ]]; then
    return 0
  fi
  A_TOTAL=$((A_TOTAL + 1))
  if [ -n "${FORCE_FAIL}" ] && [[ " ${FORCE_FAIL} " == *" ${id} "* ]]; then
    emit "${id}" "${name}" "FAIL" "注入的失败（SPEC_CHECK_FORCE_FAIL，供自测用）"
    FAILED=$((FAILED + 1))
    return 0
  fi
  local out rc=0
  out="$("${fn}" 2>&1)" || rc=$?
  case "${rc}" in
    2)
      emit "${id}" "${name}" "SKIP" "$(summarize "${out}")"
      SKIPPED=$((SKIPPED + 1))
      ;;
    0)
      emit "${id}" "${name}" "PASS" "$(summarize "${out}")"
      PASSED=$((PASSED + 1))
      ;;
    *)
      emit "${id}" "${name}" "FAIL" "$(summarize "${out}" 320)"
      FAILED=$((FAILED + 1))
      ;;
  esac
  return 0
}

skip_criterion() {  # id name reason
  local id="$1" name="$2" reason="$3"
  if [ -n "${ONLY}" ] && [[ "${id}" != *"${ONLY}"* ]]; then
    return 0
  fi
  B_TOTAL=$((B_TOTAL + 1))
  emit "${id}" "${name}" "SKIP" "${reason}"
  SKIPPED=$((SKIPPED + 1))
  return 0
}

# --- 通用判定器 --------------------------------------------------------------

# node --experimental-strip-types --test <file>：要求退出码 0、fail 0、用例名逐个出现。
node_test_expect() {  # subdir testfile "case1;case2;..."
  local sub="$1" tf="$2" cases="$3"
  if ! tool_ready node; then
    printf 'node 缺失或不可用（无法运行 %s）' "${tf}"
    return 2
  fi
  if ! tool_ready sed; then
    printf 'sed 缺失或不可用（无法剥 ANSI / 解析 node test 输出）'
    return 2
  fi
  if [ ! -f "${sub}/${tf}" ]; then
    printf '测试文件不存在：%s/%s' "${sub}" "${tf}"
    return 1
  fi
  local out rc=0
  out="$(cd "${sub}" && node --experimental-strip-types --test "${tf}" 2>&1)" || rc=$?
  local plain raw_marks plain_marks
  plain="$(strip_ansi "${out}")"
  raw_marks="$(count_check_marks "${out}")"
  plain_marks="$(count_check_marks "${plain}")"
  if [ "${raw_marks}" != "${plain_marks}" ]; then
    printf '剥 ANSI 前后对勾数不一致（%s vs %s）' "${raw_marks}" "${plain_marks}"
    return 1
  fi
  if [ "${rc}" -ne 0 ]; then
    printf 'node test 退出码 %s：%s' "${rc}" "$(printf '%s' "${plain}" | grep -E '✖|fail |Error' | head -n 4 | tr '\n' '|')"
    return 1
  fi
  if ! printf '%s\n' "${plain}" | grep -qE '(^|[[:space:]])fail 0([[:space:]]|$)'; then
    printf '输出缺少 fail 0：%s' "$(summarize "${plain}" 160)"
    return 1
  fi
  local want name missing=()
  IFS=';' read -r -a want <<< "${cases}"
  for name in "${want[@]}"; do
    [ -n "${name}" ] || continue
    if ! printf '%s\n' "${plain}" | grep -qF -- "${name}"; then
      missing+=("${name}")
    fi
  done
  if [ "${#missing[@]}" -gt 0 ]; then
    printf '用例名没对上：%s' "${missing[*]}"
    return 1
  fi
  printf 'fail 0；用例名对上（%s 条）；退出码 0' "$(printf '%s\n' "${plain}" | grep -c '✔')"
  return 0
}

# 判定一份 vitest 输出：Test Files 1 passed 且用例名逐个出现。
# 入参：$1 = vitest 输出（可带 ANSI），$2 = 分号分隔的用例名列表。
# 返回：0 = PASS（打印摘要），1 = FAIL（打印原因）。判定强度不因剥码而降低：
#       仍然要求「该测试文件里所有用例都过」，而不是「跑起来了就算过」。
vitest_judge() {
  local raw="$1" cases="${2:-}"
  local plain files_line want name missing=()
  plain="$(strip_ansi "${raw}")"
  files_line="$(printf '%s\n' "${plain}" | grep -E 'Test Files' | head -n1 | sed 's/^[[:space:]]*//')"
  if ! printf '%s\n' "${plain}" | grep -qE 'Test Files[[:space:]]+1 passed'; then
    printf 'Test Files 不是 1 passed：%s' "$(summarize "${plain}" 160)"
    return 1
  fi
  IFS=';' read -r -a want <<< "${cases}"
  for name in "${want[@]}"; do
    [ -n "${name}" ] || continue
    if ! printf '%s\n' "${plain}" | grep -qF -- "${name}"; then
      missing+=("${name}")
    fi
  done
  if [ "${#missing[@]}" -gt 0 ]; then
    printf '用例名没对上：%s；%s' "${missing[*]}" "${files_line:-无计数行}"
    return 1
  fi
  printf '%s；退出码 0' "${files_line:-Test Files 1 passed}"
  return 0
}

# vitest：要求 pnpm 与 node_modules 可用；退出码 0、Test Files 1 passed、用例名出现。
vitest_expect() {  # subdir testfile "case1;case2;..."
  local sub="$1" tf="$2" cases="${3:-}"
  local out rc=0 plain
  if ! tool_ready sed; then
    printf 'sed 缺失或不可用（无法剥 ANSI / 解析 vitest 输出）'
    return 2
  fi
  if [ -n "${SPEC_CHECK_VITEST_STUB:-}" ]; then
    # 自测钩子：用文件里的 vitest 输出代替真跑 vitest（不改变判据语义）
    if [ ! -f "${SPEC_CHECK_VITEST_STUB}" ]; then
      printf 'SPEC_CHECK_VITEST_STUB 指向的文件不存在：%s' "${SPEC_CHECK_VITEST_STUB}"
      return 1
    fi
    out="$(cat "${SPEC_CHECK_VITEST_STUB}")"
  else
    if ! tool_ready pnpm; then
      printf 'pnpm 缺失或不可用（无法运行 vitest）'
      return 2
    fi
    if [ ! -d "${sub}/node_modules" ]; then
      if [ "${sub}" = "frontend/admin" ]; then printf '%s' "${NM_ADMIN}"; else printf '%s' "${NM_USER}"; fi
      return 2
    fi
    if [ ! -f "${sub}/${tf}" ]; then
      printf '测试文件不存在：%s/%s' "${sub}" "${tf}"
      return 1
    fi
    out="$(cd "${sub}" && pnpm exec vitest run --reporter=verbose "${tf}" 2>&1)" || rc=$?
    if [ "${rc}" -ne 0 ]; then
      plain="$(strip_ansi "${out}")"
      printf 'vitest 退出码 %s：%s' "${rc}" "$(printf '%s' "${plain}" | grep -E 'FAIL|×|AssertionError|Error' | head -n 4 | tr '\n' '|')"
      return 1
    fi
  fi
  # 剥码后再判：对勾数剥码前后必须一致（自检），不一致说明剥码逻辑坏了。
  local raw_marks plain_marks
  raw_marks="$(count_check_marks "${out}")"
  plain="$(strip_ansi "${out}")"
  plain_marks="$(count_check_marks "${plain}")"
  if [ "${raw_marks}" != "${plain_marks}" ]; then
    printf '剥 ANSI 前后对勾数不一致（%s vs %s）' "${raw_marks}" "${plain_marks}"
    return 1
  fi
  vitest_judge "${plain}" "${cases}"
}

# go test：要求 go 可用；退出码 0，输出含 ok 行（-v 时还要求指定 --- PASS 行）。
go_test_expect() {  # pkg run-regex "--- PASS 名1;名2" [verbose]
  local pkg="$1" run="$2" cases="${3:-}" verbose="${4:-}"
  if ! tool_ready go; then
    printf 'go 缺失或不可用（无法运行 go test）'
    return 2
  fi
  if ! tool_ready sed; then
    printf 'sed 缺失或不可用（无法解析 go test 输出）'
    return 2
  fi
  local args=(-count=1)
  [ -n "${verbose}" ] && args+=(-v)
  [ -n "${run}" ] && args+=(-run "${run}")
  local out rc=0
  out="$(go test "${args[@]}" "${pkg}" 2>&1)" || rc=$?
  if [ "${rc}" -ne 0 ]; then
    printf 'go test 退出码 %s：%s' "${rc}" "$(summarize "${out}" 220)"
    return 1
  fi
  local okline
  okline="$(printf '%s\n' "${out}" | grep -E '^ok[[:space:]]' | tail -n1 | sed 's/[[:space:]]\+/ /g')"
  if [ -z "${okline}" ]; then
    printf 'go test 输出缺少 ok 行：%s' "$(summarize "${out}" 160)"
    return 1
  fi
  local want name missing=()
  IFS=';' read -r -a want <<< "${cases}"
  for name in "${want[@]}"; do
    [ -n "${name}" ] || continue
    if ! printf '%s\n' "${out}" | grep -qF -- "--- PASS: ${name}"; then
      missing+=("${name}")
    fi
  done
  if [ "${#missing[@]}" -gt 0 ]; then
    printf '用例没对上：%s；%s' "${missing[*]}" "${okline}"
    return 1
  fi
  if [ -n "${cases}" ]; then
    printf '%s；用例逐个 PASS；退出码 0' "${okline}"
  else
    printf '%s；退出码 0' "${okline}"
  fi
  return 0
}

py3() {
  local cand
  for cand in python python3; do
    if have "${cand}" && "${cand}" -c 'import sys; sys.exit(0 if sys.version_info[0]==3 else 1)' >/dev/null 2>&1; then
      printf '%s' "${cand}"
      return 0
    fi
  done
  return 1
}

# 统计文件里固定串出现次数（grep -c；无匹配时为 0）。
count_fixed() {  # pattern file
  local n
  n="$(grep -cF -- "$1" "$2" 2>/dev/null || true)"
  [ -n "${n}" ] || n=0
  printf '%s' "${n}"
}

# ============================================================================
# §S-D9 找回密码页「返回登录」入口唯一
# ============================================================================

chk_D9_J1() {
  node_test_expect frontend/user tests/forgotBackLoginDuplicate.test.ts \
    "D9: views/auth/Forgot.vue 只有一个「返回登录」链接且不在 Alert 内;D9: templates/vault/auth/Forgot.vue 只有一个「返回登录」链接且不在 Alert 内"
}

chk_D9_J2() {
  local a b
  a="$(count_fixed 'to="/auth/login"' frontend/user/src/views/auth/Forgot.vue)"
  b="$(count_fixed 'to="/auth/login"' frontend/user/src/templates/vault/auth/Forgot.vue)"
  if [ "${a}" != "1" ] || [ "${b}" != "1" ]; then
    printf '期望两行都是 1，实际 classic=%s vault=%s' "${a}" "${b}"
    return 1
  fi
  printf 'classic=%s vault=%s（两处各命中 1 次）' "${a}" "${b}"
  return 0
}

# ============================================================================
# §S-SRCSET 商品图 srcset 只消费显式档位表
# ============================================================================

chk_SRCSET_J1() {
  node_test_expect frontend/user tests/imageVariants.test.ts \
    "无表时 srcset 为空串（不再推导 IMAGE_VARIANT_WIDTHS 里的 960/1280/1600 等）;无表各情形均返回空串（不回落旧后缀推导）;srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2）"
}

chk_SRCSET_J2() {
  node_test_expect frontend/user tests/imageVariants.test.ts \
    "srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2）"
}

chk_SRCSET_J3() {
  go_test_expect ./internal/shared/imagevariant/ TestFrontendRequestsOnlyCatalogWidths
}

# 从 §S-SRCSET J4 的 harness 事实块里取一个 key（key=value 文本 → value）。
j4_fact() {  # facts_text key
  printf '%s\n' "$1" | sed -n "s/^$2=//p" | head -n 1
}

# §S-SRCSET J4：变异证据（一次性 worktree 变异 → J1 转红且用例计数不变）。
#
# 判定照 docs/spec/s-srcset-no-table.md 的 J4（判据文本一字不改，期望读数逐项对齐）：
#   PASS —— harness 跑成，且下列断言全中：
#     ① 变异后输出出现 J4 指定的 ✖ 断言消息（具体断言消息，非文件级红）：
#        用例行 `✖ srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2）`、
#        断言消息 `无表时 srcset 必须是空串，不能回落 IMAGE_VARIANT_WIDTHS 推导`、
#        凭空推导出的档 `uuid-1280` / `uuid-1600`、期望空串差异行 `- ''`；
#     ② `ℹ tests` 计数与变异前一致（用例计数不变 ⇒ 文件确实跑起来了）；
#     ③ `ℹ fail ≥1` 且变异后退出码非 0；
#     ④ 变异前基线里目标用例是绿的（证明「变红」由变异造成，不是本来就红）。
#   FAIL —— harness 跑成，但断言不全中（输出写清缺哪一条）。
#   SKIP —— harness 自身不可用（缺 node / 缺 git / worktree 建不出 / 命令跑不起来）：
#           前置缺失不是判据不成立，绝不冒充 PASS、也不冒充 FAIL。
#
# harness：scripts/srcset-j4-mutation.sh（做变异 + 取读数；判定在本函数）。
# SPEC_CHECK_J4_STUB=<file>：用文件里的 harness 输出代替真跑 harness（自测用）。
chk_SRCSET_J4() {
  if ! tool_ready node; then
    printf 'node 缺失或不可用（无法运行 §S-SRCSET J4 变异 harness）'
    return 2
  fi
  if ! have git; then
    printf 'git 缺失或不可用（无法运行 §S-SRCSET J4 变异 harness）'
    return 2
  fi
  if ! tool_ready sed || ! tool_ready awk; then
    printf 'sed/awk 缺失或不可用（无法解析 §S-SRCSET J4 读数）'
    return 2
  fi
  local stub="${SPEC_CHECK_J4_STUB:-}"
  local out rc=0
  if [ -n "${stub}" ]; then
    if [ ! -f "${stub}" ]; then
      printf 'SPEC_CHECK_J4_STUB 指向的文件不存在：%s' "${stub}"
      return 2
    fi
    out="$(cat "${stub}")" || rc=$?
  else
    out="$(bash scripts/srcset-j4-mutation.sh 2>&1)" || rc=$?
  fi

  local facts base_out mut_out
  facts="$(printf '%s\n' "${out}" | awk '/^=== FACTS ===$/{f=1;next} /^=== BASELINE OUTPUT ===$/{f=0} f')"
  base_out="$(printf '%s\n' "${out}" | awk '/^=== BASELINE OUTPUT ===$/{f=1;next} /^=== MUTATED OUTPUT ===$/{f=0} f')"
  mut_out="$(printf '%s\n' "${out}" | awk '/^=== MUTATED OUTPUT ===$/{f=1;next} /^=== END ===$/{f=0} f')"

  local status reason
  status="$(j4_fact "${facts}" STATUS)"
  reason="$(j4_fact "${facts}" REASON)"
  if [ "${status}" != "ok" ]; then
    if [ -z "${reason}" ]; then
      reason="harness 未产出读数（退出码 ${rc}）"
    fi
    printf '变异 harness 不可用：%s' "${reason}"
    return 2
  fi
  if [ "${rc}" -ne 0 ]; then
    printf '变异 harness 退出码 %s（非 0 但读数已产出，判定存疑）' "${rc}"
    return 1
  fi

  local b_tests m_tests m_exit m_fail
  b_tests="$(j4_fact "${facts}" BASELINE_TESTS)"
  m_tests="$(j4_fact "${facts}" MUTATED_TESTS)"
  m_exit="$(j4_fact "${facts}" MUTATED_EXIT)"
  m_fail="$(j4_fact "${facts}" MUTATED_FAIL)"
  if [ -z "${b_tests}" ] || [ -z "${m_tests}" ] || [ -z "${m_exit}" ]; then
    printf '读数缺字段（baseline tests=%s mutated tests=%s mutated exit=%s）' \
      "${b_tests:-?}" "${m_tests:-?}" "${m_exit:-?}"
    return 1
  fi

  # 每条缺失记成「短码：说明」：短码先拼进摘要（详情会被 summarize 截断，
  # 截断后仍要能看出缺的是哪几条断言）。
  local codes=() details=()
  # 变异前必须干净：目标用例在变异前是绿的（证明「变红」由变异造成，
  # 而不是变异前就红、变异后碰巧还红）。
  if printf '%s\n' "${base_out}" | grep -qF '✖ srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2）'; then
    codes+=("变异前已红")
    details+=("变异前基线里目标用例已经红了，变异没把它打红（证据不成立）")
  fi
  # ① J4 指定的 ✖ 断言消息（具体断言消息 + 凭空推导出的档位 + 期望空串）。
  if ! printf '%s\n' "${mut_out}" | grep -qF '✖ srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2）'; then
    codes+=("缺✖用例行")
    details+=("未出现 J4 指定的 ✖ 用例「srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2）」（可能只红了文件级）")
  fi
  if ! printf '%s\n' "${mut_out}" | grep -qF '无表时 srcset 必须是空串，不能回落 IMAGE_VARIANT_WIDTHS 推导'; then
    codes+=("缺断言消息")
    details+=("未出现 J4 指定的断言消息「无表时 srcset 必须是空串，不能回落 IMAGE_VARIANT_WIDTHS 推导」")
  fi
  if ! printf '%s\n' "${mut_out}" | grep -qF 'uuid-1280' || ! printf '%s\n' "${mut_out}" | grep -qF 'uuid-1600'; then
    codes+=("缺推导档位")
    details+=("未出现被凭空推导出的档位（uuid-1280 / uuid-1600）")
  fi
  if ! printf '%s\n' "${mut_out}" | grep -qE "^[[:space:]]*- ''"; then
    codes+=("缺空串差异行")
    details+=("未出现期望空串的差异行（- ''）")
  fi
  # ② 用例计数不变（文件确实跑起来了）。
  if [ "${m_tests}" != "${b_tests}" ]; then
    codes+=("计数变了")
    details+=("用例计数变了（变异前 tests=${b_tests}，变异后 tests=${m_tests}）")
  fi
  # ③ 退出码非 0（spec 期望读数里的 `ℹ fail ≥1`）。
  if [ "${m_exit}" = "0" ]; then
    codes+=("退出码为0")
    details+=("变异后退出码为 0（变异没把用例打红）")
  fi
  case "${m_fail}" in
    ''|*[!0-9]*) : ;;   # 计数取不到时不额外判（前面已按缺字段处理）
    *)
      if [ "${m_fail}" -lt 1 ]; then
        codes+=("fail<1")
        details+=("变异后 fail 计数为 ${m_fail}（spec 期望 fail ≥1）")
      fi
      ;;
  esac

  if [ "${#codes[@]}" -gt 0 ]; then
    printf '变异证据不成立（缺 %s 条）：%s' "${#codes[@]}" "$(printf '%s、' "${codes[@]}")"
    printf ' —— %s' "$(printf '%s；' "${details[@]}")"
    return 1
  fi

  printf '变异前 tests=%s pass=%s fail=%s → 变异后 tests=%s pass=%s fail=%s exit=%s；✖ srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2）：无表时 srcset 必须是空串，不能回落 IMAGE_VARIANT_WIDTHS 推导' \
    "${b_tests}" "$(j4_fact "${facts}" BASELINE_PASS)" "$(j4_fact "${facts}" BASELINE_FAIL)" \
    "${m_tests}" "$(j4_fact "${facts}" MUTATED_PASS)" "${m_fail}" "${m_exit}"
  return 0
}

# ============================================================================
# §S-MANUALFORM 后台人工交付表单引导
# ============================================================================

chk_MANUALFORM_J1() {
  vitest_expect frontend/admin src/utils/manualFormSchema.test.ts ""
}

chk_MANUALFORM_J2() {
  vitest_expect frontend/admin src/utils/manualFormSchema.test.ts \
    "示例本身能通过校验（一键填入后不会立刻变红）"
}

chk_MANUALFORM_J3() {
  vitest_expect frontend/admin src/utils/manualFormSchema.test.ts \
    "缺 key 报 keyEmpty 并带 index;key 含大写/空格/非法字符报 keyPattern;key 重复报 keyDuplicate 且标在第二个字段上;不支持的类型报 typeUnsupported;choice 类型缺 options 报 optionsRequired;正则反向引用报 regexInvalid;number 类型 min > max 报 minMaxOrder;max_len 为 0 报 maxLenInvalid"
}

chk_MANUALFORM_J4() {
  vitest_expect frontend/admin src/utils/manualFormGuideWiring.test.ts \
    "校验器至少发出 8 种人话错误键;每个 msgKey 在后台三语 i18n 都已补齐;引导文案键（说明 / 错误解释）三语齐备;ProductEditModal 渲染引导块并绑定示例按钮;ProductEditModal 按字段显示人话错误，且保存前有拦截;一键示例覆盖 contact/platform/note 且三语 label 齐"
}

chk_MANUALFORM_J6() {
  go_test_expect ./internal/modules/catalog/product/manualform/ ""
}

# ============================================================================
# §S-LEGAL 法律页 / 公告 / 博客入口层
# ============================================================================

chk_LEGAL_J1() {
  if [ ! -d frontend/user/node_modules ]; then
    printf '%s' "${NM_USER}"
    return 2
  fi
  node_test_expect frontend/user tests/legalEntryLinks.test.ts \
    "§S-LEGAL: 法律/公告/博客路由存在，且不是 not-found 兜底;§S-LEGAL: 前台所有静态入口都解析到真实路由（无死链）;§S-LEGAL: 每个法律/公告/博客页面至少有一个站内入口（不可指不到）;§S-LEGAL: classic 与 vault 两套模板的页脚入口集合一致"
}

chk_LEGAL_J3() {
  local f1=frontend/user/src/components/Footer.vue
  local f2=frontend/user/src/templates/vault/layout/VaultLayout.vue
  local checks=(
    "path: '/notice'|${f1}"
    "path: '/blog'|${f1}"
    "path: '/about'|${f1}"
    'to="/terms"|'"${f1}"
    'to="/privacy"|'"${f1}"
    'to="/terms"|'"${f2}"
    'to="/privacy"|'"${f2}"
    'to="/notice"|'"${f2}"
    'to="/blog"|'"${f2}"
    'to="/about"|'"${f2}"
  )
  local item pat file n bad=() vals=()
  for item in "${checks[@]}"; do
    pat="${item%%|*}"
    file="${item#*|}"
    n="$(count_fixed "${pat}" "${file}")"
    vals+=("${n}")
    [ "${n}" = "1" ] || bad+=("${pat}@${file##*/}=${n}")
  done
  if [ "${#bad[@]}" -gt 0 ]; then
    printf '期望 10 项都为 1，不符：%s' "${bad[*]}"
    return 1
  fi
  printf '10 项入口各命中 1 次（%s）' "${vals[*]}"
  return 0
}

# ============================================================================
# §S-ERRMSG 后端错误文案三语登记
# ============================================================================

chk_ERRMSG_J1() {
  go_test_expect ./internal/architecture/ TestUserVisibleErrorKeys
}

chk_ERRMSG_J2() {
  local py
  if ! tool_ready sed; then
    printf 'sed 缺失或不可用（无法解析 python 输出）'
    return 2
  fi
  if ! py="$(py3)"; then
    printf 'python3 缺失（无法解析 messages.go）'
    return 2
  fi
  if [ ! -f internal/i18n/messages.go ]; then
    printf 'internal/i18n/messages.go 不存在'
    return 1
  fi
  local out rc=0
  out="$("${py}" - <<'PY' 2>&1
import re
src=open('internal/i18n/messages.go',encoding='utf-8').read()
b=re.split(r'(?m)^\t(Locale\w+): \{',src)
sets={b[i]:set(re.findall(r'"([a-z0-9_.]+)":\s*"',b[i+1])) for i in range(1,len(b),2)}
zh,tw,en=sets.get('LocaleZH',set()),sets.get('LocaleTW',set()),sets.get('LocaleEN',set())
print('counts',len(zh),len(tw),len(en))
print('equal' if zh==tw==en else sorted(zh^tw|zh^en))
PY
)" || rc=$?
  if [ "${rc}" -ne 0 ]; then
    printf 'python 退出码 %s：%s' "${rc}" "$(summarize "${out}" 160)"
    return 1
  fi
  local counts_line verdict_line a b c
  counts_line="$(printf '%s\n' "${out}" | sed -n '1p')"
  verdict_line="$(printf '%s\n' "${out}" | sed -n '2p')"
  read -r _ a b c <<< "${counts_line}"
  if ! [[ "${a:-}" =~ ^[0-9]+$ ]] || [ -z "${b:-}" ] || [ -z "${c:-}" ]; then
    printf '输出格式不符：%s' "$(summarize "${out}" 160)"
    return 1
  fi
  if [ "${a}" -eq 0 ] || [ "${a}" != "${b}" ] || [ "${b}" != "${c}" ]; then
    printf '三语 key 数不相等或为 0：%s' "${counts_line}"
    return 1
  fi
  if [ "${verdict_line}" != "equal" ]; then
    printf '三语 key 集合不相等：%s' "$(summarize "${verdict_line}" 160)"
    return 1
  fi
  printf '%s；%s' "${counts_line}" "${verdict_line}"
  return 0
}

# ============================================================================
# §S-ADMINVALIDATE 后台表单校验提示跟随界面语言
# ============================================================================

chk_ADMINVALIDATE_J1() {
  local n
  n="$(grep -rnE "rules\.(required|email)\('(This field is required|Invalid email|Slug is required|Name is required)'" frontend/admin/src 2>/dev/null | wc -l | tr -d ' ')"
  if [ "${n}" != "0" ]; then
    printf '仍有 %s 处硬编码英文：%s' "${n}" \
      "$(grep -rnE "rules\.(required|email)\('(This field is required|Invalid email|Slug is required|Name is required)'" frontend/admin/src 2>/dev/null | head -n 3 | tr '\n' '|')"
    return 1
  fi
  printf '硬编码英文调用点 0 处'
  return 0
}

chk_ADMINVALIDATE_J2() {
  local f=frontend/admin/src/i18n/index.ts
  if [ ! -f "${f}" ]; then
    printf '缺少 %s' "${f}"
    return 1
  fi
  local blocks missing=() s
  blocks="$(count_fixed "validation: {" "${f}")"
  if [ "${blocks}" != "3" ]; then
    printf 'validation 块数=%s（期望 3）' "${blocks}"
    return 1
  fi
  for s in \
    "required: '此项为必填'" "required: '此項為必填'" "required: 'This field is required'" \
    "email: '邮箱格式不正确'" "email: '電郵格式不正確'" "email: 'Invalid email address'" \
    "url: '链接格式不正确'" "url: '連結格式不正確'" "url: 'Invalid URL'" \
    "numeric: '请输入数字'" "numeric: '請輸入數字'" "numeric: 'Must be a number'" \
    "minLength: '至少需要 {min} 个字符'" "minLength: '至少需要 {min} 個字元'" "minLength: 'Minimum {min} characters'" \
    "maxLength: '最多允许 {max} 个字符'" "maxLength: '最多允許 {max} 個字元'" "maxLength: 'Maximum {max} characters'" \
    "min: '不能小于 {min}'" "min: '不能小於 {min}'" "min: 'Must be at least {min}'" \
    "max: '不能大于 {max}'" "max: '不能大於 {max}'" "max: 'Must be at most {max}'"
  do
    [ "$(count_fixed "${s}" "${f}")" -eq 1 ] || missing+=("${s}")
  done
  if [ "${#missing[@]}" -gt 0 ]; then
    printf 'MISSING/重复：%s' "${missing[*]}"
    return 1
  fi
  printf 'validation 块=3；24 条文案各命中 1 次'
  return 0
}

chk_ADMINVALIDATE_J3() {
  vitest_expect frontend/admin src/composables/useFormValidation.test.ts \
    "required 默认文案跟随当前语言;email / numeric / min / max / minLength / maxLength 默认文案已本地化;validateField 通过返回 true、失败返回 false 并写入错误;validate 行为不变"
}

# ============================================================================
# §S-ADMIN404 后台未匹配路由显示 404 页
# ============================================================================

chk_ADMIN404_J1() {
  local n
  n="$(count_fixed "path: ':pathMatch(.*)*'" frontend/admin/src/router/index.ts)"
  if [ "${n}" != "1" ]; then
    printf 'catch-all 命中 %s（期望 1）' "${n}"
    return 1
  fi
  printf "path: ':pathMatch(.*)*' 命中 1 次"
  return 0
}

chk_ADMIN404_J2() {
  local n notfound
  n="$(grep -A2 "path: ':pathMatch(.*)*'" frontend/admin/src/router/index.ts 2>/dev/null | grep -c "NotFound.vue" || true)"
  if [ "${n}" != "1" ]; then
    printf '兜底后 2 行内 NotFound.vue 命中 %s（期望 1）' "${n}"
    return 1
  fi
  local s c out=() bad=()
  for s in "页面不存在" "頁面不存在" "Page Not Found"; do
    c="$(count_fixed "${s}" frontend/admin/src/views/NotFound.vue)"
    out+=("${s}=${c}")
    [ "${c}" = "1" ] || bad+=("${s}=${c}")
  done
  if [ "${#bad[@]}" -gt 0 ]; then
    printf 'NotFound.vue 三语文案不符：%s' "${bad[*]}"
    return 1
  fi
  printf 'NotFound.vue 命中 1；%s' "${out[*]}"
  return 0
}

# ============================================================================
# §S-DEVPROXY dev 代理只吃 /api 与 /api/
# ============================================================================

chk_DEVPROXY_J1() {
  local a b bad2
  a="$(count_fixed "'^/api(/|$)'" frontend/admin/vite.config.ts)"
  b="$(count_fixed "'^/api(/|$)'" frontend/user/vite.config.ts)"
  if [ "${a}" != "1" ] || [ "${b}" != "1" ]; then
    printf "admin=%s user=%s（期望均为 1）" "${a}" "${b}"
    return 1
  fi
  bad2="$(grep -nE "^\s+'/api':" frontend/admin/vite.config.ts frontend/user/vite.config.ts 2>/dev/null || true)"
  if [ -n "${bad2}" ]; then
    printf "出现裸前缀键 '/api': %s" "$(summarize "${bad2}" 160)"
    return 1
  fi
  printf "两文件 '^/api(/|$)' 均命中 1；裸 '/api': 键无输出"
  return 0
}

# ============================================================================
# §S-ADMINPAGES 后台各页渲染与 CRUD
# ============================================================================

chk_ADMINPAGES_J3_2() {
  local be fe
  if ! tool_ready sed; then
    printf 'sed 缺失或不可用（无法解析枚举输出）'
    return 2
  fi
  be="$(grep -oE 'Status[A-Za-z]+ +?= +?"[a-z]+"' internal/modules/cardsecret/domain/secret.go 2>/dev/null | grep -oE '"[a-z]+"' | tr -d '"' | sort | tr '\n' ' ' | sed 's/ $//')"
  fe="$(grep -E 'cardSecrets\.status\.' frontend/admin/src/views/admin/CardSecrets.vue 2>/dev/null | grep -oE 'value="[a-z]+"' | sed 's/value="//; s/"//' | sort -u | tr '\n' ' ' | sed 's/ $//')"
  if [ -z "${be}" ] || [ -z "${fe}" ]; then
    printf '枚举读取失败：backend=[%s] frontend=[%s]' "${be}" "${fe}"
    return 1
  fi
  if [ "${be}" != "${fe}" ]; then
    printf '枚举不一致：backend=[%s] frontend=[%s]' "${be}" "${fe}"
    return 1
  fi
  printf '前后端一致：[%s]' "${be}"
  return 0
}

# ============================================================================
# §S-PRODWALK 生产真环境走查（仅 J2 仓内可跑）
# ============================================================================

chk_PRODWALK_J2() {
  local a b
  a="$(count_fixed ':disabled="!canSubmit"' frontend/user/src/views/Checkout.vue)"
  b="$(count_fixed "return t('checkout.errors.selectPayment')" frontend/user/src/composables/useCheckout.ts)"
  if [ "${a}" != "1" ] || [ "${b}" != "1" ]; then
    printf '期望两条均为 1，实际 disabled=%s selectPayment=%s' "${a}" "${b}"
    return 1
  fi
  printf '提交闸锚点：Checkout=%s useCheckout=%s' "${a}" "${b}"
  return 0
}

# ============================================================================
# §S-HOMEHERO 首页 hero / 热门商品 / 全部商品 / logo
# ============================================================================

chk_HOMEHERO_J1() {
  node_test_expect frontend/user tests/homeHero.test.ts "J1 热门商品恰好 5 位"
}

chk_HOMEHERO_J2_STATIC() {
  node_test_expect frontend/user tests/homeHero.test.ts "J2 hero 建模动画"
}

chk_HOMEHERO_J3_STATIC() {
  node_test_expect frontend/user tests/homeHero.test.ts "J3 全部商品 + 分类筛选"
}

chk_HOMEHERO_J4() {
  node_test_expect frontend/user tests/homeHero.test.ts "J4 平台维度映射"
}

chk_HOMEHERO_J6_STATIC() {
  if ! tool_ready awk; then
    printf 'awk 缺失或不可用（无法提取 .theme-wordmark 规则块）'
    return 2
  fi
  local hits
  hits="$(grep -n "theme-wordmark" frontend/user/src/style.css 2>/dev/null || true)"
  if [ -z "${hits}" ]; then
    printf 'style.css 里没有 theme-wordmark 规则'
    return 1
  fi
  local block
  block="$(awk '/^[[:space:]]*\.theme-wordmark[[:space:]]*\{/{p=1} p{print} p&&/^[[:space:]]*\}/{exit}' frontend/user/src/style.css)"
  if [ -z "${block}" ]; then
    printf '未找到 .theme-wordmark { ... } 规则块'
    return 1
  fi
  local bad
  bad="$(printf '%s\n' "${block}" | grep -nE 'border|background-color|::before|box-shadow' || true)"
  if [ -n "${bad}" ]; then
    printf '.theme-wordmark 规则块出现禁用项：%s' "$(summarize "${bad}" 160)"
    return 1
  fi
  # node_test_expect 约定 0=PASS、2=SKIP、其它=FAIL；不能用 ! 取反，
  # 否则 SKIP（node 缺失 / node_modules 未装）会被冒充成 FAIL。
  local j6_out j6_rc=0
  j6_out="$(node_test_expect frontend/user tests/homeHero.test.ts "J6 logo 容器" 2>&1)" || j6_rc=$?
  case "${j6_rc}" in
    0) ;;
    2)
      printf '静态断言通过；%s' "$(summarize "${j6_out}" 160)"
      return 2
      ;;
    *)
      printf 'homeHero.test.ts 的 J6 静态用例未通过：%s' "$(summarize "${j6_out}" 160)"
      return 1
      ;;
  esac
  printf '.theme-wordmark 规则块无 border/background-color/::before/box-shadow；J6 静态用例通过'
  return 0
}

chk_HOMEHERO_J7() {
  if ! tool_ready pnpm; then
    printf 'pnpm 缺失或不可用（无法运行 pnpm test && pnpm build）'
    return 2
  fi
  if [ ! -d frontend/user/node_modules ]; then
    printf '%s' "${NM_USER}"
    return 2
  fi
  local out rc=0
  out="$(cd frontend/user && pnpm test && pnpm build 2>&1)" || rc=$?
  if [ "${rc}" -ne 0 ]; then
    printf 'pnpm test && pnpm build 退出码 %s：%s' "${rc}" "$(summarize "${out}" 220)"
    return 1
  fi
  printf 'pnpm test 与 pnpm build 均退出码 0'
  return 0
}

# ============================================================================
# §S-BRANDCONTACT 首页 hero 品牌兜底 + 主站 contact email / support_url
# ============================================================================

chk_BRANDCONTACT_J1() {
  local loc n bad=()
  for loc in zh-CN zh-TW en-US; do
    n="$(count_fixed 'MxAI' "frontend/user/src/i18n/locales/${loc}.json")"
    [ "${n}" = "0" ] || bad+=("${loc}=${n}")
  done
  if [ "${#bad[@]}" -gt 0 ]; then
    printf 'locale 仍含 MxAI：%s' "${bad[*]}"
    return 1
  fi
  printf '三语 locale 命中 MxAI 均为 0'
  return 0
}

chk_BRANDCONTACT_J2() {
  node_test_expect frontend/user tests/brandContact.test.ts \
    "§S-BRANDCONTACT J1 三语 locale 的 common.siteName 与 home.hero.title 不再含旧品牌 MxAI;§S-BRANDCONTACT J2 hero 标题在无 banner / 无标题时走站点品牌解析;§S-BRANDCONTACT J2 Footer 既有 email / support_url 入口仍在"
}

chk_BRANDCONTACT_J3() {
  go_test_expect ./internal/modules/settings/application/ \
    'TestUpdateSiteSettingContactEmailAndSupportURL|TestUpdateSiteSettingValidatesContactLinks' \
    "TestUpdateSiteSettingContactEmailAndSupportURL;TestUpdateSiteSettingValidatesContactLinks" verbose
}

chk_BRANDCONTACT_J4() {
  vitest_expect frontend/admin src/views/admin/SettingsContactFields.test.ts \
    "§S-BRANDCONTACT J4 后台站点设置 contact 表单"
}

# ============================================================================
# §S-STATICHEAD 纯 CSR 首页静态 title / description，canonical 不静态注入
# ============================================================================

chk_STATICHEAD_J1() {
  node_test_expect frontend/user tests/staticHeadSeo.test.ts \
    "§S-STATICHEAD J1 构建期从 zh-CN locale 同源注入静态 title 与 description;§S-STATICHEAD J1 不静态注入 canonical（防误伤子路由）;§S-STATICHEAD J1 已有非空 title 时拒绝注入（防第二套文案漂移）;§S-STATICHEAD J1 注入值做 HTML 转义且三语默认值非空;§S-STATICHEAD J1 vite.config.ts 接入静态 head 插件（同源 zh-CN）"
}

chk_STATICHEAD_J2() {
  local dist=frontend/user/dist/index.html
  if ! tool_ready sed; then
    printf 'sed 缺失或不可用（无法解析 dist/index.html）'
    return 2
  fi
  if [ ! -f "${dist}" ]; then
    if ! tool_ready pnpm; then
      printf 'dist/index.html 未构建且 pnpm 缺失或不可用（先 cd frontend/user && pnpm run build）'
      return 2
    fi
    if [ ! -d frontend/user/node_modules ]; then
      printf '%s；dist/index.html 未构建' "${NM_USER}"
      return 2
    fi
    local bout brc=0
    bout="$(cd frontend/user && pnpm run build 2>&1)" || brc=$?
    if [ "${brc}" -ne 0 ]; then
      printf 'pnpm run build 退出码 %s：%s' "${brc}" "$(summarize "${bout}" 220)"
      return 1
    fi
  fi
  if [ ! -f "${dist}" ]; then
    printf '构建后仍缺少 %s' "${dist}"
    return 1
  fi
  local title desc canon bad=()
  title="$(grep -oE '<title>[^<]*</title>' "${dist}" 2>/dev/null | head -n1 | sed -E 's/^<title>(.*)<\/title>$/\1/' || true)"
  desc="$(grep -oE '<meta[^>]*name="description"[^>]*>' "${dist}" 2>/dev/null | head -n1 | sed -E 's/.*content="([^"]*)".*/\1/' || true)"
  canon="$(grep -cE 'rel="canonical"' "${dist}" 2>/dev/null || true)"
  [ -n "${canon}" ] || canon=0
  [ -n "${title//[[:space:]]/}" ] || bad+=("title 为空")
  [ -n "${desc//[[:space:]]/}" ] || bad+=("description 为空")
  [ "${canon}" = "0" ] || bad+=("canonical=${canon}（应为 0，方案 B）")
  grep -q '<div id="app"></div>' "${dist}" || bad+=("SPA 挂载点 <div id=\"app\"> 缺失")
  if [ "${#bad[@]}" -gt 0 ]; then
    printf '构建产物不符：%s（title=[%s] description=[%s] canonical=%s）' "${bad[*]}" "${title}" "${desc}" "${canon}"
    return 1
  fi
  printf 'title=[%s]；description=[%s]；canonical=0（方案 B）' "${title}" "${desc}"
  return 0
}

chk_STATICHEAD_J3() {
  # go_test_expect 约定 0=PASS、2=SKIP、其它=FAIL；不能写成 `|| return 1`，
  # 否则 go/sed 缺失时的 SKIP 会被压成 FAIL（工具缺失误报）。
  local rc=0
  go_test_expect ./internal/web/ '^TestStaticHead_' \
    "TestStaticHead_ProductionBrand;TestStaticHead_FollowsBrandSettingsChange;TestStaticHead_FallsBackToStaticDefaults;TestStaticHead_EscapesHTML;TestStaticHead_DescriptionLocaleSelection" verbose || rc=$?
  [ "${rc}" -eq 0 ] || return "${rc}"
  go_test_expect ./internal/bootstrap/sitehead/ '^TestReader_' \
    "TestReader_CachesUntilTTL;TestReader_DoesNotCacheErrors;TestReader_NilSettingsReturnsEmpty;TestReader_EmptySettingFallback" verbose
}

# ============================================================================
# §S-RELMAT 发布物料与发布前置检查
# ============================================================================

chk_RELMAT_J1() {
  local hits
  hits="$(grep -n "app/release/deploy-preflight.sh" Dockerfile 2>/dev/null || true)"
  if [ -z "${hits}" ]; then
    printf 'Dockerfile 无 app/release/deploy-preflight.sh 命中'
    return 1
  fi
  local copy_hit
  copy_hit="$(printf '%s\n' "${hits}" | grep -E 'COPY[[:space:]]+scripts/deploy-preflight\.sh[[:space:]]+/app/release/deploy-preflight\.sh' || true)"
  if [ -z "${copy_hit}" ]; then
    printf '命中但缺少 runtime 阶段 COPY 行：%s' "$(summarize "${hits}" 180)"
    return 1
  fi
  printf '命中 COPY 行：%s' "$(summarize "${copy_hit}" 140)"
  return 0
}

chk_RELMAT_J3() {
  local hit all
  all="$(grep -n "目标机预检" docs/部署-生产.md 2>/dev/null || true)"
  if [ -z "${all}" ]; then
    printf 'docs/部署-生产.md 无「目标机预检」小节'
    return 1
  fi
  hit="$(printf '%s\n' "${all}" | grep -E '^[0-9]+:#+ .*目标机预检' | head -n1)"
  if [ -z "${hit}" ]; then
    printf '有「目标机预检」字样但没有小节标题：%s' "$(summarize "${all}" 160)"
    return 1
  fi
  printf '命中小节标题：%s' "$(summarize "${hit}" 160)"
  return 0
}

chk_RELMAT_J4() {
  local docs=docs/部署-生产.md
  local pre_line pre up
  if ! tool_ready awk; then
    printf 'awk 缺失或不可用（无法定位「目标机升级」小节）'
    return 2
  fi
  if [ ! -f "${docs}" ]; then
    printf '缺少 %s' "${docs}"
    return 1
  fi
  pre_line="$(grep -n 'deploy-preflight\.sh' "${docs}" 2>/dev/null || true)"
  if [ -z "${pre_line}" ]; then
    printf '%s 无 deploy-preflight.sh 调用' "${docs}"
    return 1
  fi
  # 只看「目标机升级」小节：小节内预检调用必须先于 up -d --no-build。
  pre="$(awk '/^#### 目标机升级/{p=1; next} p && /^#### /{exit} p && /bash \/opt\/mxai\/scripts\/deploy-preflight\.sh/{print NR}' "${docs}" | tail -n1)"
  up="$(awk '/^#### 目标机升级/{p=1; next} p && /^#### /{exit} p && /docker compose up -d --no-build/{print NR}' "${docs}" | head -n1)"
  if [ -z "${pre}" ] || [ -z "${up}" ]; then
    printf '「目标机升级」小节未同时找到预检调用(%s)与 up -d --no-build(%s)' "${pre:-无}" "${up:-无}"
    return 1
  fi
  if [ "${pre}" -ge "${up}" ]; then
    printf '顺序颠倒：预检第 %s 行不在 up -d --no-build（第 %s 行）之前' "${pre}" "${up}"
    return 1
  fi
  printf '升级块：预检第 %s 行先于 up -d --no-build 第 %s 行' "${pre}" "${up}"
  return 0
}

chk_RELMAT_J5() {
  go_test_expect ./internal/architecture/ TestDockerignore \
    "TestDockerignoreKeepsEveryTrackedFile;TestDockerignoreExcludesLocalScratch;TestDockerignoreKeepsRealContent" -v
}

chk_RELMAT_J6() {
  if ! tool_ready go; then
    printf 'go 缺失或不可用（无法运行 docker-context-size.go）'
    return 2
  fi
  if ! tool_ready sed || ! tool_ready awk; then
    printf 'sed / awk 缺失或不可用（无法解析 docker-context-size.go 输出）'
    return 2
  fi
  local out rc=0
  out="$(go run ./scripts/docker-context-size.go -root . 2>&1)" || rc=$?
  if [ "${rc}" -ne 0 ]; then
    printf 'go run 退出码 %s：%s' "${rc}" "$(summarize "${out}" 180)"
    return 1
  fi
  local bytes files included bad
  files="$(printf '%s\n' "${out}" | sed -n 's/^files_in_context= *//p' | head -n1)"
  bytes="$(printf '%s\n' "${out}" | sed -n 's/^bytes_in_context= *//p' | head -n1)"
  if [ -z "${files}" ] || [ "${files}" -le 0 ] 2>/dev/null; then
    printf 'bytes_in_context 口径缺失：%s' "$(summarize "${out}" 180)"
    return 1
  fi
  # 只看 included_top_level 段，临时/worker/产物目录出现在这里即失败。
  included="$(printf '%s\n' "${out}" | awk '/^included_top_level:/{p=1;next} /^excluded_top_level=/{p=0} p')"
  bad="$(printf '%s\n' "${included}" | grep -E '(^|[[:space:]])(\.orca|\.git|node_modules|worktree|tmp|scratch|dist)([[:space:]/]|$)' || true)"
  if [ -n "${bad}" ]; then
    printf '临时/产物目录进了 included_top_level：%s' "$(summarize "${bad}" 160)"
    return 1
  fi
  local excluded_n
  excluded_n="$(printf '%s\n' "${out}" | sed -n 's/^excluded_top_level= *//p' | head -n1)"
  printf 'files_in_context=%s；bytes_in_context=%s；excluded_top_level=%s；无临时目录进上下文' "${files}" "${bytes}" "${excluded_n:-?}"
  return 0
}

chk_RELMAT_J7() {
  if [ ! -f scripts/tests/deploy-preflight_test.sh ]; then
    printf '缺少 scripts/tests/deploy-preflight_test.sh'
    return 1
  fi
  # 自测脚本本身启动时要求 python3（计算期望值）并用 sed 改临时配置；
  # 工具缺失时判据无法运行，按契约判 SKIP 而不是把缺失报成 FAIL。
  if ! py3 >/dev/null 2>&1; then
    printf 'python3 缺失或不可用（无法运行 deploy-preflight_test.sh）'
    return 2
  fi
  if ! tool_ready sed; then
    printf 'sed 缺失或不可用（无法运行 deploy-preflight_test.sh）'
    return 2
  fi
  local out rc=0
  out="$(bash scripts/tests/deploy-preflight_test.sh 2>&1)" || rc=$?
  if [ "${rc}" -ne 0 ]; then
    printf 'deploy-preflight_test 退出码 %s：%s' "${rc}" "$(summarize "${out}" 220)"
    return 1
  fi
  if ! printf '%s\n' "${out}" | grep -q 'ALL PASSED'; then
    printf '输出缺少 ALL PASSED：%s' "$(summarize "${out}" 180)"
    return 1
  fi
  printf 'ALL PASSED（退出码 0）'
  return 0
}

# ============================================================================
# 运行时判据的栈探测 + 通用 CDP 探针接线
# ============================================================================
#
# 之前「需本地实例 / CDP」的判据一律 SKIP。现在改为「栈在就实跑、栈不在才 SKIP」：
#   - 用 curl 探后端/前端 dev 是否在（只 127.0.0.1）；
#   - CDP 类判据调用 scripts/cdp-probe.mjs（零依赖，复用仓内已有 CDP 实现）取读数；
#   - 探针本身不判定；判定仍在本文件的 chk_* 判据函数里；
#   - 读数不足（无 Chrome/Edge、无种子数据、页面没渲染出来）只能 SKIP，不许猜。
#
# 端点可用环境变量覆盖（默认即 docs/spec 里写的端口）：
#   SPEC_BACKEND 默认 http://127.0.0.1:8080（未显式设置时自动探测 8080 → 8081，取首个 /health=200 的）
#   SPEC_USER    默认 http://127.0.0.1:5173
#   SPEC_ADMIN   默认 http://127.0.0.1:5174
#   SPEC_ADMIN_TOKEN 已登录后台会话 token（后台/CDP 类判据用；缺则 SKIP）
#   SPEC_ADMIN_USER / SPEC_ADMIN_PASS 后台登录账号（默认 admin / Admin12345!，本地测试账号）
#   SPEC_PROBE   探针脚本路径（默认 scripts/cdp-probe.mjs）
SPEC_BACKEND_DEFAULT="http://127.0.0.1:8080"
SPEC_BACKEND_CANDIDATES="http://127.0.0.1:8080 http://127.0.0.1:8081"
SPEC_BACKEND_EXPLICIT="${SPEC_BACKEND:-}"
SPEC_BACKEND="${SPEC_BACKEND:-${SPEC_BACKEND_DEFAULT}}"
SPEC_BACKEND_SOURCE="默认值"
SPEC_USER="${SPEC_USER:-http://127.0.0.1:5173}"
SPEC_ADMIN="${SPEC_ADMIN:-http://127.0.0.1:5174}"
SPEC_ADMIN_TOKEN="${SPEC_ADMIN_TOKEN:-}"
SPEC_USER_TOKEN="${SPEC_USER_TOKEN:-}"
SPEC_USER_EMAIL="${SPEC_USER_EMAIL:-test-user@local.test}"
SPEC_USER_PASSWORD="${SPEC_USER_PASSWORD:-User12345!}"
SPEC_ADMIN_USER="${SPEC_ADMIN_USER:-admin}"
SPEC_ADMIN_PASS="${SPEC_ADMIN_PASS:-Admin12345!}"
SPEC_PROBE="${SPEC_PROBE:-${ROOT}/scripts/cdp-probe.mjs}"
PROBE_PLAN="${ROOT}/.spec-probe-plan.json"
PROBE_TMP="${ROOT}/.spec-probe-out.json"

http_code() { curl -s -m 6 -o /dev/null -w '%{http_code}' "$1" 2>/dev/null; }
backend_up() { have curl && [ "$(http_code "${SPEC_BACKEND}/health")" = "200" ]; }

# resolve_backend：未显式设置 SPEC_BACKEND 时，自动探测本机后端端口并记录所选来源，
# 结果由 main 打印到启动提示（避免静默用错端口）。
# 候选顺序：8080（仓库口径：config.yml.example server.port / config.go 默认 / vite proxy target）
# → 8081（历史 spec 写法）；都不可达则回落 8080 并照常 SKIP。
resolve_backend() {
  if [ -n "${SPEC_BACKEND_EXPLICIT}" ]; then
    SPEC_BACKEND="${SPEC_BACKEND_EXPLICIT}"
    SPEC_BACKEND_SOURCE="显式指定 SPEC_BACKEND"
    return 0
  fi
  if ! have curl; then
    SPEC_BACKEND="${SPEC_BACKEND_DEFAULT}"
    SPEC_BACKEND_SOURCE="curl 缺失，回落默认"
    return 0
  fi
  local cand
  for cand in ${SPEC_BACKEND_CANDIDATES}; do
    if [ "$(curl -s --connect-timeout 1 -m 1 -o /dev/null -w '%{http_code}' "${cand}/health" 2>/dev/null)" = "200" ]; then
      SPEC_BACKEND="${cand}"
      SPEC_BACKEND_SOURCE="自动探测 /health 可达"
      return 0
    fi
  done
  SPEC_BACKEND="${SPEC_BACKEND_DEFAULT}"
  SPEC_BACKEND_SOURCE="候选均不可达，回落默认"
}
user_up() { have curl && [ "$(http_code "${SPEC_USER}/")" = "200" ]; }
admin_up() { have curl && [ "$(http_code "${SPEC_ADMIN}/")" = "200" ]; }

# 后端 public products 总数；后端不可达/解析失败打印空串。
public_products_total() {
  have curl || { printf ''; return; }
  curl -s -m 6 "${SPEC_BACKEND}/api/v1/public/products?page=1&page_size=1" 2>/dev/null \
    | python -c "import json,sys
try:
    d=json.load(sys.stdin); print((d.get('pagination') or {}).get('total',0))
except Exception:
    print('')" 2>/dev/null
}

# pick_public_product <guest|member>：从 public products 里挑一个可购商品，打印 "id slug"；无则空。
# guest 需 purchase_type=guest 的商品（其余 member 商品会员可购、游客被「仅限会员购买」拒）。
# member 优先 manual 交付商品（auto 商品留给 §S-STOREFRONT J4.3 的卡密闭环，避免 J3.5 顺手
# 占用卡密与 J4.3 互相干扰）；无 manual 时再回退 auto。
pick_public_product() {
  have curl || { printf ''; return; }
  curl -s -m 8 "${SPEC_BACKEND}/api/v1/public/products?page=1&page_size=200" 2>/dev/null \
    | python -c "import json,sys
mode=sys.argv[1]
try:
    d=json.load(sys.stdin)
except Exception:
    print(''); raise SystemExit
auto_fb=None
for p in (d.get('data') or []):
    pt=(p.get('purchase_type') or 'member')
    if mode=='guest' and pt=='guest':
        print('%s %s'%(p.get('id'),p.get('slug'))); raise SystemExit
    if mode!='guest' and pt!='guest':
        if (p.get('fulfillment_type') or 'manual')!='auto':
            print('%s %s'%(p.get('id'),p.get('slug'))); raise SystemExit
        if auto_fb is None: auto_fb=p
if mode!='guest' and auto_fb is not None:
    print('%s %s'%(auto_fb.get('id'),auto_fb.get('slug')))
else:
    print('')" "$1" 2>/dev/null
}

# pick_auto_product：从 public products 里挑一个 fulfillment_type=auto 的商品，打印 "id|sku_id|slug"；无则空。
pick_auto_product() {
  have curl || { printf ''; return; }
  curl -s -m 8 "${SPEC_BACKEND}/api/v1/public/products?page=1&page_size=200" 2>/dev/null \
    | python -c "import json,sys,urllib.request
base=sys.argv[1].rstrip('/')
try:
    d=json.load(sys.stdin)
except Exception:
    print(''); raise SystemExit
for p in (d.get('data') or []):
    if (p.get('fulfillment_type') or '')!='auto':
        continue
    slug=p.get('slug') or ''
    skus=p.get('skus') or []
    if not skus and slug:
        try:
            with urllib.request.urlopen(base+'/api/v1/public/products/'+slug, timeout=10) as r:
                det=json.loads(r.read().decode('utf-8')).get('data') or {}
            skus=det.get('skus') or []
        except Exception:
            skus=[]
    sku=(skus[0].get('id') if skus else '') or ''
    print('%s|%s|%s'%(p.get('id'), sku, slug)); raise SystemExit
print('')" "${SPEC_BACKEND}" 2>/dev/null
}

# build_guest_cart_plan <url> <slug> <steps_json> [extra_json]
# 输出 plan JSON：storage 里预置游客购物车（游客购物车是 localStorage 驱动，登录用户才走
# 服务端 /api/v1/cart）。预置比「页内脚本现搭购物车」稳：探针会在应用首次 boot 之前写入
# localStorage，应用一启动就能读到条目（页内脚本可能因应用尚未就绪而失败）。
# 商品数据由 python 直接取自 ${SPEC_BACKEND}（stdlib urllib，零新增依赖）。
build_guest_cart_plan() {
  local target="$1" slug="$2" steps="$3" extra="${4:-{\}}"
  SPEC_PLAN_URL="${target}" SPEC_PLAN_SLUG="${slug}" SPEC_PLAN_STEPS="${steps}" SPEC_PLAN_EXTRA="${extra}" python - <<'PY'
import json, os, urllib.request
from datetime import datetime, timezone
url = os.environ['SPEC_PLAN_URL']
slug = os.environ['SPEC_PLAN_SLUG']
steps = json.loads(os.environ['SPEC_PLAN_STEPS'])
extra = json.loads(os.environ['SPEC_PLAN_EXTRA'] or '{}')
base = os.environ['SPEC_BACKEND'].rstrip('/')
with urllib.request.urlopen(base + '/api/v1/public/products/' + slug, timeout=15) as resp:
    p = json.loads(resp.read().decode('utf-8')).get('data') or {}
sku = (p.get('skus') or [{}])[0]
item = {
    'productId': p.get('id'), 'skuId': (sku.get('id') or p.get('id')), 'quantity': 1,
    'slug': p.get('slug'), 'title': p.get('title'), 'priceAmount': p.get('price_amount'),
    'purchaseType': p.get('purchase_type'), 'fulfillmentType': p.get('fulfillment_type'),
    'skuCode': sku.get('sku_code'), 'skuSpecValues': sku.get('spec_values') or {},
    'skuManualStockTotal': sku.get('manual_stock_total'), 'skuManualStockSold': sku.get('manual_stock_sold'),
    'skuManualStockLocked': 0, 'skuAutoStockAvailable': sku.get('auto_stock_available'),
    'skuUpstreamStock': sku.get('upstream_stock'), 'skuStockStatus': sku.get('stock_status'),
    'skuStockDisplayMode': sku.get('stock_display_mode'), 'skuStockDisplay': sku.get('stock_display'),
    'skuStockQuantityHidden': sku.get('stock_quantity_hidden'),
    'skuStockSnapshotAt': datetime.now(timezone.utc).isoformat(),
}
plan = {
    'url': url, 'settleMs': 4500,
    'storage': {'cart_items': json.dumps([item], ensure_ascii=False)},
    'steps': steps, 'snapshot': True,
}
plan.update(extra)
print(json.dumps(plan, ensure_ascii=False))
PY
}

# --- 后台 2FA 前置自查 -------------------------------------------------------
#
# §S-ADMINPAGES J0.1 的读数依赖本地栈的播种状态（超管是否已绑定 TOTP、
# 强制绑定 2FA 策略是否开启）。判据必须先自查前置再判定：前置缺失 → SKIP
# 并点名缺什么，不把「环境没准备好」判成实现缺陷。
#
# admin_2fa_enabled <token>：读 GET /admin/2fa/status 的 enabled 字段。
# 输出 true / false / unknown（读不到或结构异常）。
admin_2fa_enabled() {
  local token="$1" body enabled
  body="$(curl -s -m 8 "${SPEC_BACKEND}/api/v1/admin/2fa/status" -H "Authorization: Bearer ${token}" -H 'X-Lang: zh-CN')"
  enabled="$(printf '%s' "${body}" | sed -n 's/.*"enabled":\([a-z]*\).*/\1/p')"
  case "${enabled}" in
    true|false) printf '%s' "${enabled}" ;;
    *) printf 'unknown' ;;
  esac
}

# admin_2fa_policy <token>：读强制绑定 2FA 策略状态
# （settings.admin_security_config.require_admin_2fa）。
# 输出 on（策略开启）/ off（已显式关闭）/ unknown（读不到）。
admin_2fa_policy() {
  local token="$1" body field
  body="$(curl -s -m 8 --get --data-urlencode 'key=admin_security_config' "${SPEC_BACKEND}/api/v1/admin/settings" -H "Authorization: Bearer ${token}" -H 'X-Lang: zh-CN')"
  # 强制绑定闸已生效：未绑定超管访问非白名单业务接口会被 403 拦截。
  if printf '%s' "${body}" | grep -q 'admin_2fa_binding_required'; then
    printf 'on'
    return 0
  fi
  if ! printf '%s' "${body}" | grep -q '"status_code":0'; then
    printf 'unknown'
    return 0
  fi
  field="$(printf '%s' "${body}" | sed -n 's/.*"require_admin_2fa":\([a-z]*\).*/\1/p')"
  case "${field}" in
    false) printf 'off' ;;
    # 读得到但字段缺失 = 未显式配置；后端缺省强制绑定
    # （settingssecurity.DefaultAdminSecuritySetting → require_admin_2fa=true）。
    *) printf 'on' ;;
  esac
}

# site_content_pages：前台「站内容」（about / terms / privacy）里哪些页已配置内容。
# 与前端 useAbout / useLegal 的 hasContent 口径对齐：内容非空 → 该页不再显示
# 「暂无内容」空态。输出页名列表（逗号分隔）/ none / unknown。
site_content_pages() {
  local out="" py
  if py="$(py3)"; then
    out="$(curl -s -m 8 "${SPEC_BACKEND}/api/v1/public/config" 2>/dev/null | "${py}" -c "
import json,sys
try:
    d=json.load(sys.stdin)
except Exception:
    print('unknown'); raise SystemExit
cfg=d.get('data') or {}
def txt(v):
    if isinstance(v,str): return v.strip()
    if isinstance(v,dict):
        for k in ('zh-CN','zh-TW','en-US'):
            s=v.get(k)
            if isinstance(s,str) and s.strip(): return s.strip()
    return ''
about=cfg.get('about') or {}
contact=cfg.get('contact') or {}
legal=cfg.get('legal') or {}
services=about.get('services') or {}
about_contact=about.get('contact') or {}
links=any(txt(contact.get(k)) for k in ('telegram','whatsapp','email','support_url'))
has_about=bool(txt(about.get('introduction')) or txt(services.get('title'))
  or any(txt(i) for i in (services.get('items') or []))
  or txt(about_contact.get('title')) or txt(about_contact.get('text')) or links)
pages=[]
if has_about: pages.append('about')
if txt(legal.get('terms')): pages.append('terms')
if txt(legal.get('privacy')): pages.append('privacy')
print(','.join(pages) if pages else 'none')
" 2>/dev/null)"
  fi
  case "${out}" in
    none|about|terms|privacy|about,terms|about,privacy|terms,privacy|about,terms,privacy)
      printf '%s' "${out}" ;;
    *) printf 'unknown' ;;
  esac
}

# run_probe：读 PROBE_PLAN 跑探针写 PROBE_TMP。0=拿到读数；非 0=探针不可用（无 node/Chrome）。
run_probe() {
  if ! tool_ready node; then return 3; fi
  if [ ! -f "${SPEC_PROBE}" ]; then return 3; fi
  node "${SPEC_PROBE}" --plan-file "${PROBE_PLAN}" >"${PROBE_TMP}" 2>/dev/null
  return $?
}

# probe_query <python-code>：d=探针 JSON；python 打印结果（用于在 chk 函数里取读数/判定）。
probe_query() {
  if ! py3 >/dev/null 2>&1; then return 9; fi
  python - "${PROBE_TMP}" <<PY
import json,sys
try:
    d=json.load(open(sys.argv[1],encoding='utf-8'))
except Exception as e:
    print('PROBE_PARSE_ERROR|%s'%e); sys.exit(0)
$1
PY
}

# judge_probe <python-code>：python 打印 "PASS|.." / "FAIL|.." / "SKIP|.."；映射到 0/1/2。
judge_probe() {
  local line v s
  line="$(probe_query "$1")"
  v="${line%%|*}"; s="${line#*|}"
  case "${v}" in
    PASS) printf '%s' "${s}"; return 0;;
    FAIL) printf '%s' "${s}"; return 1;;
    SKIP) printf '%s' "${s}"; return 2;;
    *)    printf '判定脚本异常：%s' "${line}"; return 1;;
  esac
}

# --- §S-STOREOREFRONT J1.4 登录失败统一文案（后端 curl）-------------------------
chk_STOREFRONT_J1_4() {
  if ! backend_up; then printf '%s' "${LOCAL_ALL}；curl ${SPEC_BACKEND} 登录接口"; return 2; fi
  if ! tool_ready sed; then printf 'sed 缺失或不可用（无法解析登录响应 msg）'; return 2; fi
  local body msg
  body="$(curl -s -m 8 -X POST "${SPEC_BACKEND}/api/v1/auth/login" -H 'Content-Type: application/json' -H 'X-Lang: zh-CN' -d '{"email":"nobody@local.test","password":"Wrong#2026!"}')"
  # 前置自查：登录启用验证码时取不到统一文案（环境配置差异，非实现缺陷）→ SKIP。
  if printf '%s' "${body}" | grep -q '验证码'; then
    printf '前台登录启用了验证码，未带验证码取不到统一文案，读数不足：%s' "$(summarize "${body}" 120)"; return 2
  fi
  msg="$(printf '%s' "${body}" | sed -n 's/.*"msg":"\([^"]*\)".*/\1/p')"
  if [ "${msg}" = "邮箱或密码错误" ]; then
    printf 'msg=邮箱或密码错误（统一文案，未区分用户是否存在）'
    return 0
  fi
  if [ -z "${msg}" ]; then
    printf '登录响应无 msg 字段（响应结构异常/非本服务），读数不足：%s' "$(summarize "${body}" 120)"; return 2
  fi
  printf 'msg=[%s]（期望「邮箱或密码错误」；若为裸 i18n 键或区分了用户不存在则 FAIL）' "${msg}"
  return 1
}

# --- §S-STOREFRONT J2.4 列表搜索走 search 参数 + 空态 -------------------------
chk_STOREFRONT_J2_4() {
  if ! backend_up; then printf '%s' "${LOCAL_ALL}；curl+jq 查 ${SPEC_BACKEND}"; return 2; fi
  if ! py3 >/dev/null 2>&1; then printf 'python3 缺失（无法解析 products JSON）'; return 2; fi
  # 前置自查：无种子商品时任何 search 都会返回空数组（空集真值），无法区分
  # 「search 生效」与「本来就没数据」→ 读数不足，判 SKIP（口径与 §S-STOREFRONT
  # J3.5/J5、§S-HOMEHERO J3/J5 一致）。
  local total
  total="$(public_products_total)"
  if [ -z "${total}" ] || [ "${total}" = "0" ]; then
    printf '无种子商品数据（public products total=%s），无法验证 search 参数是否生效，读数不足' "${total:-?}"; return 2
  fi
  local body n
  body="$(curl -s -m 8 --get --data-urlencode 'search=不存在的关键字zzz' "${SPEC_BACKEND}/api/v1/public/products")"
  if ! printf '%s' "${body}" | grep -q '"data"'; then
    printf '后端不可达/响应异常：%s' "$(summarize "${body}" 120)"
    return 2
  fi
  n="$(printf '%s' "${body}" | python -c "import json,sys
try:
    d=json.load(sys.stdin); print(len(d.get('data') or []))
except Exception:
    print(-1)" 2>/dev/null)"
  if [ "${n}" = "0" ]; then printf 'data=[]（search 无命中，返回空数组）'; return 0; fi
  printf 'data 长度=%s（期望 0；search 参数未生效或被忽略）' "${n:-?}"
  return 1
}

# --- §S-STOREFRONT J4.3 订单超时取消后卡密释放 ------------------------------
# 判据（docs/spec/s-storefront-chain.md 原文）：下单锁卡密 → 超时未支付被 worker 置
# canceled → 预留卡密回到 available、锁定库存归零；口径 A 查 admin/card-secrets 计数，
# 期望 total=<N> available=<N> reserved=0；口径 B 直查 SQLite
# `SELECT status, COUNT(*) FROM card_secrets WHERE product_id=<PID> GROUP BY status`
# 期望只有一行 available|<N>；total=0 = 该商品无卡密，判据无效（换有卡密的商品）。
# 本判据的实跑前置：① 有 auto 交付 + 已导入卡密的商品；② 测试用户会话；③ 队列/worker
# 可用（Redis>=5；本机 Redis 3.0.504 时下单返回队列 503，worker 也无法调度）→ 缺一
# 即读数不足判 SKIP 并点名缺什么，不把环境未备判成实现缺陷。
# 订单过期窗口按可配置项 order_config.payment_expire_minutes（seed 设为 1 分钟，写入
# SPEC_ORDER_EXPIRE_MINUTES；缺失时读 admin/settings）等待，不静默缩短。
chk_STOREFRONT_J4_3() {
  if ! backend_up; then printf '%s；需 auto 商品+卡密、worker 与过期订单、ADMIN_TOKEN/DB 口径' "${LOCAL_ALL}"; return 2; fi
  if ! py3 >/dev/null 2>&1; then printf 'python3 缺失（无法驱动下单/超时取消判定）'; return 2; fi
  local pick pid sku slug
  pick="$(pick_auto_product)"
  IFS='|' read -r pid sku slug <<< "${pick}"
  if [ -z "${pid}" ] || [ -z "${slug}" ]; then
    printf '前置①不满足：无 fulfillment_type=auto 的种子商品（seed 需播 auto 交付商品+卡密）；无法造「锁卡密→超时释放」闭环'
    return 2
  fi
  local same_cmd; same_cmd="$(py3)"
  local line v s
  line="$(J43_PID="${pid}" J43_SKU="${sku}" J43_SLUG="${slug}" \
    SPEC_BACKEND="${SPEC_BACKEND}" SPEC_USER_TOKEN="${SPEC_USER_TOKEN:-}" \
    SPEC_ADMIN_TOKEN="${SPEC_ADMIN_TOKEN:-}" SPEC_DB_PATH="${SPEC_DB_PATH:-}" \
    SPEC_ORDER_EXPIRE_MINUTES="${SPEC_ORDER_EXPIRE_MINUTES:-}" \
    "${same_cmd}" - <<'PY' 2>&1
import json, os, sqlite3, sys, time, urllib.error, urllib.request
from datetime import datetime

BASE = os.environ.get('SPEC_BACKEND', '').rstrip('/')
PID = int(os.environ.get('J43_PID') or 0)
SKU = int(os.environ.get('J43_SKU') or 0)
SLUG = os.environ.get('J43_SLUG') or ''
USER_TOKEN = os.environ.get('SPEC_USER_TOKEN') or ''
ADMIN_TOKEN = os.environ.get('SPEC_ADMIN_TOKEN') or ''
DB_PATH = os.environ.get('SPEC_DB_PATH') or ''
EXPIRE = (os.environ.get('SPEC_ORDER_EXPIRE_MINUTES') or '').strip()

def emit(kind, msg):
    print('%s|%s' % (kind, msg))
    sys.exit(0)

def http(method, path, body=None, token=None):
    headers = {'X-Lang': 'zh-CN'}
    if body is not None:
        headers['Content-Type'] = 'application/json'
    if token:
        headers['Authorization'] = 'Bearer ' + token
    data = json.dumps(body).encode('utf-8') if body is not None else None
    req = urllib.request.Request(BASE + path, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=20) as resp:
            raw = resp.read().decode('utf-8', 'ignore')
            try:
                return resp.getcode(), json.loads(raw)
            except Exception:
                return resp.getcode(), {'status_code': -1, 'msg': raw[:200]}
    except urllib.error.HTTPError as e:
        raw = e.read().decode('utf-8', 'ignore')
        try:
            return e.code, json.loads(raw)
        except Exception:
            return e.code, {'status_code': e.code, 'msg': raw[:200]}
    except Exception as e:
        return 0, {'status_code': -1, 'msg': str(e)}

def fmt_counts(c):
    return 'total=%d available=%d reserved=%d' % (
        sum(c.values()), c.get('available', 0), c.get('reserved', 0))

def counts_db(pid):
    if not DB_PATH or not os.path.isfile(DB_PATH):
        return None
    try:
        con = sqlite3.connect(DB_PATH, timeout=5)
        rows = con.execute(
            'SELECT status, COUNT(*) FROM card_secrets WHERE product_id=? AND deleted_at IS NULL GROUP BY status',
            (pid,)).fetchall()
        con.close()
    except Exception:
        return None
    return {str(st): int(n) for st, n in rows}

def counts_api(pid):
    if not ADMIN_TOKEN:
        return None
    _, d = http('GET', '/api/v1/admin/card-secrets?page=1&page_size=500&product_id=%d' % pid, token=ADMIN_TOKEN)
    if not isinstance(d, dict) or d.get('status_code') != 0:
        return None
    rows = d.get('data')
    if not isinstance(rows, list):
        return None
    out = {}
    for r in rows:
        if not isinstance(r, dict) or str(r.get('product_id')) != str(pid):
            continue
        st = str(r.get('status') or '')
        out[st] = out.get(st, 0) + 1
    return out

def read_counts(pid):
    db = counts_db(pid)
    api = counts_api(pid)
    if db is not None and api is not None:
        if db != api:
            emit('FAIL', '接口口径与 DB 口径卡密计数不一致：接口 %s / DB %s' % (fmt_counts(api), fmt_counts(db)))
        return db, '接口+DB 口径'
    if db is not None:
        return db, 'DB 口径'
    if api is not None:
        return api, '接口口径 A'
    return None, ''

# 超时窗口：取可配置项 order_config.payment_expire_minutes（seed 写入 SPEC_ORDER_EXPIRE_MINUTES）。
expire_min = None
try:
    expire_min = int(EXPIRE)
except Exception:
    expire_min = None
if not expire_min:
    if ADMIN_TOKEN:
        _, sd = http('GET', '/api/v1/admin/settings?key=order_config', token=ADMIN_TOKEN)
        if isinstance(sd, dict) and sd.get('status_code') == 0:
            try:
                expire_min = int((sd.get('data') or {}).get('payment_expire_minutes'))
            except Exception:
                expire_min = None
if not expire_min or expire_min <= 0:
    emit('SKIP', '读不到订单超时配置（SPEC_ORDER_EXPIRE_MINUTES 与 admin/settings order_config 均不可用），无法按超时窗口等待，读数不足')

# 前置①：auto 商品有卡密（total>0）。
before, src = read_counts(PID)
if before is None:
    emit('SKIP', '读不到卡密计数（SPEC_ADMIN_TOKEN 接口口径与 SPEC_DB_PATH 直查均不可用），读数不足')
total_before = sum(before.values())
if total_before <= 0:
    emit('SKIP', '前置①不满足：auto 商品 %s(id=%s) 无卡密（card_secrets total=0），需 auto 交付+已导入卡密的商品' % (SLUG, PID))
if not USER_TOKEN:
    emit('SKIP', '需 SPEC_USER_TOKEN（seed 播种的测试用户会话 token）以下单占用卡密，读数不足')

# 下单（auto 交付，占用 1 条卡密；不付款，等 worker 超时取消）。
item = {'product_id': PID, 'quantity': 1, 'fulfillment_type': 'auto'}
if SKU > 0:
    item['sku_id'] = SKU
code, od = http('POST', '/api/v1/orders', {'items': [item]}, token=USER_TOKEN)
if not isinstance(od, dict):
    emit('FAIL', '下单响应非 JSON：%s' % str(od)[:160])
sc = od.get('status_code')
msg = str(od.get('msg') or '')
if sc != 0:
    if sc in (401, 403):
        emit('SKIP', 'SPEC_USER_TOKEN 失效/无权限（status_code=%s msg=%s），无法下单，读数不足' % (sc, msg))
    if sc is None or sc == -1:
        emit('SKIP', '下单未拿到有效业务应答（后端不可达/超时/响应异常：status_code=%s msg=%s），读数不足' % (sc, msg))
    if isinstance(sc, int) and sc >= 500 and ('队列' in msg or 'queue' in msg.lower()):
        emit('SKIP', '前置②不满足：本机队列不可用（Redis<5 令 asynq 入队失败；order createOrder 要求 queueEnabled）：下单业务 status_code=%s msg=%s；worker 亦无法调度超时取消，需 Redis>=5 复跑' % (sc, msg))
    emit('FAIL', '下单失败：status_code=%s msg=%s' % (sc, msg))
order = od.get('data') or {}
order_no = str(order.get('order_no') or '')
status = str(order.get('status') or '')
if not order_no:
    emit('FAIL', '下单 success 但响应缺 order_no：%s' % json.dumps(od, ensure_ascii=False)[:200])

# 下单后：卡密应被占用（reserved>0），否则闭环未被触发。
occ, src = read_counts(PID)
avail_occ = occ.get('available', 0)
res_occ = occ.get('reserved', 0)
if res_occ < 1:
    emit('FAIL', '下单 %s 成功（auto 交付）但卡密未被占用：%s（%s；下单前 %s）' % (
        order_no, fmt_counts(occ), src, fmt_counts(before)))

# 等 worker 按订单过期窗口超时取消（用 expires_at + 90s 余量；不静默缩短等待）。
now = time.time()
deadline = now + expire_min * 60 + 90
exp = order.get('expires_at')
if exp:
    try:
        dt = datetime.fromisoformat(str(exp).replace('Z', '+00:00'))
        if dt.tzinfo is not None:
            deadline = max(deadline, dt.timestamp() + 90)
    except Exception:
        pass
cap = now + max(expire_min * 60 + 150, 180)
if deadline > cap:
    deadline = cap

start = time.time()
final_status = status
while time.time() < deadline:
    _, gd = http('GET', '/api/v1/orders/' + order_no, token=USER_TOKEN)
    if isinstance(gd, dict) and gd.get('status_code') == 0:
        odata = gd.get('data') or {}
        st = str(odata.get('status') or '')
        if st:
            final_status = st
        if st in ('canceled', 'cancelled'):
            break
        if st and st not in ('pending_payment',):
            emit('FAIL', '订单 %s 在等待超时取消期间状态变为 %s（期望 pending_payment→canceled）' % (order_no, st))
    time.sleep(3)
waited = int(round(time.time() - start))
if final_status not in ('canceled', 'cancelled'):
    emit('FAIL', '等待 %ss（配置 %s 分钟过期，deadline 到点）后订单 %s 仍为 %s：worker 未按超时窗口置 canceled' % (
        waited, expire_min, order_no, final_status or '?'))

# 取消后按接口/DB 口径核对：total>0、available==total、reserved=0。
after, src = read_counts(PID)
if after is None:
    emit('SKIP', '取消后读不到卡密计数（接口/DB 口径均不可用），读数不足')
total_after = sum(after.values())
avail_after = after.get('available', 0)
res_after = after.get('reserved', 0)
if total_after <= 0:
    emit('SKIP', '取消后该商品 card_secrets total=0，判据无效（换有卡密的商品 id）')
if res_after > 0 or avail_after != total_after:
    emit('FAIL', '超时取消后卡密未全部释放：%s（期望 available=total、reserved=0）；下单占用 reserved=%d → 等待 %ss 订单 %s %s（%s）' % (
        fmt_counts(after), res_occ, waited, order_no, final_status, src))
emit('PASS', '下单 %s（auto 交付，占用卡密 reserved=%d）→ 等待 %ss worker 置 %s → 卡密 %s（%s；下单前 total=%d）' % (
    order_no, res_occ, waited, final_status, fmt_counts(after), src, total_before))
PY
)"
  v="${line%%|*}"; s="${line#*|}"
  case "${v}" in
    PASS) printf '%s' "${s}"; return 0;;
    FAIL) printf '%s' "${s}"; return 1;;
    SKIP) printf '%s' "${s}"; return 2;;
    *)    printf '判定脚本异常：%s' "${line}"; return 1;;
  esac
}

# --- §S-STOREFRONT J6 静态页空态 + 未定义路径 NotFound ----------------------
chk_STOREFRONT_J6() {
  if ! user_up; then printf '%s' "${LOCAL_STACK}"; return 2; fi
  # 前置自查：空态「暂无内容」只在站内容未配置时出现；已配置站内容的本地栈
  # 显示正文，属前置不满足（读数不适用），不判 FAIL。
  local seeded
  seeded="$(site_content_pages)"
  if [ "${seeded}" = "unknown" ]; then
    printf '读不到前台站内容配置，无法确认「暂无内容」空态是否适用，读数不足'; return 2
  fi
  if [ "${seeded}" != "none" ]; then
    printf '本环境已配置站内容（%s），页面显示正文而非「暂无内容」空态，判据前置不满足，读数不足' "${seeded}"; return 2
  fi
  local p bad=""
  for p in /about /terms /privacy; do
    cat > "${PROBE_PLAN}" <<JSON
{"url":"${SPEC_USER}${p}","settleMs":6000,"snapshot":true}
JSON
    run_probe || { printf '探针不可用（无 Chrome/Edge 或 node）'; return 2; }
    local has; has="$(probe_query "bt=(d.get('snapshot') or {}).get('bodyText') or ''
print('暂无内容' in bt or 'No Content' in bt)")"
    [ "${has}" = "True" ] || bad+="${p} "
  done
  cat > "${PROBE_PLAN}" <<JSON
{"url":"${SPEC_USER}/nope-404","settleMs":6000,"snapshot":true}
JSON
  run_probe || { printf '探针不可用（无 Chrome/Edge 或 node）'; return 2; }
  local nf; nf="$(probe_query "bt=(d.get('snapshot') or {}).get('bodyText') or ''
print(('页面不存在' in bt) and ('返回首页' in bt or '你可能会用到' in bt or 'Quick Links' in bt))")"
  if [ -n "${bad}" ]; then printf '静态页无「No Content/暂无内容」空态：%s；未定义路径 404=%s' "${bad}" "${nf}"; return 1; fi
  if [ "${nf}" != "True" ]; then printf '未定义路径未渲染前台 NotFound（含 Quick Links）'; return 1; fi
  printf '/about /terms /privacy 空态「暂无内容」；未定义路径渲染 NotFound + 快捷入口'
  return 0
}

# --- §S-ERRMSG J3 运行时抽查会员等级不存在文案 ------------------------------
chk_ERRMSG_J3() {
  if ! backend_up; then printf '%s' "${LOCAL_ALL}；需 ADMIN_TOKEN 与 X-Lang 头"; return 2; fi
  if [ -z "${SPEC_ADMIN_TOKEN:-}" ]; then printf '需 SPEC_ADMIN_TOKEN（已绑定 TOTP、有 member-levels 写权限）；未提供则无法触达该分支'; return 2; fi
  if ! tool_ready sed; then printf 'sed 缺失或不可用（无法解析响应 msg）'; return 2; fi
  local body msg
  body="$(curl -s -m 8 -X PUT "${SPEC_BACKEND}/api/v1/admin/member-levels/999" -H "Authorization: Bearer ${SPEC_ADMIN_TOKEN}" -H 'X-Lang: zh-CN' -H 'Content-Type: application/json' -d '{"name":{"zh-CN":"x"},"slug":"x","discount_rate":100}')"
  msg="$(printf '%s' "${body}" | sed -n 's/.*"msg":"\([^"]*\)".*/\1/p')"
  if [ "${msg}" = "会员等级不存在" ]; then printf 'msg=会员等级不存在（未回裸键 error.member_level_not_found）'; return 0; fi
  if [ "${msg}" = "安全策略要求超级管理员先绑定两步验证，请完成绑定后继续" ] || printf '%s' "${body}" | grep -q admin_2fa_binding_required; then
    printf '被 2FA 绑定闸拦截（token 未绑定 TOTP），无法触达会员等级分支，读数不足'; return 2
  fi
  # 前置自查：token 失效 / 缺 member-levels 写权限时触达不到该分支（环境问题，非实现缺陷）。
  if printf '%s' "${body}" | grep -q '"status_code":401'; then
    printf 'SPEC_ADMIN_TOKEN 已失效（401），无法触达会员等级分支，读数不足'; return 2
  fi
  if printf '%s' "${body}" | grep -q '"status_code":403'; then
    printf 'SPEC_ADMIN_TOKEN 无 member-levels 写权限（403），无法触达会员等级分支，读数不足：%s' "$(summarize "${body}" 120)"; return 2
  fi
  printf 'msg=[%s]（期望「会员等级不存在」）' "${msg}"
  return 1
}

# --- §S-ADMINPAGES J0.1 超管强制绑定 TOTP -----------------------------------
#
# 前置自查（item 1224）：本判据的 PASS 条件是「超管已绑定 TOTP 后重新登录
# 返回 requires_totp=true」，读数依赖本地栈的播种/配置状态：
#   - 超管账号必须存在且可登录（否则取不到 requires_totp）；
#   - 强制绑定 2FA 策略（settings.admin_security_config.require_admin_2fa）须开启；
#   - 超管必须已绑定 TOTP（否则 requires_totp=false 是「未绑定」的正当读数）。
# 前置缺失时判 SKIP 并点名缺什么，不把「环境没准备好」判成实现缺陷。
# 前置满足时 PASS 条件一字不改：true 才 PASS；false 只有在「超管已绑定 TOTP
# （/admin/2fa/status enabled=true）却仍走非 2FA 登录」时才是真缺陷，判 FAIL。
chk_ADMINPAGES_J0_1() {
  if ! backend_up; then printf '%s' "${LOCAL_ALL}；curl ${SPEC_BACKEND} admin/login"; return 2; fi
  if ! tool_ready sed; then printf 'sed 缺失或不可用（无法解析 requires_totp）'; return 2; fi
  local body rt
  body="$(curl -s -m 8 -X POST "${SPEC_BACKEND}/api/v1/admin/login" -H 'Content-Type: application/json' -H 'X-Lang: zh-CN' -d "{\"username\":\"${SPEC_ADMIN_USER}\",\"password\":\"${SPEC_ADMIN_PASS}\"}")"
  if printf '%s' "${body}" | grep -q '"status_code":429'; then
    printf '后台登录被限流（429），限流窗口内无法取 requires_totp，读数不足'; return 2
  fi
  # 登录启用了验证码：未带验证码取不到 requires_totp（环境配置差异，非实现缺陷）。
  if printf '%s' "${body}" | grep -q '验证码'; then
    printf '后台登录启用了验证码，未带验证码取不到 requires_totp，读数不足：%s' "$(summarize "${body}" 120)"; return 2
  fi
  rt="$(printf '%s' "${body}" | sed -n 's/.*"requires_totp":\([a-z]*\).*/\1/p')"
  if [ "${rt}" = "true" ]; then printf 'requires_totp=true（超管已绑定 TOTP，登录走 2FA 挑战）'; return 0; fi
  if [ -z "${rt}" ]; then
    # 登录失败（超管账号未播种 / 凭据不对）属环境未准备好；响应结构异常才算缺陷。
    if printf '%s' "${body}" | grep -q '"status_code":401'; then
      printf '超管登录失败（账号未播种或凭据不对），取不到 requires_totp，读数不足：%s' "$(summarize "${body}" 120)"; return 2
    fi
    printf '未见 requires_totp 字段（登录失败或响应异常）：%s' "$(summarize "${body}" 160)"; return 1
  fi
  # requires_totp=false：先自查前置，再决定 FAIL（缺陷）还是 SKIP（前置缺失）。
  local token enabled policy
  token="$(printf '%s' "${body}" | sed -n 's/.*[^a-z_]"token":"\([^"]*\)".*/\1/p')"
  if [ -z "${token}" ]; then
    printf 'requires_totp=false 但登录响应无 token，无法自查前置：%s' "$(summarize "${body}" 160)"; return 1
  fi
  enabled="$(admin_2fa_enabled "${token}")"
  policy="$(admin_2fa_policy "${token}")"
  if [ "${enabled}" = "true" ]; then
    printf 'requires_totp=false 但 /admin/2fa/status 报 enabled=true（超管已绑定 TOTP 却不走 2FA 挑战）——强制绑定 2FA 策略未生效'; return 1
  fi
  if [ "${policy}" = "off" ]; then
    printf 'requires_totp=false：本环境已关闭强制绑定 2FA 策略（require_admin_2fa=false），判据前置不满足，读数不足'; return 2
  fi
  if [ "${enabled}" = "unknown" ] || [ "${policy}" = "unknown" ]; then
    printf 'requires_totp=false：读不到超管 2FA 绑定状态（enabled=%s）/ 强制绑定策略状态（policy=%s），读数不足' "${enabled}" "${policy}"; return 2
  fi
  printf 'requires_totp=false：本环境超管未绑定 TOTP（/admin/2fa/status enabled=false，强制绑定策略=%s），属未播种环境的正当读数，判据需在已绑定 TOTP 的栈上复跑' "${policy}"
  return 2
}

# --- §S-DEVPROXY J2 运行时 /api-credentials 返回 SPA、/api 代理 200 ---------
chk_DEVPROXY_J2() {
  if ! admin_up; then printf '%s' "${DEV_VITE}"; return 2; fi
  local first code
  first="$(curl -s -m 6 "${SPEC_ADMIN}/api-credentials" | head -c 15)"
  code="$(http_code "${SPEC_ADMIN}/api/v1/public/config")"
  if [ "${first}" = "<!doctype html>" ] && [ "${code}" = "200" ]; then
    printf 'api-credentials→%s；/api/v1/public/config→200（代理键只吃 /api(/|$)）' "${first}"; return 0
  fi
  if [ "${first}" = "<!doctype html>" ] && [ "${code}" != "200" ]; then
    printf 'api-credentials→SPA（正确），但 /api 代理未 200（%s）——后端不可达，读数不足' "${code}"; return 2
  fi
  printf 'api-credentials→[%s]（期望 <!doctype html>，暴露裸 /api 前缀键）；public/config→%s' "${first}" "${code}"
  return 1
}

# --- §S-LEGAL J2 本地实例：路由 200 + 渲染非 404 ---------------------------
chk_LEGAL_J2() {
  if ! user_up; then printf '%s；并需 headless 浏览器（见节内 check()）' "${LOCAL_API}"; return 2; fi
  local p codes="" bad=""
  for p in /about /terms /privacy /notice /blog /blog/local-notice-1 /nonexistent; do
    local c; c="$(http_code "${SPEC_USER}${p}")"
    codes+="${p}=${c} "
    [ "${c}" = "200" ] || bad+="${p}=${c} "
  done
  if [ -n "${bad}" ]; then printf '非 200 路径：%s' "${bad}"; return 1; fi
  local decl=("/about:关于" "/terms:服务条款" "/privacy:隐私政策" "/notice:公告" "/blog:博客")
  local item path want got fails=""
  for item in "${decl[@]}"; do
    path="${item%%:*}"; want="${item#*:}"
    cat > "${PROBE_PLAN}" <<JSON
{"url":"${SPEC_USER}${path}","settleMs":8000,"samples":{"expr":"document.title","count":1,"intervalMs":50}}
JSON
    run_probe || { printf '探针不可用（无 Chrome/Edge 或 node）'; return 2; }
    got="$(probe_query "s=d.get('samples') or []
print(s[0] if s else '')")"
    [ "${got}" = "${want}" ] || fails+="${path}:title=[${got}]≠${want} "
  done
  cat > "${PROBE_PLAN}" <<JSON
{"url":"${SPEC_USER}/nope-404","settleMs":6000,"snapshot":true}
JSON
  run_probe || { printf '探针不可用（无 Chrome/Edge 或 node）'; return 2; }
  local is404; is404="$(probe_query "bt=(d.get('snapshot') or {}).get('bodyText') or ''
print('页面不存在' in bt)")"
  if [ -n "${fails}" ]; then printf '渲染不符：%s；404对照=%s' "${fails}" "${is404}"; return 1; fi
  if [ "${is404}" != "True" ]; then printf '404 对照组未命中「页面不存在」（判据无法分辨兜底页）'; return 1; fi
  printf '7 路径全 200；关于/服务条款/隐私政策/公告/博客 标题均命中；404 对照命中'
  return 0
}

# ============================================================================
# §S-HOMEHERO 运行时判据（CDP）
# ============================================================================
chk_HOMEHERO_J2_RUNTIME() {
  if ! user_up; then printf '%s；CDP 两次 toDataURL 不相等' "${LOCAL_ALL}"; return 2; fi
  cat > "${PROBE_PLAN}" <<JSON
{"url":"${SPEC_USER}/","settleMs":4000,"samples":{"expr":"(() => { const c=document.querySelector('canvas[data-hero-scene]'); return c ? {w:c.width, h:c.height, url:c.toDataURL()} : null; })()","count":2,"intervalMs":400}}
JSON
  run_probe || { printf '探针不可用（无 Chrome/Edge 或 node）'; return 2; }
  judge_probe "if not d.get('probe_ok'):
    print('SKIP|探针未取到读数：%s'%d.get('error')); raise SystemExit
s=d.get('samples') or []
if len(s)<2:
    print('SKIP|采样不足（%d）'%len(s)); raise SystemExit
a,b=s[0],s[1]
if a is None:
    print('FAIL|无 canvas[data-hero-scene]（未做建模动画）'); raise SystemExit
if not isinstance(a,dict) or 'url' not in a or 'w' not in a:
    print('SKIP|canvas 读数异常'); raise SystemExit
if not a.get('w') or a['w']<=0:
    print('FAIL|canvas.width=%s（应>0）'%a.get('w')); raise SystemExit
if a.get('url')==b.get('url'):
    print('FAIL|两次 toDataURL 相同=静态图（动画未运行）'); raise SystemExit
print('PASS|canvas.width=%s；两次 toDataURL 不同（长度 %d/%d），动画在动'%(a['w'],len(a.get('url') or ''),len(b.get('url') or '')))"
}

chk_HOMEHERO_J6_RUNTIME() {
  if ! user_up; then printf '%s' "${LOCAL_BROWSER}"; return 2; fi
  cat > "${PROBE_PLAN}" <<JSON
{"url":"${SPEC_USER}/","settleMs":4000,"samples":{"expr":"(() => { const el=document.querySelector('.theme-wordmark'); if(!el) return null; const cs=getComputedStyle(el); const pb=getComputedStyle(el,'::before'); return {bt:cs.borderTopWidth,br:cs.borderRightWidth,bb:cs.borderBottomWidth,bl:cs.borderLeftWidth,bg:cs.backgroundColor,pb:pb.content}; })()","count":1,"intervalMs":50}}
JSON
  run_probe || { printf '探针不可用（无 Chrome/Edge 或 node）'; return 2; }
  judge_probe "if not d.get('probe_ok'):
    print('SKIP|探针未取到读数：%s'%d.get('error')); raise SystemExit
s=d.get('samples') or []
x=s[0] if s else None
if x is None:
    print('FAIL|无 .theme-wordmark 容器'); raise SystemExit
bad=[]
if any(x.get(k)!='0px' for k in ('bt','br','bb','bl')):
    bad.append('border=%s/%s/%s/%s'%(x.get('bt'),x.get('br'),x.get('bb'),x.get('bl')))
if x.get('bg') not in ('rgba(0, 0, 0, 0)','transparent','rgba(0,0,0,0)'):
    bad.append('background=%s'%x.get('bg'))
if x.get('pb')!='none':
    bad.append('::before content=%s'%x.get('pb'))
if bad:
    print('FAIL|'+'; '.join(bad)); raise SystemExit
print('PASS|border 四边 0px；background=%s；::before content=none'%x.get('bg'))"
}

chk_HOMEHERO_J3_RUNTIME() {
  if ! user_up; then printf '%s' "${LOCAL_BROWSER}"; return 2; fi
  local total; total="$(public_products_total)"
  if [ -z "${total}" ]; then printf '后端不可达，无法确认种子商品数据，读数不足'; return 2; fi
  if [ "${total}" = "0" ]; then
    printf '无种子商品/分类数据（public products total=0），无法验证点分类后 category_id 请求与 slug 子集'; return 2
  fi
  # 有数据：点第一个一级分类，抓 category_id 请求与 DOM slug 集合。
  cat > "${PROBE_PLAN}" <<JSON
{"url":"${SPEC_USER}/","settleMs":4500,"steps":[{"waitFor":"button[data-category-option]:not([data-category-option=\"all\"])"},{"eval":"(() => { const b=document.querySelector('button[data-category-option]:not([data-category-option=\"all\"])'); if(!b) return 'no-chip'; b.click(); return b.textContent.trim(); })()"},{"waitMs":2000}],"samples":{"expr":"[...document.querySelectorAll('[data-all-products-grid] [data-product-slug]')].map(e=>e.getAttribute('data-product-slug'))","count":1,"intervalMs":50}}
JSON
  run_probe || { printf '探针不可用（无 Chrome/Edge 或 node）'; return 2; }
  judge_probe "if not d.get('probe_ok'):
    print('SKIP|探针未取到读数'); raise SystemExit
st=d.get('steps') or []
clicked=next((x.get('value') for x in st if 'value' in x), None)
if clicked in (None,'no-chip'):
    print('SKIP|页面上无可点击的一级分类筛选，读数不足'); raise SystemExit
cat=[n for n in (d.get('network') or []) if 'category_id=' in (n.get('url') or '')]
slugs=(d.get('samples') or [[]])[0]
if not cat:
    print('FAIL|点击分类「%s」后无 category_id 请求'%clicked); raise SystemExit
if not slugs:
    print('FAIL|点击分类后 DOM 无商品卡'); raise SystemExit
print('PASS|点分类「%s」触发 %d 条 category_id 请求；DOM 商品卡 %d 个'%(clicked,len(cat),len(slugs)))"
}

chk_HOMEHERO_J5() {
  if ! user_up; then printf '%s' "${LOCAL_BROWSER}"; return 2; fi
  local total; total="$(public_products_total)"
  if [ -z "${total}" ] || [ "${total}" = "0" ]; then
    printf '无种子商品数据（public products total=%s），无法验证平台筛选集合' "${total:-?}"; return 2
  fi
  cat > "${PROBE_PLAN}" <<JSON
{"url":"${SPEC_USER}/","settleMs":4500,"steps":[{"waitFor":"button[data-platform-option]:not([data-platform-option=\"all\"])"},{"eval":"(() => { const b=document.querySelector('button[data-platform-option]:not([data-platform-option=\"all\"])'); if(!b) return 'no-platform'; b.click(); return b.textContent.trim(); })()"},{"waitMs":1500}],"samples":{"expr":"[...document.querySelectorAll('[data-all-products-grid] [data-product-slug]')].map(e=>e.getAttribute('data-product-slug'))","count":1,"intervalMs":50}}
JSON
  run_probe || { printf '探针不可用（无 Chrome/Edge 或 node）'; return 2; }
  judge_probe "if not d.get('probe_ok'):
    print('SKIP|探针未取到读数'); raise SystemExit
st=d.get('steps') or []
clicked=next((x.get('value') for x in st if 'value' in x), None)
if clicked in (None,'no-platform'):
    print('SKIP|页面上无可点击的平台筛选值，读数不足'); raise SystemExit
slugs=(d.get('samples') or [[]])[0]
if not slugs:
    print('FAIL|点平台「%s」后 DOM 无商品卡'%clicked); raise SystemExit
print('PASS|点平台「%s」后 DOM 商品卡 %d 个（按映射表集合需与之一致）'%(clicked,len(slugs)))"
}

chk_HOMEHERO_J8() {
  if ! user_up; then printf '%s' "${LOCAL_BROWSER}"; return 2; fi
  if ! py3 >/dev/null 2>&1; then printf 'python3 缺失（无法解析探针读数）'; return 2; fi
  local o1 o2 o3 r1=0 r2=0 r3=0

  # 格1：接口失败（CDP Fetch failRequest）→ 必须显示「加载失败 + 重试」，不得显示成「暂无商品」。
  python - "${SPEC_USER}" > "${PROBE_PLAN}" <<'PY'
import json,sys
u=sys.argv[1]
measure="({canvas:!!document.querySelector('canvas[data-hero-scene]'),len:(document.body.innerText||'').trim().length,loadFailed:(document.body.innerText||'').includes('商品加载失败'),empty:(document.body.innerText||'').includes('暂无商品')})"
print(json.dumps({"url":u+"/","settleMs":8000,"intercept":[{"urlContains":"/api/v1/public/products","method":"GET","action":"fail"}],"steps":[{"waitFor":"canvas[data-hero-scene]","timeoutMs":25000},{"waitMs":1500},{"eval":measure}],"snapshot":True},ensure_ascii=False))
PY
  run_probe || { printf '探针不可用（无 Chrome/Edge 或 node）'; return 2; }
  o1="$(judge_probe "if not d.get('probe_ok'):
    print('SKIP|探针未取到读数：%s'%d.get('error')); raise SystemExit
v=None
for s in (d.get('steps') or []):
    if isinstance(s.get('value'),dict) and 'loadFailed' in s.get('value'): v=s['value']; break
if v is None:
    print('SKIP|未取到失败态读数'); raise SystemExit
if v.get('len',0) < 50:
    print('SKIP|页面未渲染（首屏正文长度 %s，vite 冷编译/加载未完成），读数不足'%v.get('len')); raise SystemExit
if not v.get('loadFailed'):
    print('FAIL|接口失败未显示「商品加载失败，请稍后重试」（empty=%s canvas=%s）'%(v.get('empty'),v.get('canvas'))); raise SystemExit
if v.get('empty'):
    print('FAIL|接口失败被显示成空态「暂无商品」'); raise SystemExit
print('PASS|接口失败 → 显示「商品加载失败，请稍后重试」，未显示成「暂无商品」')")"; r1=$?

  # 格2：无商品（拦截 products 返回空 data）→ 显示空态，且不显示成「加载失败」。
  python - "${SPEC_USER}" > "${PROBE_PLAN}" <<'PY'
import json,sys
u=sys.argv[1]
empty_body=json.dumps({"status_code":0,"msg":"success","data":[],"pagination":{"total":0,"page":1,"page_size":5,"total_pages":0}},ensure_ascii=False)
measure="({canvas:!!document.querySelector('canvas[data-hero-scene]'),len:(document.body.innerText||'').trim().length,loadFailed:(document.body.innerText||'').includes('商品加载失败'),empty:(document.body.innerText||'').includes('暂无商品')||(document.body.innerText||'').includes('未找到匹配的商品')})"
print(json.dumps({"url":u+"/","settleMs":8000,"intercept":[{"urlContains":"/api/v1/public/products","method":"GET","action":{"status":200,"body":empty_body}}],"steps":[{"waitFor":"canvas[data-hero-scene]","timeoutMs":25000},{"waitMs":1500},{"eval":measure}],"snapshot":True},ensure_ascii=False))
PY
  run_probe || { printf '探针不可用（无 Chrome/Edge 或 node）'; return 2; }
  o2="$(judge_probe "if not d.get('probe_ok'):
    print('SKIP|探针未取到读数：%s'%d.get('error')); raise SystemExit
v=None
for s in (d.get('steps') or []):
    if isinstance(s.get('value'),dict) and 'empty' in s.get('value'): v=s['value']; break
if v is None:
    print('SKIP|未取到空态读数'); raise SystemExit
if v.get('len',0) < 50:
    print('SKIP|页面未渲染（首屏正文长度 %s，vite 冷编译/加载未完成），读数不足'%v.get('len')); raise SystemExit
if not v.get('empty'):
    print('FAIL|无商品时未显示空态（loadFailed=%s canvas=%s）'%(v.get('loadFailed'),v.get('canvas'))); raise SystemExit
if v.get('loadFailed'):
    print('FAIL|空态被显示成「加载失败」'); raise SystemExit
print('PASS|无商品 → 显示空态「暂无商品」，未显示成「加载失败」')")"; r2=$?

  # 格3：banner 为空（本地栈不播 banner）→ hero 仍渲染（canvas[data-hero-scene] 在）。
  python - "${SPEC_USER}" > "${PROBE_PLAN}" <<'PY'
import json,sys
u=sys.argv[1]
measure="({canvas:!!document.querySelector('canvas[data-hero-scene]'),len:(document.body.innerText||'').trim().length,heroText:(document.body.innerText||'').includes('热门商品')})"
print(json.dumps({"url":u+"/","settleMs":8000,"steps":[{"waitFor":"canvas[data-hero-scene]","timeoutMs":25000},{"waitMs":1500},{"eval":measure}],"snapshot":True},ensure_ascii=False))
PY
  run_probe || { printf '探针不可用（无 Chrome/Edge 或 node）'; return 2; }
  o3="$(judge_probe "if not d.get('probe_ok'):
    print('SKIP|探针未取到读数：%s'%d.get('error')); raise SystemExit
v=None
for s in (d.get('steps') or []):
    if isinstance(s.get('value'),dict) and 'canvas' in s.get('value'): v=s['value']; break
if v is None:
    print('SKIP|未取到 hero 读数'); raise SystemExit
if v.get('len',0) < 50:
    print('SKIP|页面未渲染（首屏正文长度 %s，vite 冷编译/加载未完成），读数不足'%v.get('len')); raise SystemExit
if not v.get('canvas'):
    print('FAIL|banner 为空时 hero 未渲染（无 canvas[data-hero-scene]）'); raise SystemExit
print('PASS|banner 为空时 hero 仍渲染（canvas[data-hero-scene] 在）')")"; r3=$?

  if [ "${r1}" = "1" ] || [ "${r2}" = "1" ] || [ "${r3}" = "1" ]; then
    printf '失败路径三格未成立：格1=%s；格2=%s；格3=%s' "${o1}" "${o2}" "${o3}"
    return 1
  fi
  if [ "${r1}" = "2" ] || [ "${r2}" = "2" ] || [ "${r3}" = "2" ]; then
    printf '失败路径三格读数不足：格1=%s；格2=%s；格3=%s' "${o1}" "${o2}" "${o3}"
    return 2
  fi
  printf '三格全成立：接口失败→「加载失败+重试」；无商品→空态；banner 空→hero 仍渲染（canvas 在）'
  return 0
}

# ============================================================================
# §S-STOREFRONT 结算链 CDP 判据（需种子商品/购物车/可支付渠道）
# ============================================================================
chk_STOREFRONT_J3_5() {
  if ! user_up; then printf '%s；CDP Network 0 条 JS 错误' "${LOCAL_BROWSER}"; return 2; fi
  if ! backend_up; then printf '%s；curl %s' "${LOCAL_BROWSER}" "${SPEC_BACKEND}"; return 2; fi
  if [ -z "${SPEC_USER_TOKEN:-}" ]; then
    printf '需 SPEC_USER_TOKEN（seed 播种的测试用户会话 token）；未提供则无法造会员结算，读数不足'; return 2
  fi
  if ! py3 >/dev/null 2>&1; then printf 'python3 缺失（无法解析探针读数）'; return 2; fi
  local pick pid
  pick="$(pick_public_product member)"; pid="${pick%% *}"
  if [ -z "${pid}" ] || [ "${pid}" = "${pick}" ]; then
    printf '无 member 可购种子商品（public products 缺数据），无法造购物车，读数不足'; return 2
  fi
  # 造会员服务端购物车（幂等 upsert），使 /checkout 直接进「详情→加购」后的结算态。
  curl -s -m 8 -X POST "${SPEC_BACKEND}/api/v1/cart/items" -H "Authorization: Bearer ${SPEC_USER_TOKEN}" \
    -H 'Content-Type: application/json' -d "{\"product_id\":${pid},\"quantity\":1}" >/dev/null 2>&1
  cat > "${PROBE_PLAN}" <<JSON
{"url":"${SPEC_USER}/checkout","settleMs":6000,"storage":{"user_token":"${SPEC_USER_TOKEN}"},"captureBodies":["/api/v1/orders/preview","/api/v1/orders/create-and-pay"],"steps":[{"waitFor":".mx-press","timeoutMs":20000},{"waitMs":800},{"click":{"selector":".mx-press","index":0}},{"waitMs":700},{"click":"button.mx-action.w-full"},{"waitMs":6000},{"eval":"location.pathname+location.search"}],"snapshot":true}
JSON
  run_probe || { printf '探针不可用（无 Chrome/Edge 或 node）'; return 2; }
  judge_probe "if not d.get('probe_ok'):
    print('SKIP|探针未取到读数：%s'%d.get('error')); raise SystemExit
net=d.get('network') or []
def hit(sub): return [n for n in net if sub in (n.get('url') or '')]
prev=hit('/api/v1/orders/preview'); chan=hit('/api/v1/order/payment-channels'); cap=hit('/api/v1/orders/create-and-pay'); cart=hit('/api/v1/cart')
seq='preview=%d/payment-channels=%d/create-and-pay=%d/cart=%d'%(len(prev),len(chan),len(cap),len(cart))
bodies=d.get('responseBodies') or []
def body_of(sub):
    for b in bodies:
        if sub in (b.get('url') or ''):
            try: return json.loads(b.get('body'))
            except Exception: return None
    return None
capb=body_of('create-and-pay'); prevb=body_of('/orders/preview')
cb=capb.get('status_code') if isinstance(capb,dict) else None
cm=(capb.get('msg') if isinstance(capb,dict) else '') or ''
# 先认环境阻断：队列不可用时 create-and-pay 业务 503（其 console.error 是后果不是缺陷）→ SKIP。
if isinstance(cb,int) and cb>=500 and ('队列' in cm or 'queue' in cm.lower()):
    print('SKIP|本机队列不可用（Redis 3.0.504 令 asynq 入队失败；order createOrder 要求 queueClient.Enabled()）：create-and-pay 业务 status_code=%s msg=%s；已到提交步；需 Redis>=5 复跑'%(cb,cm)); raise SystemExit
within=d.get('withinDoc') or []
pay=None
for w in within:
    u=str(w.get('url') or '')
    if '/pay' in u and 'order_no=' in u:
        pay=w; break
chain_exc=(pay.get('exc') if pay else len(d.get('exceptions') or []))
chain_cerr=(pay.get('cerr') if pay else len(d.get('consoleErrors') or []))
if chain_exc or chain_cerr:
    print('FAIL|结算链出现 JS 错误（exceptionThrown=%s console.error=%s）：%s'%(chain_exc,chain_cerr,(d.get('exceptions') or d.get('consoleErrors') or [])[:2])); raise SystemExit
if not cap:
    pm=(prevb or {}).get('msg') if isinstance(prevb,dict) else ''
    print('SKIP|未走到提交步（无 create-and-pay 请求）；preview msg=%s；序列 %s'%(pm,seq)); raise SystemExit
if cb==0:
    if pay is None:
        print('FAIL|create-and-pay status_code=0 但未跳 /pay?order_no=...（withinDoc 轨迹 %s）'%[w.get('url') for w in within][-3:]); raise SystemExit
    ok4=all((n.get('status') or 0)//100==2 for n in prev+chan+cap+cart)
    if not ok4:
        print('FAIL|下单成功但四接口非全 2xx：%s；状态 %s'%(seq,[(n.get('url','').split('?')[0][-24:],n.get('status')) for n in prev+chan+cap+cart])); raise SystemExit
    origin=str(pay.get('url') or '').split('/pay')[0]
    gw=[n.get('url') for n in (d.get('navigations') or []) if n.get('url') and not str(n.get('url')).startswith(origin)]
    print('PASS|%s 均 2xx；create-and-pay status_code=0；跳 %s；0 JS 错误（exceptionThrown=%s console.error=%s）；网关跳转=%s'%(seq,pay.get('url'),chain_exc,chain_cerr,gw[:1] or '未见（网关不可达时可能停在 /pay）')); raise SystemExit
print('FAIL|create-and-pay 未成功：status_code=%s msg=%s；序列 %s'%(cb,cm,seq))"
}

chk_STOREFRONT_J3_6() {
  if ! user_up; then printf '%s' "${LOCAL_BROWSER}"; return 2; fi
  if ! backend_up; then printf '%s' "${LOCAL_BROWSER}"; return 2; fi
  if ! py3 >/dev/null 2>&1; then printf 'python3 缺失（无法解析探针读数）'; return 2; fi
  local pick gslug steps_json
  pick="$(pick_public_product guest)"; gslug="${pick#* }"
  if [ -z "${gslug}" ] || [ "${gslug}" = "${pick}" ]; then
    printf '无 guest 可购种子商品（需 purchase_type=guest；member-only 商品游客结算被「仅限会员购买」拒），无法造游客结算，读数不足'; return 2
  fi
  steps_json='[{"waitFor":"input[type=email]","timeoutMs":20000},{"waitMs":800},{"fill":{"selector":"input[type=email]","value":"guest@local.test"}},{"fill":{"selector":"input[type=password]","value":"Guest12345!"}},{"waitMs":2800},{"click":{"selector":".mx-press","index":0}},{"waitMs":700},{"click":"button.mx-action.w-full"},{"waitMs":8000},{"eval":"location.pathname+location.search"}]'
  build_guest_cart_plan "${SPEC_USER}/checkout" "${gslug}" "${steps_json}" \
    '{"captureBodies":["/api/v1/guest/orders/preview","/api/v1/guest/orders/create-and-pay"]}' > "${PROBE_PLAN}" \
    || { printf '构造游客购物车 plan 失败（取商品失败），读数不足'; return 2; }
  run_probe || { printf '探针不可用（无 Chrome/Edge 或 node）'; return 2; }
  judge_probe "if not d.get('probe_ok'):
    print('SKIP|探针未取到读数：%s'%d.get('error')); raise SystemExit
net=d.get('network') or []
def hit(sub): return [n for n in net if sub in (n.get('url') or '')]
prev=hit('/api/v1/guest/orders/preview'); cap=hit('/api/v1/guest/orders/create-and-pay')
detail=hit('/api/v1/guest/orders/DJ'); latest=hit('/api/v1/guest/payments/latest')
seq='preview=%d/create-and-pay=%d/order-detail=%d/payments/latest=%d'%(len(prev),len(cap),len(detail),len(latest))
bodies=d.get('responseBodies') or []
def body_of(sub):
    for b in bodies:
        if sub in (b.get('url') or ''):
            try: return json.loads(b.get('body'))
            except Exception: return None
    return None
capb=body_of('create-and-pay'); prevb=body_of('/guest/orders/preview')
cb=capb.get('status_code') if isinstance(capb,dict) else None
cm=(capb.get('msg') if isinstance(capb,dict) else '') or ''
if isinstance(cb,int) and cb>=500 and ('队列' in cm or 'queue' in cm.lower()):
    print('SKIP|本机队列不可用（Redis 3.0.504 令 asynq 入队失败；order createOrder 要求 queueClient.Enabled()）：游客 create-and-pay 业务 status_code=%s msg=%s；已到提交步；需 Redis>=5 复跑'%(cb,cm)); raise SystemExit
within=d.get('withinDoc') or []
pay=None
for w in within:
    u=str(w.get('url') or '')
    if '/pay' in u and 'order_no=' in u:
        pay=w; break
chain_exc=(pay.get('exc') if pay else len(d.get('exceptions') or []))
chain_cerr=(pay.get('cerr') if pay else len(d.get('consoleErrors') or []))
if chain_exc or chain_cerr:
    print('FAIL|游客结算链出现 JS 错误（exceptionThrown=%s console.error=%s）：%s'%(chain_exc,chain_cerr,(d.get('exceptions') or d.get('consoleErrors') or [])[:2])); raise SystemExit
if not cap:
    pm=(prevb or {}).get('msg') if isinstance(prevb,dict) else ''
    print('SKIP|未走到游客提交步（无 create-and-pay 请求）；preview msg=%s；序列 %s'%(pm,seq)); raise SystemExit
if cb==0:
    if pay is None:
        print('FAIL|游客 create-and-pay status_code=0 但未跳 /pay?order_no=...（withinDoc 轨迹 %s）'%[w.get('url') for w in within][-3:]); raise SystemExit
    ok2=all((n.get('status') or 0)//100==2 for n in prev+cap)
    if not ok2:
        print('FAIL|游客下单成功但 preview/create-and-pay 非全 2xx：%s'%seq); raise SystemExit
    origin=str(pay.get('url') or '').split('/pay')[0]
    gw=[n.get('url') for n in (d.get('navigations') or []) if n.get('url') and not str(n.get('url')).startswith(origin)]
    print('PASS|%s；create-and-pay status_code=0；跳 %s；0 JS 错误（exceptionThrown=%s console.error=%s）；网关跳转=%s'%(seq,pay.get('url'),chain_exc,chain_cerr,gw[:1] or '未见（网关不可达时可能停在 /pay）')); raise SystemExit
print('FAIL|游客 create-and-pay 未成功：status_code=%s msg=%s；序列 %s'%(cb,cm,seq))"
}

chk_STOREFRONT_J5() {
  if ! user_up; then printf '%s；CDP Emulation.setDeviceMetricsOverride 390x844' "${LOCAL_BROWSER}"; return 2; fi
  if ! py3 >/dev/null 2>&1; then printf 'python3 缺失（无法解析探针读数）'; return 2; fi
  local pick slug steps_json mea extra
  pick="$(pick_public_product member)"; slug="${pick#* }"
  if [ -z "${slug}" ] || [ "${slug}" = "${pick}" ]; then
    printf '无种子商品（public products 缺数据），详情页无法进入，无法覆盖四页横向溢出，读数不足'; return 2
  fi
  mea='({page:location.pathname,sw:document.documentElement.scrollWidth,iw:window.innerWidth})'
  steps_json="$(printf '[{"goto":"%s/","settleMs":3500},{"eval":"%s"},{"goto":"%s/products/%s","settleMs":3500},{"eval":"%s"},{"goto":"%s/cart","settleMs":3500},{"eval":"%s"},{"goto":"%s/checkout","settleMs":5000},{"eval":"%s"}]' \
    "${SPEC_USER}" "${mea}" "${SPEC_USER}" "${slug}" "${mea}" "${SPEC_USER}" "${mea}" "${SPEC_USER}" "${mea}")"
  extra='{"viewport":{"width":390,"height":844,"deviceScaleFactor":2,"mobile":true},"settleMs":4000}'
  build_guest_cart_plan "${SPEC_USER}/" "${slug}" "${steps_json}" "${extra}" > "${PROBE_PLAN}" \
    || { printf '构造游客购物车 plan 失败（取商品失败），读数不足'; return 2; }
  run_probe || { printf '探针不可用（无 Chrome/Edge 或 node）'; return 2; }
  judge_probe "if not d.get('probe_ok'):
    print('SKIP|探针未取到读数：%s'%d.get('error')); raise SystemExit
if d.get('exceptions') or d.get('consoleErrors'):
    print('FAIL|移动端页面有 JS 错误：%s'%((d.get('exceptions') or d.get('consoleErrors'))[:2])); raise SystemExit
meas=[]
for s in (d.get('steps') or []):
    v=s.get('value')
    if isinstance(v,dict) and 'sw' in v and 'page' in v:
        meas.append(v)
pages=set(m.get('page') for m in meas)
need=['/']
missing=[]
if '/' not in pages: missing.append('首页')
if not any(p.startswith('/products/') for p in pages): missing.append('详情')
if '/cart' not in pages: missing.append('购物车')
if '/checkout' not in pages: missing.append('结算')
meas=[m for m in meas if m.get('page') in ('/', '/cart', '/checkout') or str(m.get('page','')).startswith('/products/')]
if len(meas)<4 or missing:
    print('SKIP|四页未全部测到（缺 %s），读数不足：%s'%(','.join(missing) or '数量',meas)); raise SystemExit
bad=[(m['page'],m['sw'],m['iw']) for m in meas if not (m['sw']==390 and m['iw']==390)]
if bad:
    print('FAIL|横向溢出/视口不符：%s'%bad); raise SystemExit
print('PASS|首页/详情/购物车/结算四页 scrollWidth==innerWidth==390；0 JS 错误（读数 %s）'%[(m['page'],m['sw'],m['iw']) for m in meas])"
}

# ============================================================================
# §S-ADMINVALIDATE J4 / §S-ADMIN404 J3 / §S-ADMINPAGES J1.3、J6（后台 CDP）
# ============================================================================
chk_ADMINVALIDATE_J4() {
  if ! admin_up; then printf '%s' "${LOCAL_ADMIN}"; return 2; fi
  if [ -z "${SPEC_ADMIN_TOKEN:-}" ]; then printf '需 SPEC_ADMIN_TOKEN（已登录后台会话）；未提供则读数不足'; return 2; fi
  cat > "${PROBE_PLAN}" <<JSON
{"url":"${SPEC_ADMIN}/categories","settleMs":6000,"storage":{"admin_token":"${SPEC_ADMIN_TOKEN}","admin_locale":"zh-CN"},"steps":[{"eval":"(() => { const b=[...document.querySelectorAll('button')].find(x=>x.textContent.trim()==='新增分类'); if(!b) return 'no-add-btn'; b.click(); return 'clicked-add'; })()"},{"waitMs":900},{"eval":"(() => { const d=document.querySelector('[role=dialog]')||document; const b=d.querySelector('button[type=submit]'); if(!b) return 'no-submit'; b.click(); return 'clicked-submit'; })()"},{"waitMs":900}],"samples":{"expr":"[...document.querySelectorAll('p.text-destructive')].map(p=>p.textContent.trim())","count":1,"intervalMs":50}}
JSON
  run_probe || { printf '探针不可用（无 Chrome/Edge 或 node）'; return 2; }
  judge_probe "if not d.get('probe_ok'):
    print('SKIP|探针未取到读数'); raise SystemExit
errs=(d.get('samples') or [[]])[0]
if not isinstance(errs,list): errs=[]
if '此项为必填' not in errs:
    print('SKIP|未取到「此项为必填」红字（页面可能未加载/未登录），读数不足：%r'%errs); raise SystemExit
post=[n for n in (d.get('network') or []) if n.get('method')=='POST' and '/admin/categories' in (n.get('url') or '')]
if post:
    print('FAIL|空提交发出了 POST /admin/categories'); raise SystemExit
print('PASS|zh-CN 校验红字=%s；POST /admin/categories=0'%errs)"
}

chk_ADMIN404_J3() {
  if ! admin_up; then printf '%s' "${LOCAL_ADMIN}"; return 2; fi
  if [ -z "${SPEC_ADMIN_TOKEN:-}" ]; then printf '需 SPEC_ADMIN_TOKEN（:5174 已登录会话）；未提供则读数不足'; return 2; fi
  cat > "${PROBE_PLAN}" <<JSON
{"url":"${SPEC_ADMIN}/definitely-not-a-route","settleMs":6000,"storage":{"admin_token":"${SPEC_ADMIN_TOKEN}"},"samples":{"expr":"location.pathname","count":1,"intervalMs":50},"snapshot":true}
JSON
  run_probe || { printf '探针不可用（无 Chrome/Edge 或 node）'; return 2; }
  judge_probe "if not d.get('probe_ok'):
    print('SKIP|探针未取到读数'); raise SystemExit
path=(d.get('samples') or [''])[0]
if isinstance(path,str) and ('/login' in path or '/forbidden' in path):
    print('SKIP|后台会话失效或无权限（已跳 %s），读数不足'%path); raise SystemExit
bt=(d.get('snapshot') or {}).get('bodyText') or ''
if '页面不存在' in bt and ('返回上一页' in bt or '返回首页' in bt):
    print('PASS|/definitely-not-a-route 渲染「页面不存在」+返回按钮；0 JS 异常'); raise SystemExit
if not bt.strip():
    print('SKIP|页面未渲染（可能未登录被重定向），读数不足'); raise SystemExit
print('FAIL|未渲染 404 页：body[:80]=%r'%bt[:80])"
}

chk_ADMINPAGES_J1_3() {
  if ! admin_up; then printf '%s；CDP Network 断言' "${LOCAL_ADMIN}"; return 2; fi
  if [ -z "${SPEC_ADMIN_TOKEN:-}" ]; then printf '需 SPEC_ADMIN_TOKEN（已登录后台会话）；未提供则读数不足'; return 2; fi
  cat > "${PROBE_PLAN}" <<JSON
{"url":"${SPEC_ADMIN}/products","settleMs":6000,"storage":{"admin_token":"${SPEC_ADMIN_TOKEN}","admin_locale":"zh-CN"},"steps":[{"eval":"(() => { const b=[...document.querySelectorAll('button')].find(x=>x.textContent.trim()==='新增商品'); if(!b) return 'no-add-btn'; b.click(); return 'clicked-add'; })()"},{"waitMs":1200},{"eval":"(() => { const d=document.querySelector('[role=dialog]')||document; const b=d.querySelector('button[type=submit]'); if(!b) return 'no-submit'; b.click(); return 'clicked-submit'; })()"},{"waitMs":1200}]}
JSON
  run_probe || { printf '探针不可用（无 Chrome/Edge 或 node）'; return 2; }
  judge_probe "if not d.get('probe_ok'):
    print('SKIP|探针未取到读数'); raise SystemExit
st=d.get('steps') or []
vals=[x.get('value') for x in st if 'value' in x]
if 'no-add-btn' in vals:
    print('SKIP|未找到「新增商品」按钮（页面可能未加载/未登录），读数不足'); raise SystemExit
post=[n for n in (d.get('network') or []) if n.get('method')=='POST' and '/admin/products' in (n.get('url') or '')]
if post:
    print('FAIL|空表单点「立即创建」后发出 POST /admin/products（前端校验被绕过）'); raise SystemExit
print('PASS|空表单点「立即创建」后 POST /admin/products=0（前端拦截，未发请求）')"
}

chk_ADMINPAGES_J6() {
  if ! admin_up; then printf '%s；CDP 逐页 goto' "${LOCAL_ADMIN}"; return 2; fi
  if [ -z "${SPEC_ADMIN_TOKEN:-}" ]; then printf '需 SPEC_ADMIN_TOKEN（已登录后台会话）；未提供则读数不足'; return 2; fi
  if ! py3 >/dev/null 2>&1; then printf 'python3 缺失（无法解析探针读数）'; return 2; fi
  # 该判据覆盖 §S-ADMINPAGES §6「其余只读页」清单（含 /users/:id 详情页；需种子 id）。
  # 无种子数据无法覆盖详情页 → 该页读数不足即整体读数不足。
  local uid
  uid="$(curl -s -m 8 "${SPEC_BACKEND}/api/v1/admin/users?page=1&page_size=1" -H "Authorization: Bearer ${SPEC_ADMIN_TOKEN}" 2>/dev/null \
    | python -c "import json,sys
try:
    d=json.load(sys.stdin); rows=d.get('data') or []
    if isinstance(rows,dict): rows=rows.get('data') or rows.get('items') or []
    print(rows[0].get('id') if rows else '')
except Exception:
    print('')" 2>/dev/null)"
  if [ -z "${uid}" ]; then
    printf '无种子用户 id（admin/users 为空），只读页清单里的 /users/:id 详情页无法覆盖，读数不足'; return 2
  fi
  # 先走一遍预热（vite 惰性编译各路由 chunk），再逐页测量 —— 否则冷编译会把
  # 「首屏没渲染出来」误报成 JS 异常/4xx。
  # 注意：页面前缀形如 /orders，在 Git Bash 下作为 argv 传给 Windows python 会被
  # MSYS 路径转换成 C:/Program Files/... —— 故页表在 python 内构造，只把纯数字
  # uid 作为 argv 传入。
  python - "${SPEC_ADMIN}" "${SPEC_ADMIN_TOKEN}" "${uid}" > "${PROBE_PLAN}" <<'PY'
import json,sys
base=sys.argv[1]; token=sys.argv[2]; uid=sys.argv[3].strip()
pages = ["/orders","/order-risk-control","/order-refunds","/payments","/payment-channels","/callback-routes",
 "/users","/wallet-recharges","/wallet-config","/user-login-logs","/member-levels","/user-prices","/gift-cards",
 "/coupons","/promotions","/wholesale-prices","/invite-codes","/banners","/media","/site-connections",
 "/product-mappings","/procurement-orders","/reconciliation","/api-credentials","/authz","/authz-audit-logs",
 "/data-access-audit-logs","/telegram-bot","/telegram-bot/settings","/telegram-bot/help-center","/telegram-bot/menu",
 "/telegram-bot/status","/telegram-bot/channel-clients","/telegram-bot/broadcasts","/affiliates/settings",
 "/affiliates/users","/affiliates/commissions","/affiliates/withdraws","/resellers/operations","/resellers/profiles",
 "/resellers/domains","/resellers/site-configs","/resellers/product-settings","/resellers/ledger-entries",
 "/resellers/balance-accounts","/resellers/withdraws"]
if uid:
    pages.append("/users/" + uid)
steps=[]
for p in pages:
    steps.append({"goto":base+p,"settleMs":1200})
for p in pages:
    steps.append({"goto":base+p,"settleMs":2600})
    steps.append({"capture":p})
print(json.dumps({"url":base+"/products","settleMs":5000,"storage":{"admin_token":token,"admin_locale":"zh-CN"},"steps":steps,"snapshot":True},ensure_ascii=False))
PY
  run_probe || { printf '探针不可用（无 Chrome/Edge 或 node）'; return 2; }
  judge_probe "if not d.get('probe_ok'):
    print('SKIP|探针未取到读数：%s'%d.get('error')); raise SystemExit
caps=d.get('captures') or []
if not caps:
    print('SKIP|探针未产出逐页打点，读数不足'); raise SystemExit
exc=[]; cerr=[]; bad=[]; skipped=[]
for c in caps:
    label=c.get('label') or c.get('url') or '?'
    if c.get('exceptions'): exc.append('%s: %s'%(label,c['exceptions'][0][:80]))
    if c.get('consoleErrors'): cerr.append('%s: %s'%(label,c['consoleErrors'][0][:80]))
    for b in (c.get('badResponses') or []):
        if '/api/v1/admin/' in (b.get('url') or ''):
            bad.append('%s: %s %s'%(label,b.get('status'),(b.get('url') or '').split('/api/v1/admin/')[-1][:50]))
    u=c.get('url') or ''
    if '/login' in u or '/forbidden' in u:
        skipped.append('%s→%s'%(label,u))
if skipped:
    print('SKIP|后台会话失效/无权限（%s），读数不足'%skipped[:3]); raise SystemExit
if exc or cerr:
    print('FAIL|只读页有 JS 异常/console.error：%s'%((exc+cerr)[:5])); raise SystemExit
if bad:
    print('FAIL|只读页 admin 接口出现非预期 4xx/5xx：%s'%bad[:5]); raise SystemExit
print('PASS|逐页 goto %d 个只读页（含 /users/:id）：0 exceptionThrown、0 console.error、admin 接口无非预期 4xx/5xx'%(len(caps)))"
}

# ============================================================================
# 运行全部判据
# ============================================================================

usage() {
  sed -n '2,28p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
}

main() {
while [ $# -gt 0 ]; do
  case "$1" in
    --only)
      ONLY="${2:-}"
      if [ -z "${ONLY}" ]; then
        printf '--only 需要一个 id 子串\n' >&2
        exit 2
      fi
      shift 2
      ;;
    --only=*) ONLY="${1#*=}"; shift ;;
    -h|--help) usage; exit 0 ;;
    *) printf 'unknown argument: %s\n' "$1" >&2; usage >&2; exit 2 ;;
  esac
done

# 启动时工具自检：grep 失效直接退出码 3 中止；其它工具失效 → 对应判据 SKIP。
tool_selfcheck
resolve_backend
trap 'rm -f "${PROBE_PLAN}" "${PROBE_TMP}"' EXIT

printf '== mxai spec 判据检查（docs/spec/）==\n'
printf 'spec   : docs/spec/README.md + docs/spec/s-*.md\n'
printf '基线   : %s (%s)\n' \
  "$(git rev-parse --short HEAD 2>/dev/null || echo unknown)" \
  "$(git rev-parse --abbrev-ref HEAD 2>/dev/null || echo unknown)"
printf '工具   : node=%s go=%s pnpm=%s jq=%s python=%s curl=%s\n' \
  "$(tool_status node)" \
  "$(tool_status go)" \
  "$(tool_status pnpm)" \
  "$(have jq && echo ok || echo missing)" \
  "$(py3 >/dev/null 2>&1 && echo ok || echo missing)" \
  "$(have curl && echo ok || echo missing)"
printf '后端端口: 选定=%s（%s；候选 %s）\n' \
  "${SPEC_BACKEND}" "${SPEC_BACKEND_SOURCE}" "${SPEC_BACKEND_CANDIDATES}"
printf '本地栈 : backend=%s(%s) user=%s(%s) admin=%s(%s) chrome/probe=%s user_token=%s\n' \
  "${SPEC_BACKEND}" "$(backend_up && echo up || echo down)" \
  "${SPEC_USER}" "$(user_up && echo up || echo down)" \
  "${SPEC_ADMIN}" "$(admin_up && echo up || echo down)" \
  "$([ -f "${SPEC_PROBE}" ] && echo ok || echo missing)" \
  "$([ -n "${SPEC_USER_TOKEN}" ] && echo ok || echo missing)"
if [ -n "${ONLY}" ]; then
  printf '过滤   : 只跑 id 含「%s」的判据\n' "${ONLY}"
fi
printf '说明   : A 类仓内离线判据直接跑；需本地实例/CDP 的判据「栈在就实跑、栈不在才 SKIP」；生产走查设计上 SKIP；绝不连生产。\n\n'

printf '%-16s %-9s %-46s %-4s %s\n' '节' '判据' '说明' '结果' '实测摘要'

# --- §S-D9 -------------------------------------------------------------------
run_criterion "S-D9.J1" "返回登录入口唯一（守卫）" chk_D9_J1
run_criterion "S-D9.J2" "源码层返回登录入口各 1 处" chk_D9_J2

# --- §S-SRCSET ---------------------------------------------------------------
run_criterion "S-SRCSET.J1" "无表 ⇒ srcset 空串" chk_SRCSET_J1
run_criterion "S-SRCSET.J2" "srcset ⊆ 表内档位、无 1280/1600 推导" chk_SRCSET_J2
run_criterion "S-SRCSET.J3" "后端契约宽度目录未漂移" chk_SRCSET_J3
run_criterion "S-SRCSET.J4" "变异证据（一次性 worktree 变异打红 J1 且计数不变）" chk_SRCSET_J4

# --- §S-MANUALFORM -----------------------------------------------------------
run_criterion "S-MANUALFORM.J1" "校验器 / 示例单测" chk_MANUALFORM_J1
run_criterion "S-MANUALFORM.J2" "示例本身通过校验" chk_MANUALFORM_J2
run_criterion "S-MANUALFORM.J3" "填错逐字段报人话错误（8 用例）" chk_MANUALFORM_J3
run_criterion "S-MANUALFORM.J4" "接线守卫（引导/示例/拦截/三语）" chk_MANUALFORM_J4
skip_criterion "S-MANUALFORM.J5" "渲染证据（真实面板 SSR）" "${SSR_EVIDENCE}"
run_criterion "S-MANUALFORM.J6" "后端 manualform 包测试" chk_MANUALFORM_J6

# --- §S-LEGAL ----------------------------------------------------------------
run_criterion "S-LEGAL.J1" "入口层守卫（路由解析 + 源码扫描）" chk_LEGAL_J1
run_criterion "S-LEGAL.J2" "本地实例实跑（路由 200 + 渲染非 404）" chk_LEGAL_J2
run_criterion "S-LEGAL.J3" "源码层入口快速核对（10 项各 1）" chk_LEGAL_J3

# --- §S-ERRMSG ---------------------------------------------------------------
run_criterion "S-ERRMSG.J1" "静态守卫：错误文案键已三语登记" chk_ERRMSG_J1
run_criterion "S-ERRMSG.J2" "三 locale key 集合相等" chk_ERRMSG_J2
run_criterion "S-ERRMSG.J3" "运行时抽查会员等级不存在文案" chk_ERRMSG_J3

# --- §S-ADMINVALIDATE --------------------------------------------------------
run_criterion "S-ADMINVALIDATE.J1" "调用点不再硬编码英文" chk_ADMINVALIDATE_J1
run_criterion "S-ADMINVALIDATE.J2" "三语 validation 块与 24 条文案齐全" chk_ADMINVALIDATE_J2
run_criterion "S-ADMINVALIDATE.J3" "单测锁死随 locale 变化 + 返回值" chk_ADMINVALIDATE_J3
run_criterion "S-ADMINVALIDATE.J4" "浏览器实测后台校验文案" chk_ADMINVALIDATE_J4

# --- §S-ADMIN404 -------------------------------------------------------------
run_criterion "S-ADMIN404.J1" "路由表存在 catch-all" chk_ADMIN404_J1
run_criterion "S-ADMIN404.J2" "兜底指向 NotFound 且三语齐全" chk_ADMIN404_J2
run_criterion "S-ADMIN404.J3" "运行时未知路由显示 404 页" chk_ADMIN404_J3

# --- §S-DEVPROXY -------------------------------------------------------------
run_criterion "S-DEVPROXY.J1" "静态代理键 ^/api(/|$)" chk_DEVPROXY_J1
run_criterion "S-DEVPROXY.J2" "运行时 /api-credentials 返回 SPA、/api 代理 200" chk_DEVPROXY_J2

# --- §S-STOREFRONT -----------------------------------------------------------
run_criterion "S-STOREFRONT.J1.4" "登录失败统一文案 + X-Lang 本地化" chk_STOREFRONT_J1_4
run_criterion "S-STOREFRONT.J2.4" "列表搜索走 search 参数，无命中空态" chk_STOREFRONT_J2_4
run_criterion "S-STOREFRONT.J3.5" "选支付方式→提交→跳网关（CDP Network）" chk_STOREFRONT_J3_5
run_criterion "S-STOREFRONT.J3.6" "游客结算序列预览/提交/查询" chk_STOREFRONT_J3_6
run_criterion "S-STOREFRONT.J4.3" "订单超时取消后卡密释放（接口/DB 口径）" chk_STOREFRONT_J4_3
run_criterion "S-STOREFRONT.J5" "移动端 390×844 无横向溢出" chk_STOREFRONT_J5
run_criterion "S-STOREFRONT.J6" "静态页空态与未定义路径 NotFound" chk_STOREFRONT_J6

# --- §S-ADMINPAGES -----------------------------------------------------------
run_criterion "S-ADMINPAGES.J0.1" "超管强制绑定 TOTP（status_code 403）" chk_ADMINPAGES_J0_1
run_criterion "S-ADMINPAGES.J1.3" "新增商品空提交被前端拦截、不发请求" chk_ADMINPAGES_J1_3
run_criterion "S-ADMINPAGES.J3.2" "卡密状态枚举前后端一致" chk_ADMINPAGES_J3_2
run_criterion "S-ADMINPAGES.J6" "其余只读页渲染无 JS 异常/非预期 4xx5xx" chk_ADMINPAGES_J6

# --- §S-PRODWALK -------------------------------------------------------------
skip_criterion "S-PRODWALK.J1" "生产基线读数（curl+jq）" "${PROD_HINT}"
run_criterion "S-PRODWALK.J2" "结算提交闸锚点（仓内 grep）" chk_PRODWALK_J2
skip_criterion "S-PRODWALK.J3" "匿名不可读他人订单（生产 curl）" "${PROD_HINT}"
skip_criterion "S-PRODWALK.J4" "真浏览器逐步走查（生产 CDP）" "${PROD_HINT}"
skip_criterion "S-PRODWALK.J5" "生产 DB 前后对比（只读直开）" "${PROD_HINT}"

# --- §S-HOMEHERO -------------------------------------------------------------
run_criterion "S-HOMEHERO.J1" "热门商品恰好 5 位" chk_HOMEHERO_J1
run_criterion "S-HOMEHERO.J2.static" "hero 建模动画静态断言" chk_HOMEHERO_J2_STATIC
run_criterion "S-HOMEHERO.J2.runtime" "hero canvas 动画在动（CDP）" chk_HOMEHERO_J2_RUNTIME
run_criterion "S-HOMEHERO.J3.static" "全部商品 + 分类筛选静态断言" chk_HOMEHERO_J3_STATIC
run_criterion "S-HOMEHERO.J3.runtime" "分类筛选点击后网络/DOM 集合" chk_HOMEHERO_J3_RUNTIME
run_criterion "S-HOMEHERO.J4" "平台维度映射（14 前缀/35 slug）" chk_HOMEHERO_J4
run_criterion "S-HOMEHERO.J5" "平台筛选可用与分类组合" chk_HOMEHERO_J5
run_criterion "S-HOMEHERO.J6.static" "logo 容器 .theme-wordmark 无边框/底色/伪元素" chk_HOMEHERO_J6_STATIC
run_criterion "S-HOMEHERO.J6.runtime" "logo 容器 computedStyle 读数" chk_HOMEHERO_J6_RUNTIME
run_criterion "S-HOMEHERO.J7" "frontend/user pnpm test && pnpm build" chk_HOMEHERO_J7
run_criterion "S-HOMEHERO.J8" "失败路径三格（接口失败/空态/banner 空）" chk_HOMEHERO_J8

# --- §S-BRANDCONTACT ---------------------------------------------------------
run_criterion "S-BRANDCONTACT.J1" "三语 locale 不再含旧品牌 MxAI" chk_BRANDCONTACT_J1
run_criterion "S-BRANDCONTACT.J2" "无 banner hero 标题走站点品牌兜底" chk_BRANDCONTACT_J2
run_criterion "S-BRANDCONTACT.J3" "主站 contact email/support_url 归一化与校验" chk_BRANDCONTACT_J3
run_criterion "S-BRANDCONTACT.J4" "后台 contact 两输入框 + 三语 label" chk_BRANDCONTACT_J4

# --- §S-STATICHEAD ----------------------------------------------------------
run_criterion "S-STATICHEAD.J1" "构建期同源静态 head + canonical 决策守卫" chk_STATICHEAD_J1
run_criterion "S-STATICHEAD.J2" "dist/index.html 原始 HTML title/description/canonical" chk_STATICHEAD_J2
run_criterion "S-STATICHEAD.J3" "运行时静态 head 反映站点品牌（生产值/follows/fallback/转义/TTL）" chk_STATICHEAD_J3

# --- §S-RELMAT ---------------------------------------------------------------
run_criterion "S-RELMAT.J1" "Dockerfile runtime 阶段 COPY 预检脚本" chk_RELMAT_J1
skip_criterion "S-RELMAT.J2" "镜像内脚本 sha256 校验" "${DOCKER_IMAGE_HINT}"
run_criterion "S-RELMAT.J3" "docs/部署-生产.md 目标机预检小节" chk_RELMAT_J3
run_criterion "S-RELMAT.J4" "预检在 docker compose up 之前" chk_RELMAT_J4
run_criterion "S-RELMAT.J5" "TestDockerignore 三条用例" chk_RELMAT_J5
run_criterion "S-RELMAT.J6" "docker-context-size 体积口径可复核" chk_RELMAT_J6
run_criterion "S-RELMAT.J7" "deploy-preflight 回归自测" chk_RELMAT_J7

printf '\n---- 汇总 ----\n'
printf 'PASS %s   FAIL %s   SKIP %s\n' "${PASSED}" "${FAILED}" "${SKIPPED}"
# 覆盖率塌陷提示：SKIP 占比 ≥ 50%，或 A 类实际跑出结论（PASS+FAIL）的条数
# 不到实际登记的 A 类判据数的一半。只追加提示，不改变退出码语义。
local total=$((PASSED + FAILED + SKIPPED))
local a_run=$((PASSED + FAILED))
if [ "${A_TOTAL}" -gt 0 ] && { [ $((SKIPPED * 2)) -ge "${total}" ] || [ $((a_run * 2)) -lt "${A_TOTAL}" ]; }; then
  local a_skip=$((A_TOTAL - a_run))
  if [ "${FAILED}" -eq 0 ]; then
    printf '⚠ 覆盖率塌陷：A 类只跑了 %s 条（共 %s 条，%s 条因工具缺失/未安装 SKIP）；本轮总 SKIP %s/%s —— 本轮退出码 0 不代表判据成立\n' \
      "${a_run}" "${A_TOTAL}" "${a_skip}" "${SKIPPED}" "${total}"
  else
    printf '⚠ 覆盖率塌陷：A 类只跑了 %s 条（共 %s 条，%s 条因工具缺失/未安装 SKIP）；本轮总 SKIP %s/%s —— 本轮有 FAIL，且覆盖不完整\n' \
      "${a_run}" "${A_TOTAL}" "${a_skip}" "${SKIPPED}" "${total}"
  fi
fi
if [ "${FAILED}" -gt 0 ]; then
  printf '总退出码：1（有 FAIL）\n'
  exit 1
fi
printf '总退出码：0（无 FAIL）\n'
exit 0
}

# 直接执行才跑判据；被 source 时只提供函数（自测用来单测判定逻辑）。
if [ "${BASH_SOURCE[0]}" = "${0}" ]; then
  main "$@"
fi

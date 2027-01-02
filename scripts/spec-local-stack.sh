#!/usr/bin/env bash
# spec-local-stack.sh -- 一键起/播种/停本地 mxai 实例，供 scripts/spec-check.sh 在真实
# 本地栈上跑「需本地实例」的判据。
#
# 与 scripts/spec-check.sh、scripts/cdp-probe.mjs、scripts/seed-local-stack.mjs 同风格：
# 只做编排，不改判据本体、不改探针判定语义、零新增依赖。
#
# 安全边界：只允许 127.0.0.1，绝不连生产（不部署、不碰 154.81.15.154、不动生产配置/数据）。
# 数据边界：用一次性 SQLite 库（放在一次性运行目录里），down 时连同进程与库一起清掉，
# 不触碰仓库里的开发库/生产库。
#
# 用法：
#   bash scripts/spec-local-stack.sh up       # 建一次性库 + 起后端(-mode all) + 起双前端 vite dev
#   bash scripts/spec-local-stack.sh seed     # 播种（分类/商品/支付渠道/测试用户/超管+TOTP），打印 SPEC_* 环境
#   bash scripts/spec-local-stack.sh status   # 打印栈与播种状态
#   bash scripts/spec-local-stack.sh down     # 停进程 + 清掉一次性库与运行目录
#
# 起完播种后跑判据：
#   eval "$(bash scripts/spec-local-stack.sh seed --print-env-only 2>/dev/null)"   # 或 source
#   source "$(bash scripts/spec-local-stack.sh status --env-file)"                # 打印 env 文件路径
#   bash scripts/spec-check.sh
#
# 环境变量（可选）：
#   SPEC_STACK_DIR   一次性运行目录根（默认 ${HOME}/.cache/mxai-spec-local-stack）
#   SPEC_BACKEND_PORT 后端端口（默认 8080；前端 vite 代理固定指向 localhost:8080，改动需同步 vite.config）
#   SPEC_REDIS_HOST / SPEC_REDIS_PORT 后端与 asynq 队列使用的 Redis 地址/端口（默认 127.0.0.1:6379）
#                     asynq 需 Redis>=5；本机只有 3.0.504 时可指向另一个端口的 Redis>=5 实例（如 6380）
#   SPEC_REDIS_BIN   可选：Redis>=5 的 redis-server 可执行文件；REDIS_PORT 不可达时由本脚本在
#                    REDIS_HOST:REDIS_PORT 拉起一个一次性实例，down 时一并停止（不改全局已装 Redis）
#   DJ_DEFAULT_ADMIN_USERNAME / DJ_DEFAULT_ADMIN_PASSWORD  超管账号（默认 admin / Admin12345!）
#
# 退出码：0 成功；1 失败；2 用法错误。

set -u
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

BACKEND_PORT="${SPEC_BACKEND_PORT:-8080}"
REDIS_HOST="${SPEC_REDIS_HOST:-127.0.0.1}"
REDIS_PORT="${SPEC_REDIS_PORT:-6379}"
REDIS_BIN="${SPEC_REDIS_BIN:-}"
USER_PORT=5173
ADMIN_PORT=5174
RUN_ROOT="${SPEC_STACK_DIR:-${HOME}/.cache/mxai-spec-local-stack}"
RUN_DIR="${RUN_ROOT}/run"
BIN_DIR="${RUN_ROOT}/bin"
ADMIN_USER="${DJ_DEFAULT_ADMIN_USERNAME:-admin}"
ADMIN_PASS="${DJ_DEFAULT_ADMIN_PASSWORD:-Admin12345!}"

if [ -f "${ROOT}/go.mod" ]; then :; else
  echo "必须在仓库根运行（找不到 go.mod）：${ROOT}" >&2; exit 2
fi

# 安全边界：Redis 也只允许本机回环地址，绝不连生产。
case "${REDIS_HOST}" in
  127.0.0.1|localhost|::1) ;;
  *) echo "SPEC_REDIS_HOST 只允许本机回环地址（127.0.0.1/localhost/::1），拒绝 ${REDIS_HOST}" >&2; exit 2;;
esac

is_windows() { case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) return 0;; esac; case "${OSTYPE:-}" in msys*|cygwin*|win*) return 0;; esac; return 1; }

exe_suffix() { if is_windows; then printf '.exe'; fi; }
BIN="${BIN_DIR}/mxai$(exe_suffix)"

# winpath：把 MSYS 路径转成原生程序可读的盘符路径（Git Bash 有 cygpath）。
winpath() { if command -v cygpath >/dev/null 2>&1; then cygpath -m "$1"; else printf '%s' "$1"; fi; }

have() { command -v "$1" >/dev/null 2>&1; }
http_code() { curl -s -m 3 -o /dev/null -w '%{http_code}' "$1" 2>/dev/null; }

# 探测 REDIS_HOST:REDIS_PORT 的 redis_version（不通/缺 python 时输出空）。
redis_version() {
  have python || return 0
  python - "${REDIS_HOST}" "${REDIS_PORT}" <<'PY' 2>/dev/null
import socket, sys
host, port = sys.argv[1], int(sys.argv[2])
try:
    s = socket.create_connection((host, port), timeout=1)
    s.sendall(b"INFO server\r\n")
    data = b""
    while b"redis_version:" not in data and len(data) < 16384:
        chunk = s.recv(4096)
        if not chunk:
            break
        data += chunk
    s.close()
    for line in data.decode("utf-8", "ignore").splitlines():
        if line.startswith("redis_version:"):
            print(line.split(":", 1)[1].strip())
            break
except Exception:
    pass
PY
}

# 等待某个 URL 返回 200（最多 $2 秒）。
wait_http() {
  local url="$1" timeout="${2:-40}" i=0
  while [ "$i" -lt "$timeout" ]; do
    [ "$(http_code "$url")" = "200" ] && return 0
    sleep 1; i=$((i + 1))
  done
  return 1
}

# 监听某端口的进程的 Windows PID（用于 taskkill //T 停整棵进程树）。
port_winpid() {
  local port="$1"
  if have powershell; then
    powershell -NoProfile -Command "(Get-NetTCPConnection -LocalPort ${port} -State Listen -ErrorAction SilentlyContinue | Select-Object -First 1).OwningProcess" 2>/dev/null | tr -d '\r\n'
  fi
}

# 停一组记录的 PID（优先 taskkill 进程树，其次 kill）。
stop_recorded() {
  local file="$1"
  [ -f "${file}" ] || return 0
  local pid
  while read -r pid; do
    [ -n "${pid}" ] || continue
    case "${pid}" in *[!0-9]*) continue;; esac
    if is_windows; then
      taskkill //PID "${pid}" //T //F >/dev/null 2>&1 || kill -9 "${pid}" 2>/dev/null || true
    else
      kill -9 "${pid}" 2>/dev/null || true
    fi
  done < "${file}"
}

gen_secret() {
  if have openssl; then openssl rand -hex 32
  else head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n'; fi
}

ensure_node_modules() {
  local dir="$1"
  if [ -d "${dir}/node_modules" ]; then return 0; fi
  echo "  安装依赖：${dir}（首次较慢）…" >&2
  ( cd "${dir}" && corepack enable >/dev/null 2>&1; pnpm install ) >"${RUN_DIR}/pnpm-install-$(basename "${dir}").log" 2>&1
  local rc=$?
  [ "${rc}" -eq 0 ] || { echo "  pnpm install 失败，见 ${RUN_DIR}/pnpm-install-$(basename "${dir}").log" >&2; return 1; }
}

cmd_up() {
  mkdir -p "${RUN_DIR}" "${BIN_DIR}"
  echo "== 起本地栈：RUN_ROOT=${RUN_ROOT} 后端=127.0.0.1:${BACKEND_PORT} 前端=:${USER_PORT}/:${ADMIN_PORT} Redis=${REDIS_HOST}:${REDIS_PORT} =="

  # 已在跑则幂等返回。
  if [ "$(http_code "http://127.0.0.1:${BACKEND_PORT}/health")" = "200" ] \
     && [ "$(http_code "http://127.0.0.1:${USER_PORT}/")" = "200" ] \
     && [ "$(http_code "http://127.0.0.1:${ADMIN_PORT}/")" = "200" ]; then
    echo "  栈已在运行（幂等返回）。"
    cmd_status
    return 0
  fi

  # 0) Redis：可选由本脚本在另一端口拉起一个一次性 Redis>=5 实例（SPEC_REDIS_BIN）。
  #    只动本脚本拉起的进程，不动全局已装 Redis；端口上已有实例则直接复用。
  local rv; rv="$(redis_version)"
  if [ -n "${REDIS_BIN}" ] && [ -z "${rv}" ]; then
    if [ ! -f "${REDIS_BIN}" ]; then
      echo "  SPEC_REDIS_BIN 不存在：${REDIS_BIN}" >&2; return 1
    fi
    mkdir -p "${RUN_DIR}/redis"
    echo "  起 Redis：${REDIS_BIN} @ ${REDIS_HOST}:${REDIS_PORT}"
    ( cd "${RUN_DIR}/redis" && exec "${REDIS_BIN}" --bind "${REDIS_HOST}" --port "${REDIS_PORT}" --save "" --appendonly no ) >"${RUN_DIR}/redis.log" 2>&1 &
    echo "$!" > "${RUN_DIR}/redis.msyspid"
    local ri=0
    while [ "${ri}" -lt 15 ]; do
      rv="$(redis_version)"
      [ -n "${rv}" ] && break
      sleep 1; ri=$((ri + 1))
    done
    if [ -z "${rv}" ]; then
      echo "  Redis 未就绪；日志尾部：" >&2; tail -10 "${RUN_DIR}/redis.log" >&2; return 1
    fi
    port_winpid "${REDIS_PORT}" > "${RUN_DIR}/redis.winpid"
  fi
  if [ -n "${rv}" ]; then
    echo "  Redis ${REDIS_HOST}:${REDIS_PORT} 版本=${rv}"
    local rmaj="${rv%%.*}"
    case "${rmaj}" in
      ''|*[!0-9]*) ;;
      *) if [ "${rmaj}" -lt 5 ]; then
           echo "  ⚠ Redis 版本 ${rv} < 5：asynq 入队会失败，下单/create-and-pay 类判据将 SKIP（用 SPEC_REDIS_BIN + SPEC_REDIS_PORT 起 Redis≥5）"
         fi;;
    esac
  else
    echo "  ⚠ Redis ${REDIS_HOST}:${REDIS_PORT} 不可达：下单/create-and-pay 类判据会 SKIP"
  fi

  # 1) 构建后端二进制（增量，快）。
  echo "  构建后端：go build ./cmd/server"
  ( cd "${ROOT}" && go build -o "${BIN}" ./cmd/server ) || { echo "  go build 失败" >&2; return 1; }

  # 2) 一次性环境（强随机 secret + 一次性 SQLite 库 + 自定超管账号）。
  rm -rf "${RUN_DIR}/db" "${RUN_DIR}/uploads" "${RUN_DIR}/logs"
  mkdir -p "${RUN_DIR}/db" "${RUN_DIR}/uploads" "${RUN_DIR}/logs"
  local dsn; dsn="$(winpath "${RUN_DIR}")/db/mxai.db"
  cat > "${RUN_DIR}/env.sh" <<EOF
export APP_SECRET_KEY='$(gen_secret)'
export JWT_SECRET='$(gen_secret)'
export USER_JWT_SECRET='$(gen_secret)'
export SERVER_HOST=127.0.0.1
export SERVER_PORT=${BACKEND_PORT}
export SERVER_MODE=debug
export DATABASE_DRIVER=sqlite
export DATABASE_DSN='${dsn}'
export REDIS_ENABLED=true
export REDIS_HOST='${REDIS_HOST}'
export REDIS_PORT=${REDIS_PORT}
export QUEUE_ENABLED=true
export QUEUE_HOST='${REDIS_HOST}'
export QUEUE_PORT=${REDIS_PORT}
export DJ_DEFAULT_ADMIN_USERNAME='${ADMIN_USER}'
export DJ_DEFAULT_ADMIN_PASSWORD='${ADMIN_PASS}'
EOF

  # 3) 起后端（-mode all：HTTP + worker；Redis ${REDIS_HOST}:${REDIS_PORT} 需在跑且 >=5）。
  echo "  起后端 -mode all …"
  ( cd "${RUN_DIR}" && . ./env.sh && exec "${BIN}" -mode all ) >"${RUN_DIR}/server.log" 2>&1 &
  echo "$!" > "${RUN_DIR}/server.msyspid"
  if ! wait_http "http://127.0.0.1:${BACKEND_PORT}/health" 45; then
    echo "  后端未就绪；日志尾部：" >&2; tail -20 "${RUN_DIR}/server.log" >&2; return 1
  fi
  port_winpid "${BACKEND_PORT}" > "${RUN_DIR}/server.winpid"

  # 4) 前端 vite dev（:5173 / :5174）。
  ensure_node_modules "${ROOT}/frontend/user" || return 1
  ensure_node_modules "${ROOT}/frontend/admin" || return 1
  echo "  起前端 user vite dev :${USER_PORT} …"
  ( cd "${ROOT}/frontend/user" && exec pnpm run dev ) >"${RUN_DIR}/user-vite.log" 2>&1 &
  echo "$!" > "${RUN_DIR}/user-vite.msyspid"
  echo "  起前端 admin vite dev :${ADMIN_PORT} …"
  ( cd "${ROOT}/frontend/admin" && exec pnpm run dev ) >"${RUN_DIR}/admin-vite.log" 2>&1 &
  echo "$!" > "${RUN_DIR}/admin-vite.msyspid"

  if ! wait_http "http://127.0.0.1:${USER_PORT}/" 60; then echo "  user 前端未就绪；日志：" >&2; tail -20 "${RUN_DIR}/user-vite.log" >&2; return 1; fi
  if ! wait_http "http://127.0.0.1:${ADMIN_PORT}/" 60; then echo "  admin 前端未就绪；日志：" >&2; tail -20 "${RUN_DIR}/admin-vite.log" >&2; return 1; fi
  port_winpid "${USER_PORT}" > "${RUN_DIR}/user-vite.winpid"
  port_winpid "${ADMIN_PORT}" > "${RUN_DIR}/admin-vite.winpid"

  echo "  就绪。下一步：bash scripts/spec-local-stack.sh seed"
  cmd_status
}

cmd_seed() {
  local print_env_only=0
  [ "${1:-}" = "--print-env-only" ] && print_env_only=1
  if [ "$(http_code "http://127.0.0.1:${BACKEND_PORT}/health")" != "200" ]; then
    echo "后端未就绪，请先 up（127.0.0.1:${BACKEND_PORT}/health != 200）" >&2; return 1
  fi
  local state; state="$(winpath "${RUN_DIR}/seed-state.json")"
  local base="http://127.0.0.1:${BACKEND_PORT}"
  if [ "${print_env_only}" -eq 0 ]; then
    echo "== 播种 =="
    ( cd "${ROOT}" && node scripts/seed-local-stack.mjs --base "${base}" --state-file "${state}" ) || { echo "播种失败" >&2; return 1; }
  fi
  local token=""
  if [ -f "${RUN_DIR}/seed-state.json" ] && have python; then
    token="$(python -c "import json;print(json.load(open(r'${state}')).get('admin_token',''))" 2>/dev/null)"
  fi
  # 测试用户 token（§S-STOREFRONT J3.5 会员结算用；播种时一次性取，避免判据运行时反复登录触发限流）。
  local utoken="" uemail="" upass="" auto_pid="" auto_slug="" auto_sku="" order_expire=""
  if [ -f "${RUN_DIR}/seed-state.json" ] && have python; then
    utoken="$(python -c "import json;print(json.load(open(r'${state}')).get('test_user_token',''))" 2>/dev/null)"
    uemail="$(python -c "import json;print(json.load(open(r'${state}')).get('test_user_email',''))" 2>/dev/null)"
    upass="$(python -c "import json;print(json.load(open(r'${state}')).get('test_user_password',''))" 2>/dev/null)"
    auto_pid="$(python -c "import json;print(json.load(open(r'${state}')).get('auto_product_id',''))" 2>/dev/null)"
    auto_slug="$(python -c "import json;print(json.load(open(r'${state}')).get('auto_product_slug',''))" 2>/dev/null)"
    auto_sku="$(python -c "import json;print(json.load(open(r'${state}')).get('auto_sku_id',''))" 2>/dev/null)"
    order_expire="$(python -c "import json;print(json.load(open(r'${state}')).get('order_payment_expire_minutes',''))" 2>/dev/null)"
  fi
  local dbpath; dbpath="$(winpath "${RUN_DIR}")/db/mxai.db"
  cat > "${RUN_DIR}/spec-env.sh" <<EOF
export SPEC_BACKEND='${base}'
export SPEC_USER='http://127.0.0.1:${USER_PORT}'
export SPEC_ADMIN='http://127.0.0.1:${ADMIN_PORT}'
export SPEC_ADMIN_TOKEN='${token}'
export SPEC_ADMIN_USER='${ADMIN_USER}'
export SPEC_ADMIN_PASS='${ADMIN_PASS}'
export SPEC_USER_TOKEN='${utoken}'
export SPEC_USER_EMAIL='${uemail}'
export SPEC_USER_PASSWORD='${upass}'
export SPEC_DB_PATH='${dbpath}'
export SPEC_AUTO_PRODUCT_ID='${auto_pid}'
export SPEC_AUTO_PRODUCT_SLUG='${auto_slug}'
export SPEC_AUTO_SKU_ID='${auto_sku}'
export SPEC_ORDER_EXPIRE_MINUTES='${order_expire}'
EOF
  if [ "${print_env_only}" -eq 1 ]; then
    cat "${RUN_DIR}/spec-env.sh"
  else
    echo "  已写环境文件：${RUN_DIR}/spec-env.sh"
    cmd_warm
    echo "  运行判据：source \"${RUN_DIR}/spec-env.sh\" && bash scripts/spec-check.sh"
  fi
}

# 预热前端 vite dev：首次访问惰性路由会冷编译，CDP 探针在 8s settle 内偶尔拿不到 title，
# 造成 §S-LEGAL J2 的 title 假 FAIL / §S-HOMEHERO 筛选 chip 假 SKIP。这里在测量前把
# storefront 关键路由与 admin 各访问一次，让 vite 预编译各自 chunk（不改任何判据）。
cmd_warm() {
  if ! have node; then echo "  跳过预热（node 缺失）"; return 0; fi
  local probe="${ROOT}/scripts/cdp-probe.mjs"
  [ -f "${probe}" ] || { echo "  跳过预热（缺 cdp-probe.mjs）"; return 0; }
  echo "  预热前端路由（vite 冷编译）…"
  local u
  for u in "/" "/about" "/terms" "/privacy" "/notice" "/blog"; do
    node "${probe}" --url "http://127.0.0.1:${USER_PORT}${u}" --settle-ms 3500 --snapshot >/dev/null 2>&1 || true
  done
  node "${probe}" --url "http://127.0.0.1:${ADMIN_PORT}/" --settle-ms 3500 --snapshot >/dev/null 2>&1 || true
}

cmd_status() {
  if [ "${1:-}" = "--env-file" ]; then echo "${RUN_DIR}/spec-env.sh"; return 0; fi
  echo "-- 状态 --"
  echo "  运行目录: ${RUN_DIR}"
  printf '  backend 127.0.0.1:%s -> %s\n' "${BACKEND_PORT}" "$(http_code "http://127.0.0.1:${BACKEND_PORT}/health")"
  printf '  user    :%s -> %s\n' "${USER_PORT}" "$(http_code "http://127.0.0.1:${USER_PORT}/")"
  printf '  admin   :%s -> %s\n' "${ADMIN_PORT}" "$(http_code "http://127.0.0.1:${ADMIN_PORT}/")"
  local rv; rv="$(redis_version)"
  if [ -n "${rv}" ]; then
    printf '  redis   :%s:%s -> %s\n' "${REDIS_HOST}" "${REDIS_PORT}" "${rv}"
  else
    printf '  redis   :%s:%s -> 不可达（asynq 需 Redis>=5；下单/create-and-pay 类判据会 SKIP）\n' "${REDIS_HOST}" "${REDIS_PORT}"
  fi
  if have curl && [ "$(http_code "http://127.0.0.1:${BACKEND_PORT}/api/v1/public/products?page=1&page_size=1")" = "200" ]; then
    local total cats
    total="$(curl -s -m 5 "http://127.0.0.1:${BACKEND_PORT}/api/v1/public/products?page=1&page_size=1" | python -c "import sys,json;print((json.load(sys.stdin).get('pagination') or {}).get('total','?'))" 2>/dev/null)"
    cats="$(curl -s -m 5 "http://127.0.0.1:${BACKEND_PORT}/api/v1/public/categories" | python -c "import sys,json;print(len(json.load(sys.stdin).get('data') or []))" 2>/dev/null)"
    echo "  种子读数: public products total=${total:-?}，public categories=${cats:-?}"
  fi
  [ -f "${RUN_DIR}/seed-state.json" ] && echo "  seed state: 已存在（含超管 TOTP secret）" || echo "  seed state: 未播种"
  [ -f "${RUN_DIR}/spec-env.sh" ] && echo "  spec env  : ${RUN_DIR}/spec-env.sh"
  return 0
}

cmd_down() {
  echo "== 停本地栈并清理一次性数据 =="
  local f
  for f in redis server user-vite admin-vite; do
    stop_recorded "${RUN_DIR}/${f}.winpid"
    stop_recorded "${RUN_DIR}/${f}.msyspid"
  done
  # 兜底：按端口再停一次（仅本脚本拥有的 8080/5173/5174）。
  local p wp
  for p in "${BACKEND_PORT}" "${USER_PORT}" "${ADMIN_PORT}"; do
    wp="$(port_winpid "${p}")"
    [ -n "${wp}" ] && is_windows && taskkill //PID "${wp}" //T //F >/dev/null 2>&1 || true
  done
  sleep 1
  rm -rf "${RUN_ROOT}"
  echo "  已停进程并删除 ${RUN_ROOT}"
}

main() {
  local sub="${1:-}"
  shift || true
  case "${sub}" in
    up) cmd_up "$@";;
    seed) cmd_seed "$@";;
    status) cmd_status "$@";;
    down) cmd_down "$@";;
    ""|-h|--help)
      sed -n '2,40p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
      [ -n "${sub}" ] && exit 0
      exit 2;;
    *) echo "unknown subcommand: ${sub}" >&2; sed -n '2,40p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//' >&2; exit 2;;
  esac
}

main "$@"

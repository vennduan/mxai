#!/usr/bin/env bash
#
# mxai 部署预检（item 909）。上线前在「准备部署的那台机器 / 那份 config.yml」上跑一遍，
# 只读、不启动服务、不依赖 docker，用来在动生产之前把「配置面」的阻断项挑出来。
#
# 检查项（每条给出 PASS / WARN / FAIL / SKIP，最后汇总）：
#   1. 运行时必填项：server.mode、三个运行时密钥（长度/重复/默认值）、数据库 driver+dsn
#   2. DB 连接池默认值：按 driver 校正后的「真正生效值」是否符合代码口径
#      - sqlite：固定 1/1（config.yml 里写别的会被忽略，写错只 WARN）
#      - postgres：<=1 视为未配置，自动取 25/10；须满足 idle < open
#   3. upload 白名单：allowed_types / allowed_extensions **显式置空**即 fail-closed 生效，
#      上传会被全部拒绝 —— 这是上线后立刻可见的功能中断，判 FAIL
#   4. config.yml 键与新代码对齐：顶层键必须在 config.go 的 Config 结构体里存在；
#      新代码依赖的键（database.pool.* / queue.queues.* / upload.*）缺失要提示
#   5. 目标镜像 tag 存在性：走 registry HTTP API（ghcr 优先），不经 docker；
#      无凭据/离线时判 SKIP（不阻断），并在输出里写明「未验证」
#
# 退出码：
#   0  通过（允许有 WARN / SKIP —— 它们不阻断，但会打印出来）
#   1  阻断（至少一项 FAIL）
#   2  用法错误 / 读不到或解析不了 config.yml
#
# 用法：
#   scripts/deploy-preflight.sh --config ./config.yml
#   scripts/deploy-preflight.sh --config ./config.yml --image ghcr.io/vennduan/mxai:6f527fd
#   scripts/deploy-preflight.sh --config ./config.yml --image ... --env-file ./.env --offline
#
# 依赖：bash、awk、grep、sed；镜像检查额外用 curl（缺失则该步 SKIP）。

set -uo pipefail

VERSION="0.1.0"

CONFIG=""
IMAGE=""
ENV_FILE=""
OFFLINE=0
STRICT=0

usage() {
  sed -n '2,40p' "$0" | sed -e 's/^# \{0,1\}//'
  exit 2
}

# ---- 参数解析 --------------------------------------------------------------
while [ $# -gt 0 ]; do
  case "$1" in
    --config) CONFIG="${2:-}"; shift 2 ;;
    --config=*) CONFIG="${1#*=}"; shift ;;
    --image) IMAGE="${2:-}"; shift 2 ;;
    --image=*) IMAGE="${1#*=}"; shift ;;
    --env-file) ENV_FILE="${2:-}"; shift 2 ;;
    --env-file=*) ENV_FILE="${1#*=}"; shift ;;
    --offline) OFFLINE=1; shift ;;
    --strict) STRICT=1; shift ;;
    -h|--help) usage ;;
    *) echo "未知参数: $1" >&2; echo "用 --help 看用法" >&2; exit 2 ;;
  esac
done

[ -n "$CONFIG" ] || { echo "缺少 --config <path>" >&2; exit 2; }
[ -f "$CONFIG" ] || { echo "读不到 config.yml: $CONFIG" >&2; exit 2; }

if [ -n "$ENV_FILE" ]; then
  [ -f "$ENV_FILE" ] || { echo "读不到 env 文件: $ENV_FILE" >&2; exit 2; }
  set -a
  # shellcheck disable=SC1090
  . "$ENV_FILE"
  set +a
fi

# ---- 结果记账 --------------------------------------------------------------
PASS_N=0; WARN_N=0; FAIL_N=0; SKIP_N=0
pass() { PASS_N=$((PASS_N+1)); printf '  [PASS] %s\n' "$*"; }
warn() { WARN_N=$((WARN_N+1)); printf '  [WARN] %s\n' "$*"; }
skip() { SKIP_N=$((SKIP_N+1)); printf '  [SKIP] %s\n' "$*"; }
fail() { FAIL_N=$((FAIL_N+1)); printf '  [FAIL] %s\n' "$*"; }
section() { printf '\n== %s ==\n' "$*"; }

# ---- 极简 YAML 读取（只够读本仓 config.yml 的两层结构 + 列表）-------------
# 所有函数：yaml_query <file> <dotted.path>
#   输出三行：PRESENT=<0|1>、VAL=<标量值（无则空）>、以及若为列表则每行 ITEM=<项>
# 说明：先剔除行尾注释（` ` + `#` 之后的内容），只认「键: 值」与「- 项」两种行；
# 不处理多行字符串 / 锚点 / flow 映射 —— 本仓 config.yml 用不到，用到时本脚本会读错，
# 那种情况请在 config.yml 里用标准块结构。
# 行尾 \r（CRLF 版 config.yml）一律先去掉：数字键（连接池上限等）带上 \r 会被
# 「非整数」判据误判成 FAIL —— 那是假阻断。
yaml_query() {
  local file="$1" want="$2"
  # tr 放在 awk 之前：一处覆盖所有取值（yaml_scalar）与取列表（yaml_list）路径。
  tr -d '\r' < "$file" | sed -E 's/[[:space:]]+#.*$//' | awk -v want="$want" '
    BEGIN { n=0; present=0; val=""; inlist=0; parentind=-1 }
    function trim(s){ gsub(/^[ \t]+/,"",s); gsub(/[ \t]+$/,"",s); return s }
    {
      line=$0
      if (line ~ /^[ \t]*$/) next
      match(line, /^[ \t]*/); ind=RLENGTH
      content=substr(line, ind+1)

      if (inlist && ind <= parentind && content !~ /^-/) { inlist=0 }
      if (inlist && content ~ /^-/) { print "ITEM=" trim(substr(content,2)); next }

      colon=index(content, ":")
      if (colon > 0 && content !~ /^-/ && substr(content,1,colon-1) ~ /^[A-Za-z0-9_.-]+$/) {
        key=substr(content,1,colon-1)
        v=trim(substr(content,colon+1))
        # 弹出比当前缩进更深或同级的栈
        while (n>0 && stack_ind[n] >= ind) n--
        p=""
        for (i=1;i<=n;i++) p=p (p==""?"":".") stack_key[i]
        p=p (p==""?"":".") key
        if (p==want) {
          present=1; val=v
          if (v=="") { inlist=1; parentind=ind }
          next
        }
        n++; stack_ind[n]=ind; stack_key[n]=key
      }
    }
    END {
      print "PRESENT=" present
      print "VAL=" val
    }
  '
}

yaml_scalar() { yaml_query "$1" "$2" | sed -n 's/^VAL=//p'; }
yaml_present() { [ "$(yaml_query "$1" "$2" | sed -n 's/^PRESENT=//p')" = "1" ]; }
yaml_list() { yaml_query "$1" "$2" | sed -n 's/^ITEM=//p'; }

# ---- 环境变量取值：env 优先（viper env > config.yml），其次配置 -------------
cfg_or_env() { # $1=config路径 $2=env名
  local v
  v="$(printenv "$2" 2>/dev/null || true)"
  if [ -n "$v" ]; then printf '%s' "$v"; else yaml_scalar "$CONFIG" "$1"; fi
}

# 密钥取值：env 优先（无前缀名 → MXAI_ 前缀名回落），其次 config.yml
# 只给三把运行时密钥用 —— 其它键（server.mode / database.* 等）保持 cfg_or_env 原语义，
# 不加前缀回落，避免改动无关行为。
# 结果写进全局 secret_val / secret_src（不用命令替换：子 shell 拿不到全局变量）。
secret_val=""
secret_src=""
secret_or_env() { # $1=config.yml 键路径 $2=env 名（无前缀）
  local v
  v="$(printenv "$2" 2>/dev/null || true)"
  if [ -n "$v" ]; then secret_val="$v"; secret_src="$2"; return; fi
  v="$(printenv "MXAI_$2" 2>/dev/null || true)"
  if [ -n "$v" ]; then secret_val="$v"; secret_src="MXAI_$2"; return; fi
  secret_val="$(yaml_scalar "$CONFIG" "$1")"
  if [ -n "$secret_val" ]; then secret_src="config.yml"; else secret_src="<未设置>"; fi
}

is_weak_secret() { # 与 cmd/server/main.go isWeakSecret 同口径
  local s="$1"
  [ "${#s}" -lt 32 ] && return 0
  local low; low="$(printf '%s' "$s" | tr '[:upper:]' '[:lower:]')"
  case "$low" in
    *change-me*|*change-in-production*|*your-secret-key*) return 0 ;;
  esac
  return 1
}

printf 'mxai deploy preflight v%s\n' "$VERSION"
printf 'config: %s\n' "$CONFIG"
printf 'image : %s\n' "${IMAGE:-<未提供，跳过镜像检查>}"

# ==========================================================================
section "1. 运行时必填项"
# ==========================================================================
mode="$(cfg_or_env 'server.mode' 'SERVER_MODE')"
case "$mode" in
  release) pass "server.mode=release" ;;
  debug)   fail "server.mode=debug —— 生产必须是 release（debug 下默认管理员不拦截、GORM 打印带参 SQL）" ;;
  "")      fail "server.mode 未配置（config 与 SERVER_MODE 都为空）" ;;
  *)       fail "server.mode=$mode 非法，只接受 debug / release" ;;
esac

secret_or_env 'app.secret_key' 'APP_SECRET_KEY'
app_secret="$secret_val"; app_secret_src="$secret_src"
secret_or_env 'jwt.secret' 'JWT_SECRET'
jwt_secret="$secret_val"; jwt_secret_src="$secret_src"
secret_or_env 'user_jwt.secret' 'USER_JWT_SECRET'
ujwt_secret="$secret_val"; ujwt_secret_src="$secret_src"

check_secret() { # $1=名称 $2=值 $3=来源
  local name="$1" val="$2" src="$3"
  if [ -z "$val" ]; then fail "$name 为空"; return; fi
  if is_weak_secret "$val"; then fail "$name 过弱（<32 字符，或仍是 change-me / change-in-production / your-secret-key 之类的默认值）"; return; fi
  pass "$name 长度与默认值校验通过（取值来源：$src）"
}
check_secret "app.secret_key / APP_SECRET_KEY / MXAI_APP_SECRET_KEY" "$app_secret" "$app_secret_src"
check_secret "jwt.secret / JWT_SECRET / MXAI_JWT_SECRET" "$jwt_secret" "$jwt_secret_src"
check_secret "user_jwt.secret / USER_JWT_SECRET / MXAI_USER_JWT_SECRET" "$ujwt_secret" "$ujwt_secret_src"
# 三者互不相同（main.go 启动时会拦，这里提前挑出来）
if [ -n "$app_secret" ] && [ -n "$jwt_secret" ] && [ -n "$ujwt_secret" ]; then
  if [ "$app_secret" = "$jwt_secret" ] || [ "$app_secret" = "$ujwt_secret" ] || [ "$jwt_secret" = "$ujwt_secret" ]; then
    fail "三个运行时密钥存在重复值（app / jwt / user_jwt 必须互不相同）"
  else
    pass "三个运行时密钥互不相同"
  fi
fi

driver="$(cfg_or_env 'database.driver' 'DATABASE_DRIVER')"
dsn="$(cfg_or_env 'database.dsn' 'DATABASE_DSN')"
case "$driver" in
  ""|sqlite)
    [ -n "$dsn" ] && pass "database.driver=sqlite, dsn=$dsn" || fail "database.driver=sqlite 但 dsn 为空" ;;
  postgres|postgresql)
    [ -n "$dsn" ] && pass "database.driver=postgres" || fail "database.driver=postgres 但 dsn 为空（DATABASE_DSN）" ;;
  *) fail "database.driver=$driver 不支持（sqlite / postgres）" ;;
esac

admin_path="$(cfg_or_env 'web.admin_path' 'WEB_ADMIN_PATH')"
if [ "$mode" = "release" ] && { [ -z "$admin_path" ] || [ "$admin_path" = "/admin" ]; }; then
  warn "web.admin_path 为空或仍是默认 /admin —— 建议改成不易猜的路径以降低扫描面（不阻断）"
fi

# ==========================================================================
section "2. DB 连接池生效值"
# ==========================================================================
raw_open="$(cfg_or_env 'database.pool.max_open_conns' 'DATABASE_POOL_MAX_OPEN_CONNS')"
raw_idle="$(cfg_or_env 'database.pool.max_idle_conns' 'DATABASE_POOL_MAX_IDLE_CONNS')"
raw_open="${raw_open:-0}"; raw_idle="${raw_idle:-0}"
case "$raw_open" in ''|*[!0-9]*) fail "database.pool.max_open_conns 非整数: $raw_open"; raw_open=0 ;; esac
case "$raw_idle" in ''|*[!0-9]*) fail "database.pool.max_idle_conns 非整数: $raw_idle"; raw_idle=0 ;; esac

# 复刻 internal/config.ResolvePoolConfig 的口径（这是「检查」，不是业务实现：
# 判据以 config.go 的常量与注释为准，本脚本只按同一规则算预期值）
case "$driver" in
  ""|sqlite)
    if [ "$raw_open" -ne 1 ] || [ "$raw_idle" -ne 1 ]; then
      warn "driver=sqlite 时连接池被代码固定为 1/1，config 里的 ${raw_open}/${raw_idle} 不生效（写了别的也不会出错，但别以为它能调大）"
    fi
    pass "sqlite 生效值 max_open=1 / max_idle=1（单写库 + 事务内取连接自锁约束）"
    ;;
  postgres|postgresql)
    eff_open="$raw_open"; eff_idle="$raw_idle"
    [ "$eff_open" -le 1 ] && eff_open=25
    [ "$eff_idle" -le 1 ] && eff_idle=10
    limit=$((eff_open-1)); [ "$limit" -lt 0 ] && limit=0
    if [ "$eff_idle" -gt "$limit" ]; then
      warn "postgres 下 config 的 max_idle_conns=${raw_idle} >= max_open_conns=${raw_open}，代码会收敛为 ${limit}（idle 必须小于 open）"
      eff_idle=$limit
    fi
    if [ "$raw_open" -le 1 ] || [ "$raw_idle" -le 1 ]; then
      warn "postgres 下 config 的 ${raw_open}/${raw_idle} 视为「未显式配置」，生效值被抬到 ${eff_open}/${eff_idle}（无需手动调大）"
    fi
    if [ "$eff_open" -lt 2 ]; then
      fail "postgres 生效 max_open_conns=${eff_open} <=1 —— 队列 worker 并发默认 10，1 条连接会自锁"
    elif [ "$eff_idle" -ge "$eff_open" ]; then
      fail "postgres 生效 max_idle_conns=${eff_idle} 未小于 max_open_conns=${eff_open}"
    else
      pass "postgres 生效值 max_open=${eff_open} / max_idle=${eff_idle}（idle < open）"
    fi
    ;;
esac

# ==========================================================================
section "3. upload 白名单（fail-closed 生效条件）"
# ==========================================================================
# 判定口径来自 internal/modules/upload/application/service.go：
#   allowed_extensions / allowed_types 归一化后为空 ⇒ 直接拒绝（fail-closed），
#   所有上传都会失败并记 upload_whitelist_missing。所以「显式置空」是上线前必须挑出来的阻断项。
check_whitelist() { # $1=config路径 $2=列表名
  local key="$1" name="$2"
  if ! yaml_present "$CONFIG" "$key"; then
    warn "$name 未在 config.yml 出现 —— 将回落到代码内置默认（非空），上传正常；但建议显式写上，避免默认值变更时无感"
    return
  fi
  local val items n
  val="$(yaml_scalar "$CONFIG" "$key")"
  if [ "$val" = "[]" ]; then
    fail "$name 显式置空（[]）—— #107 fail-closed 生效，上线后所有上传都会被拒绝"
    return
  fi
  items="$(yaml_list "$CONFIG" "$key")"
  n="$(printf '%s' "$items" | grep -c . )"
  if [ "$n" -eq 0 ]; then
    fail "$name 为空列表—— fail-closed 生效，上线后所有上传都会被拒绝"
  else
    pass "$name 非空（${n} 项）"
  fi
}
check_whitelist 'upload.allowed_types' 'upload.allowed_types'
check_whitelist 'upload.allowed_extensions' 'upload.allowed_extensions'

max_size="$(cfg_or_env 'upload.max_size' 'UPLOAD_MAX_SIZE')"
case "$max_size" in
  ''|*[!0-9]*) [ -n "$max_size" ] && warn "upload.max_size 非整数: $max_size" ;;
  *) [ "$max_size" -gt 0 ] && pass "upload.max_size=$max_size" || fail "upload.max_size 必须 > 0" ;;
esac

# ==========================================================================
section "4. config.yml 键与新代码对齐"
# ==========================================================================
# repo 根 = 本脚本上一级；找不到 config.go 就 SKIP（脚本可能被单独拷走）
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." 2>/dev/null && pwd || true)"
CONFIG_GO=""
if [ -n "$REPO_ROOT" ] && [ -f "$REPO_ROOT/internal/config/config.go" ]; then
  CONFIG_GO="$REPO_ROOT/internal/config/config.go"
fi

if [ -z "$CONFIG_GO" ]; then
  skip "找不到 internal/config/config.go，跳过键对齐检查（脚本被单独拷走时会这样）"
else
  # 顶层键：config.yml 里「无缩进且以冒号结尾」的键，逐个核对是否存在 mapstructure:"<key>"
  top_keys="$(sed -E 's/[[:space:]]+#.*$//' "$CONFIG" | grep -E '^[A-Za-z0-9_.-]+:' | sed -E 's/:.*$//' | sort -u)"
  unknown=""
  while IFS= read -r k; do
    [ -z "$k" ] && continue
    if ! grep -q "mapstructure:\"$k\"" "$CONFIG_GO"; then
      unknown="$unknown $k"
    fi
  done <<< "$top_keys"
  if [ -n "$unknown" ]; then
    warn "config.yml 里有不认识的顶层键（代码 Config 结构体无对应 mapstructure）:$unknown —— 可能是拼写错误或旧键，代码会忽略它"
  else
    pass "config.yml 顶层键都能在 config.go 找到对应字段"
  fi

  # 新代码依赖、但漏了会静默走默认/或直接拒服务的关键键
  for k in 'database.pool.max_open_conns' 'database.pool.max_idle_conns' 'queue.queues' 'upload.allowed_types' 'upload.allowed_extensions'; do
    if yaml_present "$CONFIG" "$k"; then
      pass "关键键存在: $k"
    else
      warn "关键键缺省: $k（会走代码默认值；多数情况下可用，但显式写出来更稳）"
    fi
  done

  # queue 两档都要能被声明；旧配置只写 default 时新代码会自动补 critical，这里给个提示
  if yaml_present "$CONFIG" 'queue.queues'; then
    if yaml_present "$CONFIG" 'queue.queues.critical'; then
      pass "queue.queues 已显式声明 critical"
    else
      warn "queue.queues 里没有 critical —— 新代码会自动补一个 critical 权重（default*2），关键任务仍可插队；显式写上更清楚"
    fi
  fi
fi

# ==========================================================================
section "5. 目标镜像 tag 存在性"
# ==========================================================================
# 不依赖 docker：走 registry HTTP API。ghcr 需要 token（私有包）；
# 无 token / 离线 / 无 curl 时判 SKIP 并写明「未验证」，不阻断。
check_image() {
  local ref="$1"
  local reg rest repo tag
  if [[ "$ref" == *"@"* ]]; then
    skip "镜像是 digest 引用（$ref），存在性由 digest 唯一确定，本脚本不重复校验"
    return
  fi
  reg="${ref%%/*}"
  rest="${ref#*/}"
  if [ "$reg" = "$rest" ]; then # 无 registry 前缀，默认 docker.io
    reg="registry-1.docker.io"; repo="library/${ref%%:*}"; tag="${ref##*:}"
  else
    repo="${rest%%:*}"; tag="${rest##*:}"
  fi
  if [ -z "$tag" ] || [ "$tag" = "$repo" ]; then tag="latest"; fi

  if [ "$OFFLINE" -eq 1 ]; then skip "离线模式，未验证镜像 $ref"; return; fi
  if ! command -v curl >/dev/null 2>&1; then skip "没有 curl，未验证镜像 $ref"; return; fi

  local token="" tok_url host
  case "$reg" in
    ghcr.io)
      host="ghcr.io"
      # 凭据优先级：GHCR_TOKEN > GITHUB_TOKEN > gh auth token
      local cred="${GHCR_TOKEN:-${GITHUB_TOKEN:-}}"
      if [ -z "$cred" ] && command -v gh >/dev/null 2>&1; then
        cred="$(gh auth token 2>/dev/null || true)"
      fi
      if [ -z "$cred" ]; then
        skip "没有 ghcr 凭据（GHCR_TOKEN / GITHUB_TOKEN / gh auth），未验证 $ref"
        return
      fi
      tok_url="https://ghcr.io/token?scope=repository:${repo}:pull&service=ghcr.io"
      token="$(curl -fsS -m 20 -u "x:${cred}" "$tok_url" 2>/dev/null | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')"
      ;;
    registry-1.docker.io|docker.io)
      host="registry-1.docker.io"
      if [ "$repo" = "${repo#library/}" ]; then :; fi
      tok_url="https://auth.docker.io/token?service=registry.docker.io&scope=repository:${repo}:pull"
      token="$(curl -fsS -m 20 "$tok_url" 2>/dev/null | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')"
      ;;
    *)
      skip "未内置 $reg 的鉴权流程，未验证 $ref"
      return
      ;;
  esac

  if [ -z "$token" ]; then
    skip "拿不到 $reg 的匿名/凭据 token，未验证 $ref"
    return
  fi

  local code
  code="$(curl -s -o /dev/null -m 20 -w '%{http_code}' \
    -H "Authorization: Bearer $token" \
    -H 'Accept: application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json, application/vnd.oci.image.manifest.v1+json' \
    "https://${host}/v2/${repo}/manifests/${tag}" 2>/dev/null || true)"
  case "$code" in
    200) pass "镜像 tag 存在: $ref（registry 返回 200）" ;;
    401|403) skip "registry 拒绝访问（HTTP $code），未验证 $ref（可能需要更高权限 token）" ;;
    404) fail "镜像 tag 不存在: $ref（registry 返回 404）—— 目标机 pull 会直接失败" ;;
    000|"") skip "连不上 registry，未验证 $ref" ;;
    *) skip "registry 返回 HTTP $code，未验证 $ref" ;;
  esac
}
if [ -n "$IMAGE" ]; then
  check_image "$IMAGE"
else
  skip "未提供 --image，跳过镜像 tag 检查（建议上线前用 --image 指定目标 tag 再跑一次）"
fi

# ==========================================================================
printf '\n== 汇总 ==\n'
printf 'PASS=%d WARN=%d SKIP=%d FAIL=%d\n' "$PASS_N" "$WARN_N" "$SKIP_N" "$FAIL_N"

if [ "$FAIL_N" -gt 0 ]; then
  printf '结果: 阻断（存在 %d 项 FAIL，先修再上线）\n' "$FAIL_N"
  exit 1
fi
if [ "$STRICT" -eq 1 ] && [ "$WARN_N" -gt 0 ]; then
  printf '结果: 阻断（--strict 下 %d 项 WARN 视为失败）\n' "$WARN_N"
  exit 1
fi
printf '结果: 通过（WARN=%d 不阻断；SKIP=%d 表示「未验证」，请按报告里列出的项人工补验）\n' "$WARN_N" "$SKIP_N"
exit 0

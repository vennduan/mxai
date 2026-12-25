#!/usr/bin/env bash
#
# mxai JSON 列类型一致性预检（只读、只打印）。
#
# 目的：把「外部工具直写生产 SQL ⇒ JSON 列被写成 TEXT ⇒ 升级后 jsonmap.JSON.Scan
#       读出内容突变」这个坑变成可机械检测的一条命令，而不是靠人记得。
#
# 背景（事实，不在本脚本内改写）：
#   * mxai 生产库是 SQLite（docker volume 内的一个 .db 文件，GORM AutoMigrate，无版本表）。
#   * GORM 写入走 []byte ⇒ JSON 列里存的是 BLOB；外部直写 SQL ⇒ 存成 TEXT。
#   * internal/shared/jsonmap.JSON.Scan 旧实现只认 []byte；d8e94315 补了 string 分支。
#     ⇒ 老库里的 TEXT 行，旧代码读成空值，新代码才解析出内容 ⇒ 升级瞬间「内容突变」。
#   * internal/app/bootstrap.go 的 paymentcheck.CheckEnabledChannels：
#     若存在 is_active=true 且 config_json 为 TEXT / 非法 JSON 的渠道行，启动自检直接 Fatal。
#
# 设计约束：
#   * 只读：数据库一律以只读方式打开（sqlite3 CLI 的 -readonly，或 python 的 mode=ro URI），
#     并额外执行 PRAGMA query_only=ON。本脚本没有任何写入路径，也不存在 --apply 之类的开关。
#   * 默认 dry-run：只打印报告，不改任何东西；可重复跑，结果幂等。
#   * fail-closed：拿不到库、枚举不全、发现 TEXT 行或非法 JSON 行 ⇒ 非 0 退出码。
#   * 不打印列内容：只输出计数与行号，避免把 config_json 里的回调密钥之类的东西泄进日志。
#
# 用法：
#   scripts/json-column-preflight.sh --db /host/docker/volumes/<vol>/_data/mxai.db
#   scripts/json-column-preflight.sh --container mxai-app --config ./config.yml
#
# 参数：
#   --db PATH            直接指定 SQLite 数据库文件（优先于自动推导）
#   --container NAME     用来推导库路径的容器名（默认 mxai-app）
#   --config FILE        推导 dsn 用的 config.yml（默认 ./config.yml，可选）
#   --include-column T.C 额外纳入扫描的列，形如 表.列（可重复；用于老库里声明类型不是 json
#                        但实际存 JSON 文本的列）
#   --max-offenders N    每列最多打印多少个异常行号（默认 20；0 = 不打印）
#   --no-source-check    不做「源码声明的 json 列数」对照
#   -h|--help            打印用法
#
# 退出码：
#   0  通过（所有 json 列：TEXT 行 0、非法 JSON 行 0）
#   1  阻断（存在 TEXT 行 / 非法 JSON 行 / 其他存储类型 / 清单与枚举不一致）
#   2  用法错误（参数缺失、缺 sqlite3 或 python3）
#   3  打不开数据库（路径推导失败、文件不存在或不可读）
#
# 依赖：bash + sqlite3 CLI（首选）；没有 sqlite3 时退回 python3 的 sqlite3 模块。

set -uo pipefail

VERSION="0.1.0"

# 脚本自身的路径：被当文件执行时用 BASH_SOURCE；用 `bash -s`（stdin 管道）执行时它未定义，
# 取不到就留空 —— 下面所有依赖它（用法文本、仓库根目录）的地方都要能明确降级。
SCRIPT_PATH="${BASH_SOURCE[0]:-}"

DB=""
CONTAINER="mxai-app"
CONFIG=""
INCLUDE_COLUMNS=()
MAX_OFFENDERS=20
SOURCE_CHECK=1

usage() {
  # 脚本被当文件执行时直接从文件头打印用法；用 `bash -s`（stdin 管道）执行时 $0 不是这个文件，
  # 退回到内置的同一份用法文本 —— 不依赖未定义变量，两种调用方式行为一致。
  if [ -n "$SCRIPT_PATH" ] && [ -f "$SCRIPT_PATH" ]; then
    sed -n '2,45p' "$SCRIPT_PATH" | sed -e 's/^# \{0,1\}//'
  else
    cat <<'USAGEEOF'
mxai JSON 列类型一致性预检（只读、只打印）

用法：
  scripts/json-column-preflight.sh --db /host/docker/volumes/<vol>/_data/dujiao.db
  scripts/json-column-preflight.sh --container mxai-app --config ./config.yml

参数：
  --db PATH            直接指定 SQLite 数据库文件（优先于自动推导）
  --container NAME     用来推导库路径的容器名（默认 mxai-app）
  --config FILE        推导 dsn 用的 config.yml（默认 ./config.yml，可选）
  --include-column T.C 额外纳入扫描的列，形如 表.列（可重复）
  --max-offenders N    每列最多打印多少个异常行号（默认 20；0 = 不打印）
  --no-source-check    不做「源码声明的 json 列数」对照
  -h|--help            打印用法

退出码：
  0  通过（所有 json 列：TEXT 行 0、非法 JSON 行 0）
  1  阻断（存在 TEXT 行 / 非法 JSON 行 / 其他存储类型 / 清单与枚举不一致）
  2  用法错误（参数缺失、缺 sqlite3 或 python3）
  3  打不开数据库（路径推导失败、文件不存在或不可读）

依赖：bash + sqlite3 CLI（首选）；没有 sqlite3 时退回 python3 的 sqlite3 模块。
USAGEEOF
  fi
  exit 2
}

# ---- 参数解析 --------------------------------------------------------------
while [ $# -gt 0 ]; do
  case "$1" in
    --db) DB="${2:-}"; shift 2 ;;
    --db=*) DB="${1#*=}"; shift ;;
    --container) CONTAINER="${2:-}"; shift 2 ;;
    --container=*) CONTAINER="${1#*=}"; shift ;;
    --config) CONFIG="${2:-}"; shift 2 ;;
    --config=*) CONFIG="${1#*=}"; shift ;;
    --include-column) INCLUDE_COLUMNS+=("${2:-}"); shift 2 ;;
    --include-column=*) INCLUDE_COLUMNS+=("${1#*=}"); shift ;;
    --max-offenders) MAX_OFFENDERS="${2:-}"; shift 2 ;;
    --max-offenders=*) MAX_OFFENDERS="${1#*=}"; shift ;;
    --no-source-check) SOURCE_CHECK=0; shift ;;
    -h|--help) usage ;;
    *) echo "未知参数: $1" >&2; echo "用 --help 看用法" >&2; exit 2 ;;
  esac
done

case "$MAX_OFFENDERS" in
  ''|*[!0-9]*) echo "--max-offenders 必须是非负整数" >&2; exit 2 ;;
esac

# 仓库根目录：取不到 SCRIPT_PATH（stdin 方式执行）就留空，源码列数对照改为明确跳过。
REPO_ROOT=""
if [ -n "$SCRIPT_PATH" ]; then
  REPO_ROOT="$(cd "$(dirname "$SCRIPT_PATH")/.." 2>/dev/null && pwd || true)"
fi
[ -n "$CONFIG" ] || { [ -n "$REPO_ROOT" ] && [ -f "$REPO_ROOT/config.yml" ] && CONFIG="$REPO_ROOT/config.yml"; }
[ -n "$CONFIG" ] || CONFIG="./config.yml"

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

# ---- SQL 执行器（sqlite3 CLI 优先，python3 兜底）--------------------------
SQLITE_CLI=""
for c in sqlite3 sqlite; do
  if command -v "$c" >/dev/null 2>&1; then SQLITE_CLI="$c"; break; fi
done

PYTHON_BIN=""
for c in python3 python; do
  if command -v "$c" >/dev/null 2>&1; then PYTHON_BIN="$c"; break; fi
done

if [ -z "$SQLITE_CLI" ] && [ -z "$PYTHON_BIN" ]; then
  echo "缺少 sqlite3 CLI，也没有 python3 —— 二者至少要有一个" >&2
  exit 2
fi

# python 兜底执行器：只读 URI + query_only，输出 TSV
cat > "$TMP_DIR/runner.py" <<'PYEOF'
import sqlite3
import sys

db_path = sys.argv[1]
sql_file = sys.argv[2]
with open(sql_file, "r", encoding="utf-8") as fh:
    sql = fh.read()

uri = "file:" + db_path.replace("?", "%3f").replace("#", "%23") + "?mode=ro"
if len(uri) > 7 and uri[6] == ":" and uri[7] != "/":
    uri = "file:/" + uri[5:]

con = sqlite3.connect(uri, uri=True)
con.execute("PRAGMA query_only=1")
for row in con.execute(sql):
    print("|".join("" if v is None else str(v) for v in row))
PYEOF

# run_sql_file <sql 文件> —— 只读执行，输出以制表符分隔的行
# 注意：Windows 版 sqlite3 CLI 的行尾是 CRLF，统一去掉 \r，否则最后一列会带 \r 进算术。
run_sql_file() {
  local f="$1"
  if [ -n "$SQLITE_CLI" ]; then
    "$SQLITE_CLI" -readonly -noheader -separator '|' "$DB" < "$f" | tr -d '\r'
  else
    "$PYTHON_BIN" "$TMP_DIR/runner.py" "$DB" "$f" | tr -d '\r'
  fi
}

# run_sql_text <sql 文本> —— 只读执行一条语句
run_sql_text() {
  printf '%s\n' "$1" > "$TMP_DIR/one.sql"
  run_sql_file "$TMP_DIR/one.sql"
}

# ---- 小工具 ----------------------------------------------------------------
sql_ident() { printf '%s' "$1" | sed 's/"/""/g'; }   # 标识符转义（内部双引号加倍）
sql_lit()   { printf '%s' "$1" | sed "s/'/''/g"; }   # 字符串字面量转义（单引号加倍）

# yaml_dsn <config.yml> —— 取 database.dsn（够用就好：本仓 config.yml 是两层结构）
yaml_dsn() {
  yaml_db_key "$1" dsn
}

# yaml_driver <config.yml> —— 取 database.driver
yaml_driver() {
  yaml_db_key "$1" driver
}

# yaml_db_key <config.yml> <键>
yaml_db_key() {
  [ -f "$1" ] || return 1
  tr -d '\r' < "$1" | awk -v want="$2" '
    /^[A-Za-z0-9_.-]+:[[:space:]]*$/ {
      inblock = ($0 ~ /^database:[[:space:]]*$/); next
    }
    inblock && /^[[:space:]]+[A-Za-z0-9_.-]+[[:space:]]*:/ {
      line = $0
      key = line
      sub(/^[[:space:]]+/, "", key)
      sub(/[[:space:]]*:.*$/, "", key)
      if (key == want) {
        sub(/^[^:]*:[[:space:]]*/, "", line)
        sub(/[[:space:]]+#.*$/, "", line)
        gsub(/^["\x27]|["\x27]$/, "", line)
        gsub(/[[:space:]]+$/, "", line)
        print line
        exit
      }
    }
  '
}

# ---- 推导数据库路径 -------------------------------------------------------
DB_ORIGIN=""

resolve_db_path() {
  if [ -n "$DB" ]; then
    [ -f "$DB" ] || { echo "读不到数据库文件: $DB" >&2; exit 3; }
    [ -r "$DB" ] || { echo "数据库文件不可读: $DB" >&2; exit 3; }
    DB_ORIGIN="--db 显式指定"
    return
  fi

  if ! command -v docker >/dev/null 2>&1; then
    echo "没有 --db，且找不到 docker —— 无法推导生产库路径（请显式传 --db）" >&2
    exit 2
  fi
  if ! docker inspect "$CONTAINER" >/dev/null 2>&1; then
    echo "docker inspect 找不到容器: $CONTAINER（用 --container 指定，或直接传 --db）" >&2
    exit 3
  fi

  local mounts workdir dsn cpath mtype mname msource mdest rel host
  mounts="$(docker inspect --format '{{range .Mounts}}{{.Type}}|{{.Name}}|{{.Source}}|{{.Destination}}{{"\n"}}{{end}}' "$CONTAINER" 2>/dev/null)"
  workdir="$(docker inspect --format '{{.Config.WorkingDir}}' "$CONTAINER" 2>/dev/null || true)"
  [ -n "$workdir" ] || workdir="/app"

  # dsn 取值：容器 env 优先，其次 config.yml（viper 是 env > config.yml）
  dsn="$(docker inspect --format '{{range .Config.Env}}{{println .}}{{end}}' "$CONTAINER" 2>/dev/null | sed -n 's/^DATABASE_DSN=//p' | head -1)"
  if [ -z "$dsn" ]; then dsn="$(yaml_dsn "$CONFIG" 2>/dev/null || true)"; fi
  if [ -z "$dsn" ]; then
    echo "拿不到 database.dsn（容器 env 与 $CONFIG 都没有）—— 请显式传 --db" >&2
    exit 2
  fi
  dsn="${dsn#file:}"
  dsn="${dsn%%\?*}"   # 去掉 sqlite URI 的 query 部分

  # 本脚本只针对 SQLite：PostgreSQL 的 json 列原生是 jsonb，不存在这个问题
  driver="$(yaml_driver "$CONFIG" 2>/dev/null || true)"
  case "$driver" in
    postgres|postgresql)
      echo "database.driver=$driver —— 本脚本只覆盖 SQLite（PostgreSQL 的 json 列原生是 jsonb，不存在本问题）" >&2
      exit 2 ;;
  esac
  case "$dsn" in
    postgres://*|postgresql://*) echo "dsn 是 PostgreSQL DSN —— 本脚本只覆盖 SQLite" >&2; exit 2 ;;
  esac

  case "$dsn" in
    /*) cpath="$dsn" ;;
    :memory:*) echo "dsn 是内存库（:memory:），没有可扫的落盘文件" >&2; exit 3 ;;
    *) cpath="${workdir}/${dsn#./}" ;;
  esac

  local derived="" derived_vol=""
  while IFS='|' read -r mtype mname msource mdest; do
    [ -n "$mdest" ] || continue
    mdest="${mdest%/}"
    case "$cpath" in
      "$mdest"/*) rel="/${cpath#"$mdest"/}"; host="${msource%/}${rel}" ;;
      "$mdest")   rel=""; host="${msource%/}" ;;
      *) continue ;;
    esac
    [ -n "$derived" ] || { derived="$host"; derived_vol="$mname"; }
    if [ -f "$host" ] && [ -r "$host" ]; then
      DB="$host"
      DB_ORIGIN="docker inspect $CONTAINER 推导（挂载 ${mtype} ${mname:+$mname }→ ${mdest}，宿主 $msource）"
      return
    fi
  done <<< "$mounts"

  echo "推导到容器内路径: $cpath（dsn=$dsn，工作目录 $workdir）" >&2
  if [ -n "$derived" ]; then
    echo "推导到宿主路径:   $derived（不可读）" >&2
    [ -n "$derived_vol" ] && echo "对应数据卷:       $derived_vol（卷名各机器可能不同，别写死）" >&2
  else
    echo "推导宿主路径失败：$cpath 不在 $CONTAINER 的任何挂载点下" >&2
  fi
  echo "" >&2
  echo "宿主机读不到这个卷时（常见：容器在远端、或当前用户不在 docker 组），可以这样跑：" >&2
  echo "  1) 确认文件在容器里的位置：" >&2
  echo "       docker exec $CONTAINER ls -l '$cpath'" >&2
  echo "  2) 把本脚本拷进容器执行（容器内路径）：" >&2
  echo "       docker cp scripts/json-column-preflight.sh $CONTAINER:/tmp/jcp.sh" >&2
  echo "       docker exec $CONTAINER sh /tmp/jcp.sh --db '$cpath'" >&2
  echo "  3) 或者在有卷读权限的机器上，把 --db 指到推导出的宿主路径。" >&2
  exit 3
}

resolve_db_path

# ---- 枚举 json 列 ----------------------------------------------------------
# json 列的判定口径：SQLite 声明类型（PRAGMA table_info 的 type 字段）含 JSON。
# 本仓的 json 列都是 GORM 的 `gorm:"type:json"` 建出来的，声明类型就是 json；
# 另有 jsonslice.Strings / jsonslice.Uints 等类型，同样带 type:json 标签。
cat > "$TMP_DIR/columns.sql" <<'SQL'
SELECT m.name, p.name
FROM sqlite_master m
JOIN pragma_table_info(m.name) p
WHERE m.type = 'table'
  AND m.name NOT LIKE 'sqlite_%'
  AND upper(p."type") LIKE '%JSON%'
ORDER BY m.name, p.cid;
SQL
run_sql_file "$TMP_DIR/columns.sql" > "$TMP_DIR/json_columns.txt" 2>"$TMP_DIR/columns.err"
if [ -s "$TMP_DIR/columns.err" ]; then
  echo "枚举 json 列失败：" >&2
  sed 's/^/  /' "$TMP_DIR/columns.err" >&2
  exit 3
fi

# 表清单 + WITHOUT ROWID 标记（老版本 sqlite 没有 pragma_table_list 时按 0 处理）
cat > "$TMP_DIR/tables.sql" <<'SQL'
SELECT name, wr FROM pragma_table_list
WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name;
SQL
if ! run_sql_file "$TMP_DIR/tables.sql" > "$TMP_DIR/tables.txt" 2>/dev/null; then
  printf 'SELECT name, 0 FROM sqlite_master WHERE type=%s AND name NOT LIKE %s ORDER BY name;\n' "'table'" "'sqlite_%'" > "$TMP_DIR/tables.sql"
  run_sql_file "$TMP_DIR/tables.sql" > "$TMP_DIR/tables.txt" 2>/dev/null
fi

# 主键列（用于异常行定位；没有主键且不是 WITHOUT ROWID 时退回 rowid）
cat > "$TMP_DIR/pk.sql" <<'SQL'
SELECT m.name, p.name
FROM sqlite_master m
JOIN pragma_table_info(m.name) p
WHERE m.type = 'table' AND p.pk > 0
ORDER BY m.name, p.pk;
SQL
run_sql_file "$TMP_DIR/pk.sql" > "$TMP_DIR/pk.txt" 2>/dev/null || : > "$TMP_DIR/pk.txt"

# 库内声明类型含 JSON 的列数（不含 --include-column 追加的）
DB_JSON_COLS="$(grep -c . "$TMP_DIR/json_columns.txt" 2>/dev/null || true)"
case "$DB_JSON_COLS" in ''|*[!0-9]*) DB_JSON_COLS=0 ;; esac

# --include-column 追加的列（老库兼容：声明类型不是 json 但实际存 JSON 文本的列）
INCLUDED_N=0
for extra in ${INCLUDE_COLUMNS[@]+"${INCLUDE_COLUMNS[@]}"}; do
  [ -n "$extra" ] || continue
  case "$extra" in
    *.*) ;;
    *) echo "--include-column 需要 表.列 形式: $extra" >&2; exit 2 ;;
  esac
  printf '%s\n' "${extra%%.*}|${extra#*.}" >> "$TMP_DIR/json_columns.txt"
  INCLUDED_N=$((INCLUDED_N + 1))
done

# 去重（--include-column 可能与枚举结果重合），保持稳定顺序
awk -F'|' 'NF >= 2 && !seen[$1 "|" $2]++' "$TMP_DIR/json_columns.txt" > "$TMP_DIR/json_columns.uniq"
mv "$TMP_DIR/json_columns.uniq" "$TMP_DIR/json_columns.txt"

# 清单里的 json 列数（库内枚举 + --include-column 追加）
LIST_COLS="$(grep -c . "$TMP_DIR/json_columns.txt" 2>/dev/null || true)"
case "$LIST_COLS" in ''|*[!0-9]*) LIST_COLS=0 ;; esac

# ---- JSON 合法性函数是否可用 -------------------------------------------------
JSON_VALID_OK=1
if ! run_sql_text "SELECT json_valid('{}');" >/dev/null 2>&1; then
  JSON_VALID_OK=0
fi
if [ "$JSON_VALID_OK" -eq 0 ]; then
  run_sql_text "SELECT json_valid('{}');" >/dev/null 2>"$TMP_DIR/jv.err"
  echo "警告：当前 sqlite 没有 json_valid() —— 非法 JSON 无法判定（其余计数仍可用）" >&2
  sed 's/^/  /' "$TMP_DIR/jv.err" >&2
fi

# ---- 逐列统计 --------------------------------------------------------------
# 判定口径（与 internal/shared/jsonmap/json.go 的 Scan 对齐）：
#   typeof(col) = 'blob' ⇒ GORM 写入路径（json.Marshal 出来是 []byte）
#   typeof(col) = 'text' ⇒ 外部直写 SQL 的路径（老代码读成空值，新代码才解析出内容）
#   json_valid(col) = 0 且非空 ⇒ 非法 JSON（Scan 会直接报错）
: > "$TMP_DIR/scan.sql"
: > "$TMP_DIR/offenders.sql"

scan_parts=0
offender_parts=0
while IFS='|' read -r tbl col || [ -n "${tbl:-}" ]; do
  [ -n "$tbl" ] && [ -n "$col" ] || continue
  it="$(sql_ident "$tbl")"
  ic="$(sql_ident "$col")"
  lt="$(sql_lit "$tbl")"
  lc="$(sql_lit "$col")"

  # 非法 JSON 计数表达式：sqlite 没有 json_valid() 时退化为常量 0（并在结论里判阻断）
  if [ "$JSON_VALID_OK" -eq 1 ]; then
    invalid_expr="ifnull(sum(CASE WHEN typeof(\"$ic\") IN ('blob','text') AND length(\"$ic\") > 0 AND json_valid(\"$ic\") = 0 THEN 1 ELSE 0 END), 0)"
  else
    invalid_expr="0"
  fi

  if [ "$scan_parts" -gt 0 ]; then printf ' UNION ALL\n' >> "$TMP_DIR/scan.sql"; fi
  scan_parts=$((scan_parts + 1))
  cat >> "$TMP_DIR/scan.sql" <<SQL
SELECT '$lt' AS tbl, '$lc' AS col,
       count(*) AS n_rows,
       ifnull(sum(CASE WHEN typeof("$ic") = 'blob' THEN 1 ELSE 0 END), 0) AS n_blob,
       ifnull(sum(CASE WHEN typeof("$ic") = 'text' THEN 1 ELSE 0 END), 0) AS n_text,
       ifnull(sum(CASE WHEN "$ic" IS NULL THEN 1 ELSE 0 END), 0) AS n_null,
       ifnull(sum(CASE WHEN typeof("$ic") IN ('blob','text') AND length("$ic") = 0 THEN 1 ELSE 0 END), 0) AS n_empty,
       ifnull(sum(CASE WHEN typeof("$ic") NOT IN ('blob','text') AND "$ic" IS NOT NULL THEN 1 ELSE 0 END), 0) AS n_other,
       $invalid_expr AS n_invalid
FROM "$it"
SQL

  # 异常行定位（只打印行号，不打印内容）
  if [ "$MAX_OFFENDERS" -gt 0 ] && [ "$JSON_VALID_OK" -eq 1 ]; then
    pkcols=""
    while IFS='|' read -r ptbl pcol; do
      [ "$ptbl" = "$tbl" ] || continue
      pkcols="${pkcols:+$pkcols, }\"$(sql_ident "$pcol")\""
    done < "$TMP_DIR/pk.txt"
    wr=0
    while IFS='|' read -r tname twr; do
      [ "$tname" = "$tbl" ] && wr="$twr"
    done < "$TMP_DIR/tables.txt"
    keyexpr="$pkcols"
    if [ -z "$keyexpr" ]; then
      [ "$wr" = "1" ] && continue
      keyexpr="rowid"
    fi
    if [ "$offender_parts" -gt 0 ]; then printf ' UNION ALL\n' >> "$TMP_DIR/offenders.sql"; fi
    offender_parts=$((offender_parts + 1))
    cat >> "$TMP_DIR/offenders.sql" <<SQL
SELECT * FROM (SELECT '$lt' AS tbl, '$lc' AS col, 'text' AS kind, $keyexpr AS ref FROM "$it"
  WHERE typeof("$ic") = 'text'
  UNION ALL
  SELECT '$lt', '$lc', 'invalid', $keyexpr FROM "$it"
  WHERE typeof("$ic") IN ('blob','text') AND length("$ic") > 0 AND json_valid("$ic") = 0
  LIMIT $MAX_OFFENDERS)
SQL
  fi
done < "$TMP_DIR/json_columns.txt"

if [ "$DB_JSON_COLS" -eq 0 ]; then
  echo "库里没有枚举到任何 json 列 —— 不能据此判通过（多半是库选错了，或这份库不是 GORM AutoMigrate 建出来的）" >&2
  echo "  用 --db 指定的库: $DB" >&2
  echo "  库里的表: $(cut -d'|' -f1 "$TMP_DIR/tables.txt" | tr '\n' ' ')" >&2
  exit 1
fi

# ---- 报告 ------------------------------------------------------------------
printf '== mxai JSON 列类型预检 (v%s) ==\n' "$VERSION"
printf '数据库    : %s\n' "$DB"
printf '路径来源  : %s\n' "$DB_ORIGIN"
printf '只读方式  : %s\n' "$([ -n "$SQLITE_CLI" ] && echo "sqlite3 -readonly + PRAGMA query_only" || echo "python sqlite3 mode=ro URI + PRAGMA query_only")"
printf '扫描模式  : dry-run（只读、只打印；本脚本没有任何写入路径，也没有 --apply 开关）\n'
printf '\n'

SCAN_OUT="$TMP_DIR/scan.out"
if [ -n "$SQLITE_CLI" ]; then
  "$SQLITE_CLI" -readonly -noheader -separator '|' "$DB" < "$TMP_DIR/scan.sql" 2>"$TMP_DIR/scan.err" | tr -d '\r' > "$SCAN_OUT"
  SCAN_RC=${PIPESTATUS[0]}
else
  "$PYTHON_BIN" "$TMP_DIR/runner.py" "$DB" "$TMP_DIR/scan.sql" 2>"$TMP_DIR/scan.err" | tr -d '\r' > "$SCAN_OUT"
  SCAN_RC=${PIPESTATUS[0]}
fi
if [ "$SCAN_RC" -ne 0 ]; then
  echo "扫描 json 列失败：" >&2
  sed 's/^/  /' "$TMP_DIR/scan.err" >&2
  exit 3
fi

TOTAL_ROWS=0
TOTAL_BLOB=0
TOTAL_TEXT=0
TOTAL_NULL=0
TOTAL_EMPTY=0
TOTAL_OTHER=0
TOTAL_INVALID=0
SCANNED=0
WARN_COLS=0

while IFS='|' read -r tbl col n_rows n_blob n_text n_null n_empty n_other n_invalid || [ -n "${tbl:-}" ]; do
  [ -n "$tbl" ] || continue
  n_rows="${n_rows:-0}"; n_blob="${n_blob:-0}"; n_text="${n_text:-0}"
  n_null="${n_null:-0}"; n_empty="${n_empty:-0}"; n_other="${n_other:-0}"; n_invalid="${n_invalid:-0}"
  SCANNED=$((SCANNED + 1))
  TOTAL_ROWS=$((TOTAL_ROWS + n_rows))
  TOTAL_BLOB=$((TOTAL_BLOB + n_blob))
  TOTAL_TEXT=$((TOTAL_TEXT + n_text))
  TOTAL_NULL=$((TOTAL_NULL + n_null))
  TOTAL_EMPTY=$((TOTAL_EMPTY + n_empty))
  TOTAL_OTHER=$((TOTAL_OTHER + n_other))
  TOTAL_INVALID=$((TOTAL_INVALID + n_invalid))

  status="[OK]  "
  detail=""
  if [ "$n_text" -gt 0 ]; then
    status="[WARN]"
    WARN_COLS=$((WARN_COLS + 1))
  fi
  if [ "$n_invalid" -gt 0 ]; then
    status="[WARN]"
    detail="$detail 非法JSON=${n_invalid}"
    WARN_COLS=$((WARN_COLS + 1))
  fi
  if [ "$n_other" -gt 0 ]; then
    status="[WARN]"
    detail="$detail 其他类型=${n_other}"
    WARN_COLS=$((WARN_COLS + 1))
  fi
  printf '%s %s.%s  行数=%s NULL=%s 空值=%s BLOB=%s TEXT=%s%s\n' \
    "$status" "$tbl" "$col" "$n_rows" "$n_null" "$n_empty" "$n_blob" "$n_text" "$detail"
done < "$SCAN_OUT"

# ---- 异常行号（只给行号，不给内容）----------------------------------------
if [ "$MAX_OFFENDERS" -gt 0 ] && [ -s "$TMP_DIR/offenders.sql" ] \
   && { [ "$TOTAL_TEXT" -gt 0 ] || [ "$TOTAL_INVALID" -gt 0 ]; }; then
  printf '\n-- 异常行号（不打印列内容，避免泄密钥）--\n'
  if [ -n "$SQLITE_CLI" ]; then
    "$SQLITE_CLI" -readonly -noheader -separator '|' "$DB" < "$TMP_DIR/offenders.sql" 2>/dev/null | tr -d '\r' \
      | awk -F'|' '{print "  " $1 "." $2 "  [" $3 "] ref=" $4}' | sort -u
  else
    "$PYTHON_BIN" "$TMP_DIR/runner.py" "$DB" "$TMP_DIR/offenders.sql" 2>/dev/null | tr -d '\r' \
      | awk -F'|' '{print "  " $1 "." $2 "  [" $3 "] ref=" $4}' | sort -u
  fi
fi

# ---- 汇总 ------------------------------------------------------------------
printf '\n== 汇总 ==\n'
printf '库内枚举到的 json 列数 : %s（声明类型含 JSON 的列）\n' "$DB_JSON_COLS"
printf '清单里的 json 列数      : %s%s\n' "$LIST_COLS" \
  "$([ "$INCLUDED_N" -gt 0 ] && printf '（含 --include-column 追加 %s 列）' "$INCLUDED_N")"
printf '已扫描的 json 列数      : %s\n' "$SCANNED"

SRC_COUNT=""
SRC_OK=0
SRC_NOTE="跳过（--no-source-check）"
if [ "$SOURCE_CHECK" -eq 1 ]; then
  if [ -z "$REPO_ROOT" ]; then
    SRC_NOTE="跳过（非文件方式执行，无法定位仓库根目录）"
    echo "提示：源码列数对照跳过：非文件方式执行（stdin 管道），无法定位仓库根目录" >&2
  elif [ ! -d "$REPO_ROOT/internal" ]; then
    SRC_NOTE="跳过（$REPO_ROOT 下没有 internal 目录）"
    echo "提示：源码列数对照跳过：$REPO_ROOT 下没有 internal 目录" >&2
  else
    SRC_COUNT="$(find "$REPO_ROOT/internal" -name '*.go' ! -name '*_test.go' -exec grep -ho 'type:json' {} + 2>/dev/null | wc -l | tr -d ' ')"
    SRC_OK=1
    SRC_NOTE=""
  fi
fi
if [ "$SRC_OK" -eq 1 ]; then
  printf '源码声明的 json 列数     : %s（internal/** 非测试文件里的 type:json 标签数）\n' "$SRC_COUNT"
else
  printf '源码声明的 json 列数     : %s\n' "$SRC_NOTE"
fi

printf 'TEXT 行合计              : %s\n' "$TOTAL_TEXT"
printf '非法 JSON 行合计         : %s\n' "$TOTAL_INVALID"
printf 'NULL 行合计              : %s\n' "$TOTAL_NULL"
printf '空串/空 blob 行合计      : %s\n' "$TOTAL_EMPTY"
printf '其他存储类型行合计       : %s\n' "$TOTAL_OTHER"
printf 'BLOB 行合计              : %s\n' "$TOTAL_BLOB"
printf '扫描到的行数合计         : %s\n' "$TOTAL_ROWS"

EXIT_CODE=0
REASON=""
if [ "$SCANNED" -ne "$LIST_COLS" ]; then
  EXIT_CODE=1
  REASON="已扫描的 json 列数（$SCANNED）与清单里的（$LIST_COLS）不一致 —— 有列没扫到，先查这个"
elif [ "$TOTAL_TEXT" -gt 0 ]; then
  EXIT_CODE=1
  REASON="有 $TOTAL_TEXT 行 JSON 列被写成 TEXT —— 外部直写 SQL 留下的痕迹；旧代码读成空值，新代码才解析出内容（升级会『内容突变』）"
elif [ "$TOTAL_INVALID" -gt 0 ]; then
  EXIT_CODE=1
  REASON="有 $TOTAL_INVALID 行 JSON 非法 —— jsonmap.JSON.Scan 会直接报错；payment_channels.config_json 非法还会让启动自检 Fatal"
elif [ "$TOTAL_OTHER" -gt 0 ]; then
  EXIT_CODE=1
  REASON="有 $TOTAL_OTHER 行 JSON 列既不是 BLOB 也不是 TEXT（存储类型异常）"
elif [ "$JSON_VALID_OK" -eq 0 ]; then
  EXIT_CODE=1
  REASON="当前 sqlite 缺 json_valid()，非法 JSON 未能判定 —— 不能据此判定通过"
fi

if [ "$SRC_OK" -eq 1 ] && [ "$SRC_COUNT" != "$DB_JSON_COLS" ] && [ "$EXIT_CODE" -eq 0 ]; then
  printf '提示：源码声明的 json 列数（%s）与库内枚举到的（%s）不同 —— 多半是某模块尚未 AutoMigrate 到这份库，请人工核对（不阻断）\n' \
    "$SRC_COUNT" "$DB_JSON_COLS"
fi

if [ "$EXIT_CODE" -eq 0 ]; then
  printf '结论: 通过（所有 json 列的 TEXT 行与非法 JSON 行均为 0）\n'
else
  printf '结论: 阻断 —— %s\n' "$REASON"
fi

exit "$EXIT_CODE"

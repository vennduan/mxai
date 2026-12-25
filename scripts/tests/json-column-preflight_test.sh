#!/usr/bin/env bash
#
# scripts/json-column-preflight.sh 的回归测试。
#
# 用一份自造的 SQLite 样本库，覆盖三类异常行：BLOB 行 / TEXT 行 / 非法 JSON 行，
# 再加上 NULL 行与空串行，验证分类与计数是否符合预期；并验证：
#   * 默认跑法是只读（跑完样本库字节不变、没有 -wal/-journal 残留）
#   * 脚本里没有任何写入路径（源码里不出现写语句关键字）
#   * 退出码语义：0 通过 / 1 阻断 / 2 用法错误 / 3 打不开库
#
# 运行：bash scripts/tests/json-column-preflight_test.sh
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$HERE/../.." && pwd)"
SCRIPT="$REPO_ROOT/scripts/json-column-preflight.sh"
[ -f "$SCRIPT" ] || { echo "找不到 $SCRIPT" >&2; exit 1; }

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
fails=0
ok()  { printf 'ok   - %s\n' "$*"; }
bad() { printf 'FAIL - %s\n' "$*"; fails=$((fails + 1)); }

# ---- 造样本库 --------------------------------------------------------------
# 期望的分类：
#   catalog_products.title      : 2 个 BLOB（合法 JSON）           -> 无异常
#   catalog_products.images     : 1 个 BLOB + 2 个 TEXT（合法 JSON）-> 2 行 TEXT
#   catalog_products.seo_meta   : 1 个 TEXT（非法 JSON）            -> 1 行非法 JSON
#   catalog_products.tags       : 1 个 NULL + 1 个空串             -> 空值
#   catalog_products.content    : 0 行（表存在但没数据）
#   audit_logs.detail           : 1 个 BLOB + 1 个 TEXT             -> 1 行 TEXT
#   settings.value              : 1 个 TEXT（合法 JSON）
# 另外放两个非 json 列（text / blob），确认脚本不会把它们算进来。
DB="$TMP/sample.db"
sqlite3 "$DB" <<'SQL'
CREATE TABLE catalog_products (
  id INTEGER PRIMARY KEY,
  title json,
  images json,
  seo_meta json,
  tags json,
  content json,
  name text,
  raw blob
);
CREATE TABLE audit_logs (id INTEGER PRIMARY KEY, detail json);
CREATE TABLE settings (id INTEGER PRIMARY KEY, value json, note text);
INSERT INTO catalog_products (id, title, images, seo_meta, tags, content, name, raw) VALUES
  (1, x'7b7d', x'5b5d', '{"a":1}', NULL,      x'7b7d', 'p1', x'00'),
  (2, x'7b7d', '{"x":1}', 'not json', '',  NULL,      'p2', x'00');
INSERT INTO audit_logs (id, detail) VALUES (1, x'7b7d'), (2, '{"k":1}');
INSERT INTO settings (id, value, note) VALUES (1, '{"s":1}', 'n');
SQL

BEFORE_SUM="$(sha256sum "$DB" | awk '{print $1}')"

# ---- 1) 正常样本：应判为阻断（存在 TEXT 行与非法 JSON 行），退出码 1 --------
OUT="$TMP/out1.txt"
"$SCRIPT" --db "$DB" > "$OUT" 2>&1
rc=$?
[ "$rc" -eq 1 ] && ok "含异常行的样本库退出码为 1" || bad "含异常行的样本库退出码应为 1，实际 $rc"

grep -q 'catalog_products.images' "$OUT" && ok "清单里出现了 catalog_products.images" || bad "清单里没有 catalog_products.images"
grep -q 'catalog_products.images.*TEXT=1' "$OUT" && ok "images 列的 TEXT 行数为 1" || { bad "images 列的 TEXT 行数不是 1"; grep 'images' "$OUT" | sed 's/^/      /'; }
grep -q 'catalog_products.seo_meta.*非法JSON=1' "$OUT" && ok "seo_meta 列的非法 JSON 行数为 1" \
  || { bad "seo_meta 列的非法 JSON 行数不是 1"; grep 'seo_meta' "$OUT" | sed 's/^/      /'; }
grep -q 'catalog_products.title.*TEXT=0' "$OUT" && ok "title 列（BLOB 行）未被误判成 TEXT" || bad "title 列被误判"
grep -q 'catalog_products.tags.*NULL=1' "$OUT" && ok "tags 列的 NULL 行被计数" || bad "tags 列的 NULL 行没被计数"
grep -q 'catalog_products.tags.*空值=1' "$OUT" && ok "tags 列的空串行被计数" || bad "tags 列的空串行没被计数"
grep -q 'audit_logs.detail.*TEXT=1' "$OUT" && ok "audit_logs.detail 的 TEXT 行数为 1" || bad "audit_logs.detail 的 TEXT 行数不对"

# 汇总数字
grep -q 'TEXT 行合计              : 6' "$OUT" && ok "TEXT 行合计为 6" || { bad "TEXT 行合计不是 6"; grep 'TEXT 行合计' "$OUT" | sed 's/^/      /'; }
grep -q '非法 JSON 行合计         : 1' "$OUT" && ok "非法 JSON 行合计为 1" || { bad "非法 JSON 行合计不是 1"; grep '非法 JSON 行合计' "$OUT" | sed 's/^/      /'; }
grep -q 'BLOB 行合计              : 5' "$OUT" && ok "BLOB 行合计为 5" || { bad "BLOB 行合计不是 5"; grep 'BLOB 行合计' "$OUT" | sed 's/^/      /'; }
grep -q '空串/空 blob 行合计      : 1' "$OUT" && ok "空串/空 blob 行合计为 1" || bad "空串/空 blob 行合计不是 1"

# 非 json 列不得出现在清单里
if grep -qE 'catalog_products\.(name|raw)[ .]' "$OUT"; then
  bad "非 json 列（name / raw）被算进了清单"
else
  ok "非 json 列（name / raw）没有被算进来"
fi

# 列数一致性：库内枚举到的 json 列数 = 已扫描的 json 列数
en="$(sed -n 's/^库内枚举到的 json 列数 *: *//p' "$OUT" | tr -d ' ' | sed 's/（.*//')"
sc="$(sed -n 's/^已扫描的 json 列数 *: *//p' "$OUT" | tr -d ' ')"
[ -n "$en" ] && [ "$en" = "$sc" ] && ok "枚举到的 json 列数与已扫描列数一致（$en）" \
  || bad "枚举到的 json 列数（$en）与已扫描列数（$sc）不一致"

# ---- 2) 只读性：跑完样本库主库 sha256 不变 ---------------------------------
# 判「没写库」只看主库（.db）的 sha256 —— 这条对 WAL 库与非 WAL 库都成立。
AFTER_SUM="$(sha256sum "$DB" | awk '{print $1}')"
[ "$BEFORE_SUM" = "$AFTER_SUM" ] && ok "样本库主库文件 sha256 未变化（只读判据）" || bad "样本库主库文件被改动了 —— 不是只读"
# 非 WAL 的样本库用的是回滚日志，跑完不应留下 -wal / -journal。
# 注意：WAL 库上 sqlite 打开就会触碰 -shm（属 WAL 正常行为，不是数据写入），见下面第 5b 项。
if ls "$TMP"/sample.db-journal >/dev/null 2>&1; then
  bad "非 WAL 样本库跑完留下了 -journal 残留（说明发生过回滚日志写入）"
else
  ok "非 WAL 样本库跑完没有 -journal 残留"
fi

# ---- 3) 脚本源码里不得出现写入路径 ------------------------------------------
# 判据：源码里不出现写语句关键字（后面跟空白），也不出现 --apply 这类开关。
if grep -nE '(^|[^[:alnum:]_.])(insert|update|delete|vacuum|create|drop|alter)[[:space:]]' "$SCRIPT" >/dev/null 2>&1; then
  bad "脚本源码里出现了写入类语句："
  grep -nE '(^|[^[:alnum:]_.])(insert|update|delete|vacuum|create|drop|alter)[[:space:]]' "$SCRIPT" | sed 's/^/      /'
else
  ok "脚本源码里没有写入类语句"
fi
if grep -nE '^[[:space:]]*--apply[)=]' "$SCRIPT" >/dev/null 2>&1; then
  bad "脚本里存在 --apply 开关（参数解析分支）"
else
  ok "脚本参数解析里没有 --apply 开关（不存在任何写入路径）"
fi

# ---- 4) 退出码语义 ---------------------------------------------------------
"$SCRIPT" --db "$TMP/does-not-exist.db" > "$TMP/out2.txt" 2>&1
rc=$?
[ "$rc" -eq 3 ] && ok "库文件不存在时退出码为 3" || bad "库文件不存在时退出码应为 3，实际 $rc"

"$SCRIPT" --bogus-flag > "$TMP/out3.txt" 2>&1
rc=$?
[ "$rc" -eq 2 ] && ok "未知参数退出码为 2" || bad "未知参数退出码应为 2，实际 $rc"

"$SCRIPT" --help > "$TMP/out4.txt" 2>&1
rc=$?
[ "$rc" -eq 2 ] && ok "--help 退出码为 2" || bad "--help 退出码应为 2，实际 $rc"

# ---- 5) 干净库应判通过（退出码 0）------------------------------------------
CLEAN="$TMP/clean.db"
sqlite3 "$CLEAN" <<'SQL'
CREATE TABLE t (id INTEGER PRIMARY KEY, payload json);
INSERT INTO t (id, payload) VALUES (1, x'7b7d'), (2, x'7b7d');
SQL
"$SCRIPT" --db "$CLEAN" > "$TMP/out5.txt" 2>&1
rc=$?
[ "$rc" -eq 0 ] && ok "干净样本库退出码为 0" || { bad "干净样本库退出码应为 0，实际 $rc"; sed 's/^/      /' "$TMP/out5.txt"; }
grep -q '结论: 通过' "$TMP/out5.txt" && ok "干净样本库结论为「通过」" || bad "干净样本库结论不是「通过」"

# ---- 5b) WAL 模式的库：主库 sha256 不变（-wal/-shm 会被触碰，属 WAL 正常行为）----
# 生产库是 WAL 模式：打开就会生成/更新 -shm（共享内存索引），这不是数据写入。
# 所以「只读」的判据是主库 .db 的 sha256 不变，而不是「没有 -wal/-shm 文件」。
WALDB="$TMP/wal.db"
sqlite3 "$WALDB" "PRAGMA journal_mode=WAL; CREATE TABLE w(id INTEGER PRIMARY KEY, p json); INSERT INTO w VALUES (1, x'7b7d');" >/dev/null
WBEFORE="$(sha256sum "$WALDB" | awk '{print $1}')"
"$SCRIPT" --db "$WALDB" > "$TMP/out5b.txt" 2>&1
rc=$?
WAFTER="$(sha256sum "$WALDB" | awk '{print $1}')"
[ "$WBEFORE" = "$WAFTER" ] && ok "WAL 模式下主库 sha256 不变（只读判据对 WAL 库成立）" || bad "WAL 模式下主库被改动了"
[ "$rc" -eq 0 ] && ok "WAL 模式样本库退出码为 0" || { bad "WAL 模式退出码应为 0，实际 $rc"; sed 's/^/      /' "$TMP/out5b.txt"; }

# ---- 6) 幂等：连跑两次，输出一致 --------------------------------------------
"$SCRIPT" --db "$DB" > "$TMP/out6a.txt" 2>&1
"$SCRIPT" --db "$DB" > "$TMP/out6b.txt" 2>&1
if diff -q "$TMP/out6a.txt" "$TMP/out6b.txt" >/dev/null 2>&1; then
  ok "连跑两次输出一致（幂等）"
else
  bad "连跑两次输出不一致"
  diff "$TMP/out6a.txt" "$TMP/out6b.txt" | sed 's/^/      /'
fi

# ---- 7) --include-column：把声明类型不是 json 的列也纳入扫描 -----------------
"$SCRIPT" --db "$DB" --include-column catalog_products.name > "$TMP/out7.txt" 2>&1
rc=$?
grep -q 'catalog_products.name' "$TMP/out7.txt" && ok "--include-column 追加的列进入了清单" \
  || bad "--include-column 追加的列没进清单"
grep -q '含 --include-column 追加 1 列' "$TMP/out7.txt" && ok "汇总里标注了追加列数" || bad "汇总里没标注追加列数"
[ "$rc" -eq 1 ] && ok "--include-column 场景退出码仍为 1（列里有 TEXT 行）" || bad "--include-column 场景退出码应为 1，实际 $rc"

"$SCRIPT" --db "$DB" --include-column badformat > "$TMP/out7b.txt" 2>&1
rc=$?
[ "$rc" -eq 2 ] && ok "--include-column 格式非法时退出码为 2" || bad "--include-column 格式非法时退出码应为 2，实际 $rc"

# ---- 8) 路径推导：用一个假 docker 验证 docker inspect → 宿主路径 -------------
FAKEBIN="$TMP/bin"
mkdir -p "$FAKEBIN" "$TMP/vol"
sqlite3 "$TMP/vol/dujiao.db" "CREATE TABLE t (id INTEGER PRIMARY KEY, payload json); INSERT INTO t VALUES (1, x'7b7d');"
cat > "$FAKEBIN/docker" <<'DOCKEREOF'
#!/usr/bin/env bash
case "$1 $2" in
  "inspect --format")
    case "$3" in
      '{{range .Mounts}}'*) printf 'volume|mxai_mxai-db|%s|/app/db\n' "$TMP/vol" ;;
      '{{.Config.WorkingDir}}') printf '/app\n' ;;
      '{{range .Config.Env}}'*) printf 'TZ=Asia/Shanghai\nDATABASE_DSN=\n' ;;
      *) printf '\n' ;;
    esac ;;
  "inspect mxai-app") printf '[]\n' ;;
esac
DOCKEREOF
chmod +x "$FAKEBIN/docker"
printf 'database:\n  driver: sqlite\n  dsn: ./db/dujiao.db\n' > "$TMP/cfg.yml"
PATH="$FAKEBIN:$PATH" "$SCRIPT" --container mxai-app --config "$TMP/cfg.yml" > "$TMP/out8.txt" 2>&1
rc=$?
[ "$rc" -eq 0 ] && ok "从 docker inspect 推导出的库路径可用（退出码 0）" \
  || { bad "推导路径跑不通，退出码 $rc"; sed 's/^/      /' "$TMP/out8.txt"; }
grep -q "路径来源  : docker inspect" "$TMP/out8.txt" && ok "路径来源标注为 docker inspect 推导" || bad "路径来源没标注为 docker inspect 推导"
grep -q "$TMP/vol/dujiao.db" "$TMP/out8.txt" && ok "推导出的宿主路径正确" || bad "推导出的宿主路径不对"

# ---- 9) PostgreSQL 直接拒绝（json 列原生 jsonb，不适用）--------------------
printf 'database:\n  driver: postgres\n  dsn: postgres://u:p@127.0.0.1:5432/mxai\n' > "$TMP/pg.yml"
printf 'DATABASE_DSN=postgres://u:p@127.0.0.1:5432/mxai\n' > "$TMP/pgenv"
cat > "$FAKEBIN/docker" <<'DOCKEREOF'
#!/usr/bin/env bash
case "$1 $2" in
  "inspect --format")
    case "$3" in
      '{{range .Mounts}}'*) printf 'volume|mxai_mxai-db|%s|/app/db\n' "$TMP/vol" ;;
      '{{.Config.WorkingDir}}') printf '/app\n' ;;
      '{{range .Config.Env}}'*) cat "$TMP/pgenv" ;;
      *) printf '\n' ;;
    esac ;;
  "inspect mxai-app") printf '[]\n' ;;
esac
DOCKEREOF
chmod +x "$FAKEBIN/docker"
PATH="$FAKEBIN:$PATH" "$SCRIPT" --container mxai-app --config "$TMP/pg.yml" > "$TMP/out9.txt" 2>&1
rc=$?
[ "$rc" -eq 2 ] && ok "PostgreSQL dsn 被拒绝（退出码 2）" \
  || { bad "PostgreSQL dsn 应退出 2，实际 $rc"; sed 's/^/      /' "$TMP/out9.txt"; }

# ---- 10) stdin 模式（bash -s）：不得报 unbound variable，行为确定 -----------
# 用管道喂给 bash 时 BASH_SOURCE 未定义，set -u 会撞车 —— 必须明确降级而不是报错。
STDIN_OUT="$TMP/out10.txt"
bash -s -- --db "$CLEAN" < "$SCRIPT" > "$STDIN_OUT" 2>&1
rc=$?
[ "$rc" -eq 0 ] && ok "stdin 模式（bash -s）退出码为 0" \
  || { bad "stdin 模式退出码应为 0，实际 $rc"; sed 's/^/      /' "$STDIN_OUT"; }
if grep -q 'unbound variable' "$STDIN_OUT"; then
  bad "stdin 模式报了 unbound variable："
  grep 'unbound variable' "$STDIN_OUT" | sed 's/^/      /'
else
  ok "stdin 模式没有 unbound variable 报错"
fi
grep -q '源码列数对照跳过' "$STDIN_OUT" && ok "stdin 模式打印了「源码列数对照跳过」的降级说明" \
  || { bad "stdin 模式没打印降级说明"; sed 's/^/      /' "$STDIN_OUT"; }
grep -q '源码声明的 json 列数 *: 跳过' "$STDIN_OUT" && ok "stdin 模式的汇总里源码列数显示为「跳过」" \
  || bad "stdin 模式的汇总里源码列数没显示为「跳过」"
grep -q '结论: 通过' "$STDIN_OUT" && ok "stdin 模式结论仍是「通过」" || bad "stdin 模式结论不是「通过」"

# stdin 模式下判定口径不变：异常库仍应阻断
bash -s -- --db "$DB" < "$SCRIPT" > "$TMP/out10b.txt" 2>&1
rc=$?
[ "$rc" -eq 1 ] && ok "stdin 模式下含异常行的样本库仍退出 1" || bad "stdin 模式下异常库退出码应为 1，实际 $rc"

# stdin 模式下 --help 也要能打出用法
bash -s -- --help < "$SCRIPT" > "$TMP/out10c.txt" 2>&1
rc=$?
[ "$rc" -eq 2 ] && ok "stdin 模式下 --help 退出码为 2" || bad "stdin 模式下 --help 退出码应为 2，实际 $rc"
grep -q '退出码' "$TMP/out10c.txt" && ok "stdin 模式下 --help 仍打印出用法" \
  || { bad "stdin 模式下 --help 没打印用法"; sed 's/^/      /' "$TMP/out10c.txt"; }

# ---- 11) python 兜底路径：PATH 里没有 sqlite3 CLI 时走 python 的 sqlite3 模块 ----
# 生产机上没有 sqlite3 CLI（实测），只靠 python3 兜底 —— 这条路径必须在本地也有覆盖。
PYBIN=""
for c in python3 python; do
  if command -v "$c" >/dev/null 2>&1 && "$c" -c 'import sqlite3' >/dev/null 2>&1; then PYBIN="$c"; break; fi
done
if [ -z "$PYBIN" ]; then
  ok "本机没有可用的 python（含 sqlite3 模块），python 兜底用例跳过"
else
  PYBIN_DIR="$(dirname "$(command -v "$PYBIN")")"
  PYPATH="/usr/bin:/bin:$PYBIN_DIR"
  if PATH="$PYPATH" command -v sqlite3 >/dev/null 2>&1; then
    ok "构造不出「无 sqlite3」的 PATH，python 兜底用例跳过"
  else
    PATH="$PYPATH" "$SCRIPT" --db "$DB" > "$TMP/out11.txt" 2>&1
    rc=$?
    grep -q 'python sqlite3 mode=ro' "$TMP/out11.txt" && ok "无 sqlite3 CLI 时启用了 python 兜底路径" \
      || { bad "python 兜底路径没被启用"; head -6 "$TMP/out11.txt" | sed 's/^/      /'; }
    [ "$rc" -eq 1 ] && ok "python 兜底下含异常行的样本库仍退出 1" || bad "python 兜底下退出码应为 1，实际 $rc"
    grep -q 'TEXT 行合计              : 6' "$TMP/out11.txt" && ok "python 兜底下 TEXT 行合计仍为 6" \
      || { bad "python 兜底下 TEXT 合计不对"; grep 'TEXT 行合计' "$TMP/out11.txt" | sed 's/^/      /'; }
    grep -q 'catalog_products.seo_meta  \[invalid\] ref=2' "$TMP/out11.txt" && ok "python 兜底下异常行号格式正确" \
      || { bad "python 兜底异常行号格式不对"; sed -n '/异常行号/,+9p' "$TMP/out11.txt" | sed 's/^/      /'; }
  fi
fi

printf '\n'
if [ "$fails" -eq 0 ]; then
  printf '全部通过\n'
  exit 0
fi
printf '%d 项失败\n' "$fails"
exit 1

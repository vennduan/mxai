#!/usr/bin/env bash
#
# scripts/apply-site-remediation.sh 的回归测试。
# 不连任何真实实例：用本地 mock 实现后台设置接口（GET/PUT /api/v1/admin/settings），
# 验证 dry-run / apply / 幂等 / 备份 / fail-closed 退出码。
#
# 运行：bash scripts/tests/apply-site-remediation_test.sh
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$HERE/../.." && pwd)"
SCRIPT="$REPO_ROOT/scripts/apply-site-remediation.sh"
[ -f "$SCRIPT" ] || { echo "找不到 $SCRIPT" >&2; exit 1; }

PYTHON_BIN="${PYTHON_BIN:-}"
if [ -z "$PYTHON_BIN" ]; then
  for candidate in python3 python; do
    if command -v "$candidate" >/dev/null 2>&1 && "$candidate" -c 'import sys; sys.exit(0 if sys.version_info >= (3, 7) else 1)' >/dev/null 2>&1; then
      PYTHON_BIN="$candidate"
      break
    fi
  done
fi
[ -n "$PYTHON_BIN" ] || { echo "跳过：需要 python3 / python（>=3.7）" >&2; exit 0; }

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"; [ -n "${MOCK_PID:-}" ] && kill "$MOCK_PID" 2>/dev/null' EXIT

fails=0
ok()  { printf 'ok   - %s\n' "$*"; }
bad() { printf 'FAIL - %s\n' "$*"; fails=$((fails+1)); }

# ---- mock 后台设置接口 ------------------------------------------------------
cat > "$TMP/mock_api.py" <<'PY'
import json, os, sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

STATE = os.environ["MOCK_STATE"]
LOG = os.environ["MOCK_LOG"]

def load():
    if not os.path.exists(STATE):
        return {}
    with open(STATE, encoding="utf-8") as fh:
        return json.load(fh)

def save(value):
    with open(STATE, "w", encoding="utf-8") as fh:
        json.dump(value, fh, ensure_ascii=False, indent=2)

class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def _send(self, payload, code=200):
        body = json.dumps(payload, ensure_ascii=False).encode("utf-8")
        self.send_response(code)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        with open(LOG, "a", encoding="utf-8") as fh:
            fh.write("GET %s\n" % self.path)
        if self.path.startswith("/api/v1/admin/settings"):
            self._send({"status_code": 0, "msg": "success", "data": load()})
        else:
            self._send({"status_code": 404, "msg": "not found"})

    def do_PUT(self):
        with open(LOG, "a", encoding="utf-8") as fh:
            fh.write("PUT %s\n" % self.path)
        length = int(self.headers.get("Content-Length") or 0)
        raw = self.rfile.read(length).decode("utf-8") if length else "{}"
        payload = json.loads(raw)
        if payload.get("key") != "site_config":
            self._send({"status_code": 400, "msg": "bad key"})
            return
        save(payload.get("value") or {})
        self._send({"status_code": 0, "msg": "success", "data": payload.get("value") or {}})

server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
with open(os.environ["MOCK_PORT"], "w", encoding="utf-8") as fh:
    fh.write(str(server.server_address[1]))
server.serve_forever()
PY

export MOCK_STATE="$TMP/state.json"
export MOCK_LOG="$TMP/requests.log"
export MOCK_PORT="$TMP/port"
: > "$MOCK_LOG"
echo '{"brand":{"site_name":"MxAI"},"contact":{"telegram":"","whatsapp":""},"legal":{"terms":{"zh-CN":"","zh-TW":"","en-US":""},"privacy":{"zh-CN":"","zh-TW":"","en-US":""}},"footer_links":[]}' > "$MOCK_STATE"

"$PYTHON_BIN" "$TMP/mock_api.py" &
MOCK_PID=$!
for _ in $(seq 1 50); do
  [ -s "$MOCK_PORT" ] && break
  sleep 0.1
done
[ -s "$MOCK_PORT" ] || { echo "mock 服务没起来" >&2; exit 1; }
PORT="$(cat "$MOCK_PORT")"
BASE="http://127.0.0.1:${PORT}"

# ---- 目标值文件 ------------------------------------------------------------
mkvalues() { # $1=目标文件 $2=品牌名（其余字段固定为合法值）
  cat > "$1" <<JSON
{
  "brand": {"site_name": "$2"},
  "contact": {"telegram": "https://t.me/mxai", "whatsapp": "https://wa.me/15550001111"},
  "legal": {
    "terms": {"zh-CN": "条款正文", "zh-TW": "條款正文", "en-US": "Terms body"},
    "privacy": {"zh-CN": "隐私正文", "zh-TW": "隱私正文", "en-US": "Privacy body"}
  },
  "footer_links": [{"name": "京ICP备00000000号", "url": "https://beian.miit.gov.cn/"}]
}
JSON
}

# 1) 缺参数 ⇒ 退出码 2
if "$SCRIPT" >/dev/null 2>&1; then bad "缺参数应退出 2"; else
  rc=$?; [ "$rc" -eq 2 ] && ok "缺参数返回 2" || bad "缺参数退出码=$rc（期望 2）"
fi

# 2) values 文件里有空值 ⇒ 退出码 3（fail-closed，不写）
mkvalues "$TMP/v_empty.json" "MxAI"
"$PYTHON_BIN" - "$TMP/v_empty.json" <<'PY'
import json, sys
path = sys.argv[1]
data = json.load(open(path, encoding="utf-8"))
data["legal"]["terms"]["zh-CN"] = ""
json.dump(data, open(path, "w", encoding="utf-8"), ensure_ascii=False)
PY
: > "$MOCK_LOG"
if "$SCRIPT" --base-url "$BASE" --token t --values "$TMP/v_empty.json" --apply --yes >"$TMP/out.txt" 2>&1; then
  bad "空值应被拒（退出 3）"
else
  rc=$?
  [ "$rc" -eq 3 ] && ok "空值返回 3" || bad "空值退出码=$rc（期望 3）"
fi
grep -q "PUT /api/v1/admin/settings" "$MOCK_LOG" && bad "空值不该发写请求" || ok "空值未发写请求"

# 3) values 文件里还是占位符 ⇒ 退出码 3
mkvalues "$TMP/v_placeholder.json" "REPLACE_ME_站名"
if "$SCRIPT" --base-url "$BASE" --token t --values "$TMP/v_placeholder.json" --apply --yes >"$TMP/out.txt" 2>&1; then
  bad "占位符应被拒（退出 3）"
else
  rc=$?; [ "$rc" -eq 3 ] && ok "占位符返回 3" || bad "占位符退出码=$rc（期望 3）"
fi

# 4) 缺一个变更点（legal 缺失）⇒ 退出码 3
cat > "$TMP/v_nolegal.json" <<'JSON'
{"brand": {"site_name": "MxAI"}, "contact": {"telegram": "https://t.me/mxai", "whatsapp": "https://wa.me/1"}}
JSON
if "$SCRIPT" --base-url "$BASE" --token t --values "$TMP/v_nolegal.json" --apply --yes >"$TMP/out.txt" 2>&1; then
  bad "缺变更点应被拒（退出 3）"
else
  rc=$?; [ "$rc" -eq 3 ] && ok "缺变更点返回 3" || bad "缺变更点退出码=$rc（期望 3）"
fi

# 5) 未知顶层键 ⇒ 退出码 3
cat > "$TMP/v_unknown.json" <<'JSON'
{"brand": {"site_name": "MxAI"}, "contact": {"telegram": "https://t.me/mxai", "whatsapp": "https://wa.me/1"},
 "legal": {"terms": {"zh-CN": "a", "zh-TW": "b", "en-US": "c"}, "privacy": {"zh-CN": "a", "zh-TW": "b", "en-US": "c"}},
 "footer_links": [{"name": "n", "url": "https://beian.miit.gov.cn/"}], "_说明": "不该被写进去"}
JSON
if "$SCRIPT" --base-url "$BASE" --token t --values "$TMP/v_unknown.json" --apply --yes >"$TMP/out.txt" 2>&1; then
  bad "未知顶层键应被拒（退出 3）"
else
  rc=$?; [ "$rc" -eq 3 ] && ok "未知顶层键返回 3" || bad "未知顶层键退出码=$rc（期望 3）"
fi

# 6) dry-run：打印 diff，但不发写请求
mkvalues "$TMP/v_ok.json" "MxAI 商城"
: > "$MOCK_LOG"
"$SCRIPT" --base-url "$BASE" --token t --values "$TMP/v_ok.json" >"$TMP/dry.txt" 2>&1
rc=$?
[ "$rc" -eq 0 ] && ok "dry-run 退出 0" || bad "dry-run 退出码=$rc（期望 0）"
grep -q "dry-run 结束" "$TMP/dry.txt" && ok "dry-run 输出声明未写入" || bad "dry-run 输出缺少「未写入」声明"
grep -q "brand.site_name" "$TMP/dry.txt" && ok "dry-run 输出含变更路径" || bad "dry-run 输出缺少变更路径"
grep -q "PUT /api/v1/admin/settings" "$MOCK_LOG" && bad "dry-run 不该发写请求" || ok "dry-run 未发写请求"

# 7) apply：写入成功 + 生成备份 + 打印回退命令
: > "$MOCK_LOG"
"$SCRIPT" --base-url "$BASE" --token t --values "$TMP/v_ok.json" --apply --yes --backup-dir "$TMP/backup" >"$TMP/apply.txt" 2>&1
rc=$?
[ "$rc" -eq 0 ] && ok "apply 退出 0" || bad "apply 退出码=$rc（期望 0）"
grep -q "PUT /api/v1/admin/settings" "$MOCK_LOG" && ok "apply 发了写请求" || bad "apply 没发写请求"
grep -q '"site_name": "MxAI 商城"' "$MOCK_STATE" && ok "apply 写进了目标值" || bad "apply 没写进目标值"
ls "$TMP/backup"/site_config-*.rollback.json >/dev/null 2>&1 && ok "apply 生成了备份文件" || bad "apply 没生成备份文件"
grep -q "回退命令" "$TMP/apply.txt" && ok "apply 打印了回退命令" || bad "apply 没打印回退命令"

# 8) 幂等：同值再跑一次 ⇒ 打印「无变化」，且不再发写请求
: > "$MOCK_LOG"
"$SCRIPT" --base-url "$BASE" --token t --values "$TMP/v_ok.json" --apply --yes >"$TMP/idem.txt" 2>&1
rc=$?
[ "$rc" -eq 0 ] && ok "幂等重跑退出 0" || bad "幂等重跑退出码=$rc（期望 0）"
grep -q "无变化" "$TMP/idem.txt" && ok "幂等重跑提示无变化" || bad "幂等重跑没提示无变化"
grep -q "PUT /api/v1/admin/settings" "$MOCK_LOG" && bad "幂等重跑不该发写请求" || ok "幂等重跑未发写请求"

echo ""
if [ "$fails" -eq 0 ]; then
  echo "结果: 通过（全部断言成立）"
  exit 0
fi
echo "结果: 失败（$fails 条断言不成立）"
exit 1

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
TWOFA_FLAG = os.environ.get("MOCK_2FA_FLAG", "")

# 模拟后端 site_config 归一化：PUT 后补齐默认骨架（brand 会多出 site_icon/site_logo/site_url/site_description）。
DEFAULT = {
    "brand": {
        "site_name": "", "site_icon": "", "site_logo": "", "site_url": "",
        "site_description": {"zh-CN": "", "zh-TW": "", "en-US": ""},
    },
    "contact": {"telegram": "", "whatsapp": ""},
    "legal": {
        "terms": {"zh-CN": "", "zh-TW": "", "en-US": ""},
        "privacy": {"zh-CN": "", "zh-TW": "", "en-US": ""},
    },
    "footer_links": [],
    "about": {
        "hero": {"title": {"zh-CN": "", "zh-TW": "", "en-US": ""}, "subtitle": {"zh-CN": "", "zh-TW": "", "en-US": ""}},
        "introduction": {"zh-CN": "", "zh-TW": "", "en-US": ""},
        "services": {"title": {"zh-CN": "", "zh-TW": "", "en-US": ""}, "items": []},
        "contact": {"title": {"zh-CN": "", "zh-TW": "", "en-US": ""}, "text": {"zh-CN": "", "zh-TW": "", "en-US": ""}},
    },
    "seo": {
        "title": {"zh-CN": "", "zh-TW": "", "en-US": ""},
        "keywords": {"zh-CN": "", "zh-TW": "", "en-US": ""},
        "description": {"zh-CN": "", "zh-TW": "", "en-US": ""},
    },
    "scripts": [], "currency": "CNY", "template_mode": "card", "storefront_template": "classic",
}

TWOFA = {"status_code": 403, "msg": "安全策略要求超级管理员先绑定两步验证，请完成绑定后继续",
         "data": {"code": "admin_2fa_binding_required", "request_id": "test-req"}}


def deep_merge(dst, src):
    if not isinstance(dst, dict) or not isinstance(src, dict):
        return src
    out = dict(dst)
    for k, v in src.items():
        out[k] = deep_merge(out.get(k), v)
    return out


def twofa_active():
    return bool(TWOFA_FLAG) and os.path.exists(TWOFA_FLAG)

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
            if twofa_active():
                self._send(TWOFA)
            else:
                self._send({"status_code": 0, "msg": "success", "data": load()})
        else:
            self._send({"status_code": 404, "msg": "not found"})

    def do_PUT(self):
        with open(LOG, "a", encoding="utf-8") as fh:
            fh.write("PUT %s\n" % self.path)
        length = int(self.headers.get("Content-Length") or 0)
        raw = self.rfile.read(length).decode("utf-8") if length else "{}"
        if twofa_active():
            self._send(TWOFA)
            return
        payload = json.loads(raw)
        if payload.get("key") != "site_config":
            self._send({"status_code": 400, "msg": "bad key"})
            return
        normalized = deep_merge(DEFAULT, payload.get("value") or {})
        save(normalized)
        self._send({"status_code": 0, "msg": "success", "data": normalized})

server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
with open(os.environ["MOCK_PORT"], "w", encoding="utf-8") as fh:
    fh.write(str(server.server_address[1]))
server.serve_forever()
PY

export MOCK_STATE="$TMP/state.json"
export MOCK_LOG="$TMP/requests.log"
export MOCK_PORT="$TMP/port"
export MOCK_2FA_FLAG="$TMP/force_2fa"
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

# 9) D1：后端返回「超管未绑 2FA」机器码信封 ⇒ 退出码 5，文案点名两步验证，且不写
: > "$MOCK_2FA_FLAG"
: > "$MOCK_LOG"
"$SCRIPT" --base-url "$BASE" --token t --values "$TMP/v_ok.json" >"$TMP/twofa.txt" 2>&1
rc=$?
[ "$rc" -eq 5 ] && ok "2FA 闸门返回退出码 5（非 4）" || bad "2FA 闸门退出码=$rc（期望 5）"
grep -q "两步验证" "$TMP/twofa.txt" && ok "2FA 提示点名「两步验证」" || bad "2FA 提示未点名两步验证"
grep -q "2FA" "$TMP/twofa.txt" && ok "2FA 提示含「2FA」字样" || bad "2FA 提示缺 2FA 字样"
grep -q "/admin/2fa/setup" "$TMP/twofa.txt" && ok "2FA 提示给出绑定端点" || bad "2FA 提示缺绑定端点"
grep -q "PUT /api/v1/admin/settings" "$MOCK_LOG" && bad "2FA 闸门下不该发写请求" || ok "2FA 闸门下未发写请求"
rm -f "$MOCK_2FA_FLAG"

# 10) D2：后端归一化补齐 brand 子键时，写入后叶子级核对仍判一致（不再误报 ✗ brand）
echo '{}' > "$MOCK_STATE"
"$SCRIPT" --base-url "$BASE" --token t --values "$TMP/v_ok.json" --apply --yes --backup-dir "$TMP/bk_d2" >"$TMP/d2.txt" 2>&1
rc=$?
[ "$rc" -eq 0 ] && ok "D2 归一化场景 apply 退出 0" || bad "D2 apply 退出码=$rc（期望 0）"
grep -q '"site_icon"' "$MOCK_STATE" && ok "D2 场景成立：mock 已补齐 brand 子键" || bad "D2 mock 未补齐 brand 子键，场景不成立"
grep -q "写入后核对：全部变更项与目标值一致" "$TMP/d2.txt" && ok "D2 叶子级核对判全部一致（不误报）" || bad "D2 核对未判全部一致"
grep -q "✗" "$TMP/d2.txt" && bad "D2 仍出现 ✗ 误报" || ok "D2 无 ✗ 误报"

# 11) D3：原状态无行时，备份记录「无行」、回退提示含「不删行」，并落 meta
echo '{}' > "$MOCK_STATE"
mkdir -p "$TMP/bk_d3"
"$SCRIPT" --base-url "$BASE" --token t --values "$TMP/v_ok.json" --apply --yes --backup-dir "$TMP/bk_d3" >"$TMP/d3.txt" 2>&1
rc=$?
[ "$rc" -eq 0 ] && ok "D3 无行场景 apply 退出 0" || bad "D3 apply 退出码=$rc（期望 0）"
grep -q "无行" "$TMP/d3.txt" && ok "D3 备份提示记录原状态=无行" || bad "D3 未记录原状态无行"
grep -q "不删行" "$TMP/d3.txt" && ok "D3 回退提示含「不删行」" || bad "D3 回退提示缺「不删行」"
ls "$TMP"/bk_d3/*.meta.json >/dev/null 2>&1 && ok "D3 生成 meta 记录文件" || bad "D3 未生成 meta 记录文件"
meta_state="$(jq -r '.original_state' "$TMP"/bk_d3/*.meta.json 2>/dev/null)"
[ "$meta_state" = "empty" ] && ok "D3 meta 记录 original_state=empty" || bad "D3 meta original_state=$meta_state（期望 empty）"

echo ""
if [ "$fails" -eq 0 ]; then
  echo "结果: 通过（全部断言成立）"
  exit 0
fi
echo "结果: 失败（$fails 条断言不成立）"
exit 1

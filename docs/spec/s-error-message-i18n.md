# §S-ERRMSG 后台错误消息三语登记（禁止裸 i18n 键回给用户）

背景（item 1086 · D-BE-1）：`ginutil.RespondError` 的第三个参数是消息 **key**，
经 `i18n.T(locale, key)` 翻成 `data.msg` 返回。`internal/i18n/messages.go` 查不到 key 时
`T()` **原样返回 key**（`internal/i18n/messages.go` 末尾 `return key`），
于是界面 toast 直接显示 `error.member_level_not_found` 这种裸键而不是人话。
扫描 `internal/` 全部非测试代码，共 **36 个** `error.*` / `compliance.error.*` key 三语全缺
（channelclient 6、memberlevel 13、siteconnection 6、reconciliation 4、compliance 2、通用 5）。

## 行为规格

凡 `internal/` 生产代码里出现的 `"error.*"` / `"compliance.error.*"` 字符串字面量，
必须在 `internal/i18n/messages.go` 的 **zh-CN / zh-TW / en-US 三个 locale 块**里都有登记。
三个 locale 的 key 集合必须完全相等（不出现某语言缺键）。

修法：补齐 36 键 × 3 语言 = 108 条登记，并加静态守卫防再漂移。

## 判据

### J1：静态守卫（主判据，不需要起服务）

命令：
```sh
go test ./internal/architecture/ -run TestUserVisibleErrorKeys -count=1
```
期望输出：`ok  	github.com/dujiao-next/internal/architecture`（退出码 0）。
失败判据：输出含 `error message keys not registered in internal/i18n/messages.go:`
且后跟 `  <key> missing in <locale>[, ...] — used by <file>` 行 = 有键漏登记。

守卫在 `internal/architecture/i18n_error_key_guard_test.go`。
它按 **key 前缀**扫 `internal/` 全部非测试 Go 文件的字符串字面量，
**不是**只匹配 `RespondError(...)` 调用点——因为部分 handler 用表驱动传键
（`rule.key` / `fallbackKey`，如 `internal/modules/order/transport/http/preview_handler.go:284`），
只扫字面量调用会漏。跳过 `internal/i18n`（登记表本身）与 `internal/architecture`（测试里的示例键）。

### J2：三 locale key 集合相等

命令：
```sh
python - <<'PY'
import re
src=open('internal/i18n/messages.go',encoding='utf-8').read()
b=re.split(r'(?m)^\t(Locale\w+): \{',src)
sets={b[i]:set(re.findall(r'"([a-z0-9_.]+)":\s*"',b[i+1])) for i in range(1,len(b),2)}
zh,tw,en=sets['LocaleZH'],sets['LocaleTW'],sets['LocaleEN']
print('counts',len(zh),len(tw),len(en));print('equal' if zh==tw==en else sorted(zh^tw|zh^en))
PY
```
期望输出：`counts <N> <N> <N>`（三数相等且 `N > 0`，不钉具体数字）后跟 `equal`。
失败判据：三个数不等、任一为 0，或输出差集（= 某语言缺键/多键）。

### J3：运行时抽查（需本地实例，见文末「验证环境」）

命令：
```sh
curl -s -X PUT http://127.0.0.1:8080/api/v1/admin/member-levels/999 \
  -H "Authorization: Bearer $ADMIN_TOKEN" -H 'X-Lang: zh-CN' \
  -H 'Content-Type: application/json' -d '{"name":{"zh-CN":"x"},"slug":"x","discount_rate":100}'
```
期望输出：`"msg":"会员等级不存在"`。
失败判据：`"msg":"error.member_level_not_found"` = 该键未登记（修复前的实际返回）。

## 变异证据（证明 J1 非空断言）

命令：
```sh
mkdir -p internal/modules/__probe__ && printf 'package probe\n\nvar rules = []struct{ key string }{{"error.probe_missing_key"}}\n' > internal/modules/__probe__/probe.go
go test ./internal/architecture/ -run TestUserVisibleErrorKeys -count=1; rc=$?
rm -rf internal/modules/__probe__
echo "exit=$rc"
```
实测输出：
```
--- FAIL: TestUserVisibleErrorKeysAreRegisteredInAllLocales
    error message keys not registered in internal/i18n/messages.go:
      error.probe_missing_key missing in en-US, zh-CN, zh-TW — used by internal/modules/__probe__/probe.go
exit=1
```
失败判据：若变异后 `exit=0`，说明守卫已失效（正则或切块逻辑坏了），必须修守卫而非改代码。

## 连带改动（不是可选）

`compliance.error.text_mismatch` 登记后，后端返回的是中文/英文句子，而不再是含 `text_mismatch`
的裸键。`frontend/admin/src/components/ComplianceAckDialog.vue` 原先靠
`msg.includes('text_mismatch')` 判定分支，登记后会落到兜底 `else`，与 `api/client` 已弹过的
服务端文案**叠成两条 toast**。故改为走仓库既有约定：`err.__notified` 为真表示 client 已弹过，
组件不再补弹（同 `ProductEditModal.vue` 的 `isNotifiedError`）。
`compliance_required_by_super_admin` 那条**保留**——它是 `response.Error` 直发、
`api/client.ts` 特意不弹 toast 的哨兵串，仍由组件补提示。

## 验证环境

本地实例（非生产）：`go build ./cmd/server` + `-mode all` :8080、SQLite 全新空库、
Redis 5.0.14.1 @6380、`X-Lang` 头控制语言。判据 J1/J2 不依赖实例，只有 J3 需要。

## 明确不做

- 不改任何 handler 逻辑、不改数据模型、不碰支付提交。
- 不把 `error.*` 改成 HTTP 状态码语义（信封 `status_code` 已承载业务码）。
- 不在 spec 里写生产现网读数。

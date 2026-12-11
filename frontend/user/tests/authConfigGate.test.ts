import test from 'node:test'
import assert from 'node:assert/strict'
import { resolveAuthConfigGate } from '../src/utils/authConfigGate.ts'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'

const localesDir = join(dirname(fileURLToPath(import.meta.url)), '..', 'src', 'i18n', 'locales')

// item 597 实测结论：
// - config 慢不会闪现（登录/找回路由的导航守卫会 await loadConfig，页面在 config 到位后才挂载）；
// - 真实缺陷是 config 请求失败时 config 停在 null，旧写法 `!== false` 判定为 true，入口一直显示。
// 以下断言把「未加载」与「已知开启/关闭」三态钉死。

test('config 未加载（pending）时不显示入口，也不给任何提示（还不知道结果）', () => {
  const gate = resolveAuthConfigGate({ configLoaded: false, configFailed: false, enabled: true })
  assert.equal(gate.showEntry, false)
  assert.equal(gate.hint, 'none')
  assert.equal(gate.canRetry, false)
})

test('config 请求失败时不显示入口，给可重试的加载失败提示', () => {
  const gate = resolveAuthConfigGate({ configLoaded: false, configFailed: true, enabled: true })
  assert.equal(gate.showEntry, false)
  assert.equal(gate.hint, 'configUnavailable')
  assert.equal(gate.canRetry, true)
})

test('config 已加载且邮箱验证开启时显示入口，无提示', () => {
  const gate = resolveAuthConfigGate({ configLoaded: true, configFailed: false, enabled: true })
  assert.equal(gate.showEntry, true)
  assert.equal(gate.hint, 'none')
  assert.equal(gate.canRetry, false)
})

test('config 已加载且邮箱验证关闭时不显示入口，提示依赖邮箱验证', () => {
  const gate = resolveAuthConfigGate({ configLoaded: true, configFailed: false, enabled: false })
  assert.equal(gate.showEntry, false)
  assert.equal(gate.hint, 'verificationOff')
  assert.equal(gate.canRetry, false)
})

test('失败态不复用「已关闭」文案：两个 hint 必须可区分', () => {
  const failed = resolveAuthConfigGate({ configLoaded: false, configFailed: true, enabled: true })
  const off = resolveAuthConfigGate({ configLoaded: true, configFailed: false, enabled: false })
  assert.notEqual(failed.hint, off.hint)
})

test('configError 优先于 configLoaded：失败即视为不可用并给重试', () => {
  // loadConfig 的 catch 只置 configError，config 仍为 null；但即便 config 有残留值，
  // 只要本次请求失败就应按「加载失败」处理，而不是拿旧值说「已开启/已关闭」。
  const gate = resolveAuthConfigGate({ configLoaded: true, configFailed: true, enabled: true })
  assert.equal(gate.showEntry, false)
  assert.equal(gate.hint, 'configUnavailable')
  assert.equal(gate.canRetry, true)
})

test('三语文案文件都包含重试与加载失败提示', () => {
  // 模板用 auth.common.retry / auth.login.forgotConfigUnavailable / auth.forgot.configUnavailable，
  // 任一语言缺键都会在界面上直接露出 key 名。
  for (const code of ['zh-CN', 'zh-TW', 'en-US']) {
    const dict = JSON.parse(readFileSync(join(localesDir, `${code}.json`), 'utf8'))
    for (const keyPath of [
      ['auth', 'common', 'retry'],
      ['auth', 'login', 'forgotConfigUnavailable'],
      ['auth', 'forgot', 'configUnavailable'],
    ]) {
      let node = dict
      for (const key of keyPath) node = node?.[key]
      assert.ok(typeof node === 'string' && node.trim() !== '', `${code} missing ${keyPath.join('.')}`)
    }
  }
})

test('回归：config 未到且未失败（守卫 await 中的等价初态）时入口也不渲染', () => {
  // 实测（item 597）：/auth/login、/auth/forgot 不在 BACKGROUND_CONFIG_ROUTES，
  // 导航守卫 await loadConfig() 后才挂载，所以首帧不存在「config 为 null」的可交互窗口。
  // 这里验证即便出现该初态，判定也默认拒绝，不会先闪出入口。
  const initial = resolveAuthConfigGate({ configLoaded: false, configFailed: false, enabled: true })
  assert.equal(initial.showEntry, false)
  assert.equal(initial.hint, 'none')
  assert.equal(initial.canRetry, false)
})

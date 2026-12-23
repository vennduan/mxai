import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { resolveRegistrationGate } from '../src/utils/registrationGate.ts'
import { resolveAuthConfigGate } from '../src/utils/authConfigGate.ts'

const projectDir = join(dirname(fileURLToPath(import.meta.url)), '..')
const localesDir = join(projectDir, 'src', 'i18n', 'locales')

// item 600：
// - 触发态是「config 接口失败」：stores/app.ts 的 catch 只置 configError，config 留在 null；
//   旧写法 `config?.registration_enabled !== false` 在失败态恒为 true ⇒ 注册表单照常渲染（乐观说谎）。
// - 但直接照搬 authConfigGate（item 597）的默认拒绝会变成悲观说谎（失败时播「注册已关闭」），
//   注册侧必须自己拆出第三态：unknown（骨架/不可点）+ failed（可重试提示）+ disabled（已关闭）。
//
// 断言全部走「症状链」：判定函数 → 状态 → 模板里实际渲染的那一段 → 段内的文案/表单/重试。
// 这样两条变异都能被打红：
//   变异 A：failed 与 pending 的优先序翻转 → 失败态不再出失败提示与重试；
//   变异 B：unknown（pending）被当成 enabled  → 注册页在 config 未到时直接渲染表单。

type GateState = 'pending' | 'failed' | 'disabled' | 'enabled'

/** 取模板里某个状态对应的那一段（v-if / v-else-if 链上的分支体） */
function branchBody(template: string, state: GateState): string {
  const markers: Array<{ state: GateState; token: string }> = [
    { state: 'pending', token: `registrationGate.state === 'pending'` },
    { state: 'failed', token: `registrationGate.state === 'failed'` },
    { state: 'disabled', token: `registrationGate.state === 'disabled'` },
  ]
  const ordered = markers
    .map((m) => ({ ...m, index: template.indexOf(m.token) }))
    .filter((m) => m.index >= 0)
    .sort((a, b) => a.index - b.index)
  const current = ordered.find((m) => m.state === state)
  assert.ok(current, `模板缺少 ${state} 分支`)
  const next = ordered.find((m) => m.index > current!.index)
  const end = next ? next.index : template.indexOf('<template v-else>', current.index)
  return template.slice(current.index, end === -1 ? template.length : end)
}

/** 表单分支：最后一个 v-else 之后到 </template> 结束 */
function formBody(template: string): string {
  const idx = template.indexOf('<template v-else>')
  assert.ok(idx >= 0, '模板缺少 enabled（v-else）分支')
  return template.slice(idx)
}

const registerTemplates = [
  ['classic', join(projectDir, 'src', 'views', 'auth', 'Register.vue')],
  ['vault', join(projectDir, 'src', 'templates', 'vault', 'auth', 'Register.vue')],
] as const

const loginTemplates = [
  ['classic', join(projectDir, 'src', 'views', 'auth', 'Login.vue')],
  ['vault', join(projectDir, 'src', 'templates', 'vault', 'auth', 'Login.vue')],
] as const

function readTemplate(file: string): string {
  const source = readFileSync(file, 'utf8')
  const template = source.match(/<template>([\s\S]*?)<\/template>\s*\n\s*\n\s*<script/)?.[1] ?? ''
  assert.ok(template, `${file} should have a template`)
  return template
}

test('config 未到达且未失败：中性，不渲染表单也不播任何开关结论', () => {
  const gate = resolveRegistrationGate({ configLoaded: false, configFailed: false, registrationEnabled: true })
  assert.equal(gate.state, 'pending')
  assert.equal(gate.showForm, false)
  assert.equal(gate.showDisabledNotice, false)
  assert.equal(gate.showLoadFailure, false)
  assert.equal(gate.canRetry, false)
})

test('config 接口失败：出可重试的失败提示，且不出现「已关闭注册」与注册表单', () => {
  const gate = resolveRegistrationGate({ configLoaded: false, configFailed: true, registrationEnabled: true })
  assert.equal(gate.state, 'failed')
  assert.equal(gate.showForm, false)
  assert.equal(gate.showDisabledNotice, false)
  assert.equal(gate.showLoadFailure, true)
  assert.equal(gate.canRetry, true)
})

test('config 到达且注册关闭：保留「本站已关闭注册」', () => {
  const gate = resolveRegistrationGate({ configLoaded: true, configFailed: false, registrationEnabled: false })
  assert.equal(gate.state, 'disabled')
  assert.equal(gate.showForm, false)
  assert.equal(gate.showDisabledNotice, true)
  assert.equal(gate.showLoadFailure, false)
  assert.equal(gate.canRetry, false)
})

test('config 到达且注册开放：渲染注册表单', () => {
  const gate = resolveRegistrationGate({ configLoaded: true, configFailed: false, registrationEnabled: true })
  assert.equal(gate.state, 'enabled')
  assert.equal(gate.showForm, true)
  assert.equal(gate.showDisabledNotice, false)
})

test('configError 优先于 configLoaded：失败即按失败处理，不拿旧值说「已开放/已关闭」', () => {
  const gate = resolveRegistrationGate({ configLoaded: true, configFailed: true, registrationEnabled: true })
  assert.equal(gate.state, 'failed')
  assert.equal(gate.showForm, false)
  assert.equal(gate.showDisabledNotice, false)
  assert.equal(gate.canRetry, true)
})

test('失败态与关闭态的判定必须可区分（两种说谎方向相反）', () => {
  const failed = resolveRegistrationGate({ configLoaded: false, configFailed: true, registrationEnabled: true })
  const disabled = resolveRegistrationGate({ configLoaded: true, configFailed: false, registrationEnabled: false })
  assert.notEqual(failed.state, disabled.state)
  assert.notEqual(failed.showDisabledNotice, disabled.showDisabledNotice)
})

test('三语文案补齐：注册侧专属失败/加载文案与重试键都存在', () => {
  // 失败态不复用 auth.login.forgotConfigUnavailable（语义绑密码重置），
  // 缺了注册侧专属键时界面会直接露出 key 名。
  for (const code of ['zh-CN', 'zh-TW', 'en-US']) {
    const dict = JSON.parse(readFileSync(join(localesDir, `${code}.json`), 'utf8'))
    for (const keyPath of [
      ['auth', 'register', 'configUnavailable'],
      ['auth', 'register', 'loadingConfig'],
      ['auth', 'register', 'registrationDisabled'],
      ['auth', 'common', 'retry'],
    ]) {
      let node = dict
      for (const key of keyPath) node = node?.[key]
      assert.ok(typeof node === 'string' && node.trim() !== '', `${code} missing ${keyPath.join('.')}`)
    }
    // 失败文案必须与「已关闭注册」文案不同，否则等于换个说法继续说谎
    assert.notEqual(dict.auth.register.configUnavailable, dict.auth.register.registrationDisabled)
  }
})

for (const [name, file] of registerTemplates) {
  test(`${name} 注册页：pending 走骨架分支（无表单、无结论文案）`, () => {
    // pending 的构造方式：stores/app.ts 的初值 config=null 且 configError=false，
    // 即 loadConfig 尚未返回的那一瞬（auth 路由守卫会 await loadConfig，正常到不了首帧）。
    const gate = resolveRegistrationGate({ configLoaded: false, configFailed: false, registrationEnabled: true })
    const body = branchBody(readTemplate(file), gate.state as GateState)

    assert.ok(body.includes('registration-pending'), `${name} pending 应渲染骨架分支`)
    assert.ok(!body.includes('<form'), `${name} pending 不应渲染注册表单`)
    assert.ok(!body.includes('auth.register.registrationDisabled'), `${name} pending 不应播「已关闭注册」`)
    assert.ok(!body.includes('auth.register.configUnavailable'), `${name} pending 不该谎称加载失败`)
  })

  test(`${name} 注册页：config 失败走失败分支（有提示与重试，无「已关闭注册」、无表单）`, () => {
    const gate = resolveRegistrationGate({ configLoaded: false, configFailed: true, registrationEnabled: true })
    const body = branchBody(readTemplate(file), gate.state as GateState)

    assert.ok(body.includes('registration-failed'), `${name} failed 应渲染失败分支`)
    assert.ok(body.includes('auth.register.configUnavailable'), `${name} failed 应展示注册侧失败文案`)
    assert.ok(body.includes('retryConfig'), `${name} failed 应提供重试入口`)
    assert.ok(!body.includes('auth.register.registrationDisabled'), `${name} failed 不应出现「已关闭注册」文案`)
    assert.ok(!body.includes('<form'), `${name} failed 不应渲染注册表单`)
  })

  test(`${name} 注册页：config 到达且关闭走关闭分支（现状文案保留，无表单）`, () => {
    const gate = resolveRegistrationGate({ configLoaded: true, configFailed: false, registrationEnabled: false })
    const body = branchBody(readTemplate(file), gate.state as GateState)

    assert.ok(body.includes('registration-disabled'), `${name} disabled 应渲染关闭分支`)
    assert.ok(body.includes('auth.register.registrationDisabled'), `${name} disabled 应保留现状文案`)
    assert.ok(!body.includes('<form'), `${name} disabled 不应渲染注册表单`)
  })

  test(`${name} 注册页：config 到达且开放才渲染注册表单`, () => {
    const gate = resolveRegistrationGate({ configLoaded: true, configFailed: false, registrationEnabled: true })
    const body = formBody(readTemplate(file))

    assert.equal(gate.state, 'enabled')
    assert.ok(body.includes('<form'), `${name} enabled 应渲染注册表单`)
    assert.ok(!body.includes('auth.register.registrationDisabled'), `${name} enabled 不应出现「已关闭注册」文案`)
  })
}

for (const [name, file] of loginTemplates) {
  test(`${name} 登录页：config 失败时没有指向 /auth/register 的可点注册入口，也不出现「已关闭注册」`, () => {
    const gate = resolveRegistrationGate({ configLoaded: false, configFailed: true, registrationEnabled: true })
    const template = readTemplate(file)

    // 登录页唯一的注册入口由 registrationEnabled 决定；失败态下它必须为 false（不渲染链接）。
    assert.equal(gate.showForm, false, `${name} 失败态不应给出注册入口`)
    const linkIndex = template.indexOf(':to="registerLink"')
    assert.ok(linkIndex >= 0, `${name} 应存在注册入口链接`)
    const gateIndex = template.lastIndexOf('v-if="registrationEnabled"', linkIndex)
    assert.ok(gateIndex >= 0, `${name} 注册入口链接应受 registrationEnabled 约束`)
    assert.equal(template.indexOf(':to="registerLink"', gateIndex), linkIndex)

    // 登录页任何时候都不该出现「注册已关闭」的说法
    assert.ok(!template.includes('auth.register.registrationDisabled'), `${name} 不应出现「已关闭注册」文案`)
  })

  test(`${name} 登录页：config 失败时由忘记密码那条提示承担恢复入口（文案 + 重试按钮）`, () => {
    // App.vue 的全局失败横幅不覆盖 /auth/*（条件含 BACKGROUND_CONFIG_ROUTES，auth 路由不在集合里），
    // 所以登录页失败态唯一的恢复 affordance 是忘记密码那条 configUnavailable 提示 + 重试。
    const forgotGate = resolveAuthConfigGate({
      configLoaded: false,
      configFailed: true,
      enabled: true,
    })
    assert.equal(forgotGate.hint, 'configUnavailable')
    assert.equal(forgotGate.canRetry, true)

    const template = readTemplate(file)
    assert.ok(template.includes('forgotConfigUnavailable'), `${name} 应展示忘记密码的配置失败提示`)
    assert.ok(template.includes('forgotEntryRetryable'), `${name} 应有重试按钮的显示条件`)
    assert.ok(template.includes('retryConfig'), `${name} 应接入重试动作`)
  })
}

test('注册相关的两个 composable 不再直接用乐观写法判定注册开关', () => {
  const optimistic = 'appStore.config?.registration_enabled !== false)'
  for (const file of ['src/composables/useLogin.ts', 'src/composables/useRegister.ts']) {
    const source = readFileSync(join(projectDir, file), 'utf8')
    assert.ok(
      !source.includes(`const registrationEnabled = computed(() => ${optimistic}`),
      `${file} 仍在用乐观写法判定注册开关`,
    )
    assert.ok(source.includes('resolveRegistrationGate'), `${file} 未接入三态判定`)
  }
})

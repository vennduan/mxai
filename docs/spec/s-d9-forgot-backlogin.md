# §S-D9 找回密码页「返回登录」入口唯一

背景（item 1086 · D9）：前台找回密码页 `/auth/forgot` 在**邮箱验证已关闭**（`verificationOff`）
与**站点配置不可用**（`configUnavailable`）两种提示态下，会渲染两个文字完全相同的「返回登录」
（`auth.forgot.backLogin`）：一份内嵌在 `<Alert>` 里，一份在页面底部无条件渲染。
classic（`views/auth/Forgot.vue`）与 vault（`templates/vault/auth/Forgot.vue`）两个模板同病。
顶部的「返回首页」（`auth.login.backHome`）是不同文案，不算重复。

## 行为规格

找回密码页三种渲染态下，指向 `/auth/login` 且文案为「返回登录」的链接**恰好 1 个**：
- 正常表单态：1（底部）。
- `verificationOff`：1（底部）——Alert 内不再放返回链接。
- `configUnavailable`：1（底部）——Alert 只留说明与（可选）重试按钮。

修法：删掉两处 Alert 内嵌的 `to="/auth/login"` router-link，保留底部那一份（所有状态下位置稳定）。

## 判据

### J1：每个模板只剩 1 个「返回登录」链接，且不在 `<Alert>` 内（守卫测试）
命令：
```sh
cd frontend/user && node --experimental-strip-types --test tests/forgotBackLoginDuplicate.test.ts
```
期望输出：退出码 0；用例 `D9: views/auth/Forgot.vue 只有一个「返回登录」链接且不在 Alert 内` 与 `D9: templates/vault/auth/Forgot.vue 只有一个「返回登录」链接且不在 Alert 内` 两条 `✔`，`fail 0`（**不写用例总数**——后续加用例会把写死的数字变成假判据）。
失败判据：任一用例红 —— 用例内断言 (1) `/auth/login` router-link 计数 == 1；(2) 该链接不落在任何 `<Alert>` 区间内。

### J2：源码层快速核对（coordinator 口径）
命令：
```sh
grep -c 'to="/auth/login"' frontend/user/src/views/auth/Forgot.vue
grep -c 'to="/auth/login"' frontend/user/src/templates/vault/auth/Forgot.vue
```
期望输出：两行都是 `1`。
失败判据：任一为 `0`（底部入口被误删）或 `≥2`（又塞回 Alert）。

## 变异证据（证明 J1 非空断言）
在 `views/auth/Forgot.vue` 的 `verificationOff` Alert 里塞回一条 `<router-link to="/auth/login">`
（还原修复前写法），跑 J1：
```
✖ D9: views/auth/Forgot.vue 只有一个「返回登录」链接且不在 Alert 内
  AssertionError [ERR_ASSERTION]: views/auth/Forgot.vue: 期望 1 个「返回登录」链接，实际 2 个（重复入口未被去除）
  2 !== 1
ℹ tests …   （与变异前一致，非文件级红；不写具体条数）
ℹ fail ≥1
```
失败判据：若变异后 `tests` 计数与变异前不一致（文件没跑起来），该变异证据无效。

## 修前 / 修后 DOM 证据
用 Vue 运行时编译器 + SSR 渲染真实 `<template>`（`router-link` 桩成 `<a :href>`），统计
href="/auth/login" 且文案含「返回登录」的 `<a>`：

BEFORE：
```
[classic] normal=1 (Alert 0 / 底部 1)  verificationOff=2 (Alert 1 / 底部 1)  configUnavailable=2 (Alert 1 / 底部 1)
[vault]   normal=1 (Alert 0 / 底部 1)  verificationOff=2 (Alert 1 / 底部 1)  configUnavailable=2 (Alert 1 / 底部 1)
```
AFTER：
```
[classic] normal=1 (Alert 0 / 底部 1)  verificationOff=1 (Alert 0 / 底部 1)  configUnavailable=1 (Alert 0 / 底部 1)
[vault]   normal=1 (Alert 0 / 底部 1)  verificationOff=1 (Alert 0 / 底部 1)  configUnavailable=1 (Alert 0 / 底部 1)
```

## 明确不做
- 不去掉顶部的「返回首页」入口（`auth.login.backHome`）：那是不同文案、不同目的（回首页），不在「重复的返回登录」缺陷范围内。
- 不改路由：`/auth/forgot` 的三态判定（`authConfigGate`）与导航守卫行为不动，本 § 只管「渲染几个返回登录链接」。
- 不改后端、不改 i18n 键：`auth.forgot.backLogin` 与底部链接保持不变，只是不再在 Alert 里重复渲染。
- 判据不依赖生产实例：全部为本地源码结构断言（J1/J2）与本地 SSR 渲染（证据段）。

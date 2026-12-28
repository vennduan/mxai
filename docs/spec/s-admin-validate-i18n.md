# §S-ADMINVALIDATE 后台表单校验提示跟随界面语言

背景（item 1086 · D-A1）：后台表单校验提示**硬编码英文**。
根因在 `frontend/admin/src/composables/useFormValidation.ts`：内置规则 `required` / `email`
的默认参数直接写死 `'This field is required'` / `'Invalid email'`，
且 `Banners.vue` / `Categories.vue` / `PostCategories.vue` / `Posts.vue` / `Users.vue`
五个页面在调用点又传了一遍英文字面量。界面切中文时提示仍是英文，违反 AGENTS.md 前端规则 1
（用户可见文案不得硬编码，三语同步）。

同文件另有一处实现 bug：`validateField()` **校验通过时也返回 `false`**
（末行 `return false` 应为 `return true`）。当前无调用方，但它是导出 API，语义必须对。

## 行为规格

1. `useFormValidation` 内置规则（`required`/`email`/`url`/`numeric`/`minLength`/`maxLength`/`min`/`max`）
   的**默认文案走 i18n `common.validation.*`**，三语齐全；在**校验时**取词（非模块加载时），
   故界面切语言即时生效。调用方显式传 `msg` 时仍以传入值为准（保留逃生口）。
2. `validateField(field, value)`：通过返回 `true`，失败返回 `false` 并写入 `errors[field]`。
3. 界面 `zh-CN` 时校验提示为简体中文，`en-US` 时为英文，不出现「界面中文 / 提示英文」混排。

## 判据

### J1：调用点不再硬编码英文

命令：
```sh
grep -rnE "rules\.(required|email)\('(This field is required|Invalid email|Slug is required|Name is required)'" frontend/admin/src | wc -l
```
期望输出：`0`。
失败判据：`> 0` = 仍有页面把英文串写死在调用点。

### J2：三语 validation 块与 24 条文案齐全

命令：
```sh
f=frontend/admin/src/i18n/index.ts
grep -c "validation: {" "$f"                       # 期望 3（每 locale 一个 validation 块）
for s in \
  "required: '此项为必填'" "required: '此項為必填'" "required: 'This field is required'" \
  "email: '邮箱格式不正确'" "email: '電郵格式不正確'" "email: 'Invalid email address'" \
  "url: '链接格式不正确'" "url: '連結格式不正確'" "url: 'Invalid URL'" \
  "numeric: '请输入数字'" "numeric: '請輸入數字'" "numeric: 'Must be a number'" \
  "minLength: '至少需要 {min} 个字符'" "minLength: '至少需要 {min} 個字元'" "minLength: 'Minimum {min} characters'" \
  "maxLength: '最多允许 {max} 个字符'" "maxLength: '最多允許 {max} 個字元'" "maxLength: 'Maximum {max} characters'" \
  "min: '不能小于 {min}'" "min: '不能小於 {min}'" "min: 'Must be at least {min}'" \
  "max: '不能大于 {max}'" "max: '不能大於 {max}'" "max: 'Must be at most {max}'"
do [ "$(grep -cF "$s" "$f")" -eq 1 ] || echo "MISSING: $s"; done
```
期望输出：第一行 `3`，循环内**无任何 MISSING 行**（8 键 × 3 语言 = 24 条各命中一次）。
失败判据：出现 `MISSING: <文案>` = 某键在某语言未登记。

### J3：单元测试锁死「随 locale 变化」+「validateField 返回值」

命令：
```sh
cd frontend/admin && pnpm exec vitest run src/composables/useFormValidation.test.ts
```
期望输出：退出码 0；`useFormValidation.test.ts` 的 4 条用例（required 默认文案跟随当前语言 / email·numeric·min·max·minLength·maxLength 已本地化 / validateField 通过返回 true、失败返回 false 并写入错误 / validate 行为不变）全 `✓`（**不写用例总数**）。
失败判据：任一用例红。用例覆盖：
- `required()` 在 zh-CN/zh-TW/en-US 分别返回 `此项为必填` / `此項為必填` / `This field is required`
- `email()`/`numeric()`/`min()`/`max()`/`minLength()`/`maxLength()` 的 zh-CN 文案
- `validateField` 通过返回 `true`、失败返回 `false` 且写入 `errors[field]`；无规则字段直接 `true`
- 显式传 `msg` 时优先用传入值

### J4：浏览器实测（需本地实例 :5174）

后台切 `zh-CN`，商品分类页「新增分类」→ 名称/Slug 留空 → 立即创建：
期望：字段下方两条红字 `此项为必填`，且**不发** `POST /admin/categories`（CDP Network 无该请求）。
失败判据：显示 `This field is required`。
切 `en-US` 重复：期望 `This field is required`。

## 变异证据（证明 J3 非空断言）

把 `useFormValidation.ts` 的 `required` 默认值改回 `'This field is required'` 常量（去掉 `t(...)`），跑 J3。
实测输出：
```
❯ src/composables/useFormValidation.test.ts (4 tests | 2 failed)
AssertionError: expected 'This field is required' to be '此项为必填' // Object.is equality
     12|     expect(rules.required()(null)).toBe('此项为必填')
```
失败判据：若改回常量后 J3 仍全绿，说明用例没真正断言 locale 切换，须补强。
（变异后已还原，`useFormValidation.ts` 回到 `t('common.validation.required')`。）

## 修前 / 修后（本地实例 :5174，zh-CN 界面，新增分类空提交）

BEFORE：`["This field is required","This field is required"]`
AFTER：`["此项为必填","此项为必填"]`；切 en-US 后：`["This field is required","This field is required"]`

## 明确不做

- 不改校验逻辑本身（哪些字段必填、正则不变），只改文案来源。
- 不改提交 / 落库。
- 不动 `rules.minLength(...)` 等已带参调用（它们本就传自定义 msg，行为不变）。

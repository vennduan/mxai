# §S-MANUALFORM 后台人工交付表单有引导（说明 / 一键示例 / 人话校验）

背景（item 1086 ③）：后台商品编辑里的 `manual_form_schema` 面板此前只有标题 + 一句 tip，
管理员不知道字段规则、怎么填、填错会怎样。后端把所有结构错误折叠成一个
`ErrSchemaInvalid`（HTTP 400 → `error.manual_form_schema_invalid`），界面只显示笼统的
「操作失败: …」，不说哪个字段错在哪。本 § 只加**前端引导**，不改后端契约 / 数据模型 / 接口。

## 行为规格

`fulfillment_type === 'manual'` 时，面板必须包含三件事：

1. **字段说明**：标题下常驻「怎么填」引导块（key 规则、必填、数字 min/max、文本 max_len/regex、
   choice 选项要求、填错会怎样）。
2. **一键示例**：`填入示例` 按钮，confirm 后把面板覆盖为 contact / platform / note 三字段
   （三语文案，与主人运营示例一致）；示例本身必须通过校验（填入后不会立刻变红）。
3. **人话校验**：前端复述后端 `parseManualFormSchema` 的结构规则（`validateManualFormFields`），
   逐字段输出带 index 的可读错误。触发时机 = 点过「填入示例」或尝试过保存（`manualFormTouched`）。
   有错误时**不发请求**：toast 汇总条数（`manualFormErrorSummary`），面板内按字段显示红字。
   仅在 `fulfillment_type === 'manual'` 时校验（其它交付提交时表单本就被清空）。

保留后端为唯一权威：前端只做「提前一步的人话提示」，后端仍会独立校验（§J4）。

## 判据

### J1：校验器 / 示例单测
命令：
```sh
cd frontend/admin && pnpm exec vitest run src/utils/manualFormSchema.test.ts
```
期望输出：退出码 0；`Test Files 1 passed`；`validateManualFormFields` 与 `buildManualFormExample` 两组用例全 `✓`（**不写用例总数**——后续加用例会把写死的数字变成假判据）。
失败判据：任何用例红。

### J2：示例本身通过校验（一键填入不立刻变红）
即 J1 中 `示例本身能通过校验（一键填入后不会立刻变红）`：
```ts
expect(validateManualFormFields(buildManualFormExample())).toEqual([])
```
期望输出：`pass`。失败判据：返回非空数组。

### J3：填错逐字段报人话错误（对照表）
| 输入 | 期望 msgKey |
| --- | --- |
| key 留空 | manualFormErrorKeyEmpty |
| key=`Receiver Name` | manualFormErrorKeyPattern |
| 两字段同 key | manualFormErrorKeyDuplicate（标第二个字段 index=1） |
| type=`date` | manualFormErrorTypeUnsupported |
| select 无选项 | manualFormErrorOptionsRequired |
| regex=`(a)\1` / `a(?=b)` / `/abc/x` | manualFormErrorRegexInvalid |
| number min=10 max=1 | manualFormErrorMinMaxOrder |
| max_len=`0` / `12.5` | manualFormErrorMaxLenInvalid |

即 J1 的对应 8 个用例。失败判据：msgKey 不匹配或 index 不归位。

### J4：接线守卫（引导/示例/拦截/三语文案真的接上）
命令：
```sh
cd frontend/admin && pnpm exec vitest run src/utils/manualFormGuideWiring.test.ts
```
期望输出：退出码 0；`Test Files 1 passed`；6 条接线用例（校验器 msgKey 三语齐备 / 引导文案键三语齐备 / 渲染引导块并绑定示例按钮 / 按字段显示人话错误且保存前拦截 / 一键示例覆盖三字段 / 校验器至少发出 8 种错误键）全 `✓`（**不写用例总数**）。
覆盖：校验器发出的每个 msgKey 在 zh-CN/zh-TW/en-US 三语都存在；ProductEditModal 渲染引导块 +
绑定 `fillManualFormExample`/`buildManualFormExample`；保存前拦截（`manualFormTouched=true` →
`if (manualFormIssues.length>0) return`）；示例为 contact/platform/note 且三语 label 齐。
失败判据：任一用例红。

### J5：渲染证据（真实面板片段 SSR）
用 Vue SSR 渲染 ProductEditModal 里 `fulfillment_type==='manual'` 面板片段，
对照 origin/main（修前）与工作树（修后），场景 ok（示例）/ bad（key=`Bad Key`+select 无选项）：

AFTER：
```
### MODE=ok issues=0
  含「怎么填」引导: true / 含「填入示例」按钮: true / 含错误汇总: false
### MODE=bad issues=2
  含「怎么填」引导: true / 含「填入示例」按钮: true / 含错误汇总: true
  渲染面板含字段红字「不合法」: true
  渲染面板含字段红字「必须填写」: true
```
BEFORE（origin/main）：
```
### MODE=ok issues=0
  含「怎么填」引导: false / 含「填入示例」按钮: false / 含错误汇总: false
### MODE=bad issues=2
  含「怎么填」引导: false / 含「填入示例」按钮: false / 含错误汇总: false
  渲染面板含字段红字「不合法」: false
  渲染面板含字段红字「必须填写」: false
```
失败判据：AFTER 任一为 false，或 BEFORE 任一为 true。

### J6：后端仍是权威（本 PR 不改后端）
命令：
```sh
go test ./internal/modules/catalog/product/manualform/
```
期望输出：`ok` 行（`ok  	github.com/dujiao-next/internal/modules/catalog/product/manualform`）+ 退出码 0（具体耗时随机器浮动，不写死）。
后端把所有结构错误折叠成 `ErrSchemaInvalid`（见 `admin_handler.go:334` → `error.manual_form_schema_invalid`），
这正是前端需要人话引导的原因；本 PR 不动它。
失败判据：红 ⇒ 后端行为被误改（本 PR 不该碰）。

## 变异证据（证明 J1–J3 非空断言）
删掉 `validateManualFormFields` 里的「key 重复」分支（`else if (seenKeys.has(key)) {…}`），
跑 J1：用例总数与变异前一致（不写具体数字），`key 重复报 keyDuplicate 且标在第二个字段上` 红：
```
FAIL src/utils/manualFormSchema.test.ts > validateManualFormFields > key 重复报 keyDuplicate 且标在第二个字段上
AssertionError: expected [] to have a length of 1 but got +0
- 1  + 0
  ❯ src/utils/manualFormSchema.test.ts:48:20
     46|       { ...base(), key: 'dup' },
     47|     ])
     48|     expect(issues).toHaveLength(1)
       |                    ^
ℹ Tests  1 failed | 24 passed (25)
```
（非文件级红：总数仍是 25，且看得见具体 assertion。）

## 明确不做
- 不改后端契约 / 数据模型 / 接口：不新增 per-field 错误码、不改 `error.manual_form_schema_invalid`。
  前端只做「提前一步的人话提示」复述，后端仍是唯一权威（J6）。若将来后端拆分错误码，
  可让本 § 的 J1 复用后端消息、删掉前端复述。
- 一键示例是**覆盖式**（confirm 后替换当前字段），不做追加，避免半套示例混进真实配置。
- `manualFormSchema.ts` 放在 `frontend/admin/src/utils/`（不在 i18n 硬编码守卫的扫描范围；
  示例里含三语 label 属数据而非界面 chrome，用户可见文案本体走 i18n 键，见 J4）。
- 判据不依赖生产实例：J1–J4 全本地测试，J5 为本地 SSR 渲染，J6 为本地后端包测试。

# §S-SRCSET 商品图 srcset 只消费显式档位表，无表不推导

背景（item 1086 收尾）：`image_variants` 上线后，前端 `getImageSrcSet` 仍保留「无表时按
原图后缀推导 `IMAGE_VARIANT_WIDTHS` 全部 14 档」的旧回落。但某档能否被服务端提供取决于
**原图真实像素宽度**：`imagevariant.RenderTierFormat` 对「目标宽度 ≥ 原图宽度」与「派生结果
不比原图小」一律返回 404（`ErrTierNotSmaller`）。前端只有 URL、拿不到宽度，因此不存在任何
固定宽度子集能保证服务端提供（连 64 都可能对一张极小图 404）。能承诺「服务端一定有这一档」的
唯一来源是后端 `varianttable.Provider` 按磁盘实档生成的显式表；而 provider 只在图**没有任何可服务
档位**时不产出该图表项。结论（代码层）：**无表时按后缀推导出的档位 URL 不满足「服务端一定
提供」这一契约**——只要原图宽度不大于该档，或该档派生不比原图小，服务端就返回 404。

## 行为规格

- `getImageSrcSet(path, table)`：
  - 命中显式表（有 ≥1 条合法档）⇒ srcset = 表内档位（`${url} ${width}w`，按宽度升序，URL 经 `getImageUrl` 绝对化）。
  - 无表 / 空表 / 表里没有这张图 / 表项 format 全非法 ⇒ **返回空串 `''`**，绝不按后缀推导任何档位。
- 组件（`useImageSrcSet.srcSetFor` / `ProductCard` / 详情页主图与缩略图 / Cart / Checkout）：
  - srcset 为空串时不给 `<img>` 设 `srcset`，浏览器直接用 `src`（原图）。
  - 详情页主图 `src`：有表用表里最宽一档（`getLargestImageVariantUrl`），无表回落**原图**，
    不再按后缀推 `1600` 档。

保留：`getImageVariantUrl` / `IMAGE_VARIANT_WIDTHS` 仍在 `image.ts`，但只作两用途——后端契约测试
核对前端镜像宽度集合、形态断言（升序 / 相邻比值 ≤ 1.5 / 覆盖展示宽度×DPR）；**不参与 srcset 生成**。

## 判据

### J1：无表 ⇒ srcset 空串（新断言，直接守回落路径）
命令：
```sh
cd frontend/user && node --experimental-strip-types --test tests/imageVariants.test.ts
```
期望输出：退出码 0，`fail 0`，且以下用例 `✔`（**不写用例总数**）：
- `无表时 srcset 为空串（不再推导 IMAGE_VARIANT_WIDTHS 里的 960/1280/1600 等）`
- `无表各情形均返回空串（不回落旧后缀推导）`
- `srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2）`

失败判据：上述任一用例红，或 `getImageSrcSet(url)`（url 为 `/uploads/....png`）返回非空串。

### J2：srcset ⊆ 表内 URL，且不含推导档 1280/1600
判据即 J1 中第三条用例内的两个断言：
```ts
for (const candidate of urlsInSrcset) assert.ok(tableUrls.has(candidate))       // 每条都来自表
for (const f of [1280, 1600]) assert.ok(!urlsInSrcset.some(u => u.includes(`uuid-${f}.`)))  // 无推导档
```
期望输出：退出码 0，`fail 0`（不写用例总数）。
失败判据：srcset 出现任何表外 URL（后缀推导产物）即红。

### J3：后端契约测试仍绿（前端未越界请求目录外宽度）
命令：
```sh
go test ./internal/shared/imagevariant/ -run TestFrontendRequestsOnlyCatalogWidths
```
期望输出：`ok ... imagevariant`（PASS）。
失败判据：红 ⇒ 前端镜像宽度集合与后端目录漂移。

### J4（变异，证明 J1/J2 非空断言）
把 `getImageSrcSet` 无表分支改回旧推导（`for (const width of IMAGE_VARIANT_WIDTHS) getImageVariantUrl(...)`），
跑 J1 命令，必须出现具体断言消息（非文件级红）：
```
✖ srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2）
  AssertionError: 无表时 srcset 必须是空串，不能回落 IMAGE_VARIANT_WIDTHS 推导
  + '...uuid-1280.png 1280w, ...uuid-1600.png 1600w'   ← 表里没有、被凭空推导出的档
  - ''
ℹ tests …   （与变异前一致，不写具体条数）
ℹ fail ≥1   （非文件级：用例计数不变）
```
失败判据：若变异后 `tests` 计数与变异前不一致（文件没跑起来），该变异证据无效，需改成能让具体断言红、计数不变的变异。

## 明确不做
- **不**「服务端补齐 960/1280/1600」：那要么改后端派生目录、要么放开「不放大 / 不比原图小」不变式，
  改动面大且违背档位省流量的设计；而「无表⇒空串」是前端单点、零后端契约改动的正确修。
- 不改后端契约 / 数据模型 / 接口：不把 `image_variants` 加进购物车 / 结算接口（那是契约变更，另议）。
  因此购物车 / 结算等**不带表**的上下文，本 § 后一律回落原图、不再有档位。
- 不改后端派生目录 `Widths`（64..1600 仍是后端上限，只是前端无表时不再据此凭空推导）。
- 允许功能代价：对**后端判定无任何可服务档位**的图（含 alpha 的极小图、不可派生格式、外部图），
  前端不再给 srcset，直接用原图。这是正确行为——过去那些推导 URL 不满足服务端契约、可能 404。
- 判据不依赖生产实例：J1/J2/J4 全部本地单测（`getImageSrcSet` 纯函数），J3 是本地 Go 契约测试，
  全程不向生产请求任何档位 URL（生产请求缺失档会触发惰性物化写盘，见 `uploadfs/handler.go`）。


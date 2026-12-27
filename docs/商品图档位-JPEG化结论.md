# 商品图档位：不透明 PNG 要不要出 JPEG 档（item 983 结论）

> 状态：**结论 + 可选方案**。本文件不改规则、不改数据模型，只把「现状为什么这样」和
> 「要改需要什么、代价多大」写清楚，供 983 立项决策。
> 关联：item 509（商品图尺寸适配）见 [商品图尺寸适配-验收测量方案.md](商品图尺寸适配-验收测量方案.md)。
>
> **本文所有数字的来源都标了**：
> 「离线」= 用仓库里的派生实现在本地算出来（可复跑）；
> 「此前读数」= 2026-12-27 现网只读探测的既有结果（不再补新观测）。

## 一句话结论

**在 983 单独立项、明确改掉 URL 契约之前，509 内不动规则。**

理由（离线 + 此前读数）：

- 现网 35 张商品图在 **DPR2/3 下 100% 回落原图**（此前读数：首屏图片字节 264KB → 579KB）；
- 但**补 PNG 档几乎不省**：480 档 PNG 与原图只差 ~5%（离线：github-copilot-sub 原图 39,831B →
  480 档 PNG 37,903B）；对前端的收益远小于「换格式」；
- **真正省的是 JPEG 档**（离线：同图 480 档 JPEG 21,048B，比原图少 47%；640 档也可用），
  768 及以上无论 PNG 还是 JPEG 都派生不出来（原图本身已压得够小）。

所以：**983 的价值高于 509 的存量补 PNG 档**，两者分开排期；
顺序按玉环裁定：**先裁 983，再定是否补 PNG 480 档**。

## 一、现状：为什么 `.png` 一律出 PNG 档

### 1.1 前端只认「原图 URL 的后缀」

前端从原图 URL 直接推导档位 URL，**不查数据库、不知道 alpha、不知道格式**：

- `frontend/user/src/utils/image.ts:111-134`（`getImageVariantUrl`）：`<base>-<width>.<ext>`，
  `ext` 直接沿用原图后缀；
- `frontend/user/src/utils/image.ts:140-151`（`getImageSrcSet`）：按 14 档宽度拼 srcset；
- 后缀白名单 `frontend/user/src/utils/image.ts:58`（`.jpg` / `.png`）。

### 1.2 后端必须让档位后缀与原图后缀一致

- `internal/shared/imagevariant/imagevariant.go:325-334`（`outputFormat`）：
  `.png` 源 → 一律 PNG 档；其余源 → 含 alpha 用 PNG，否则用 JPEG；
- 约束写在包注释里：`internal/shared/imagevariant/imagevariant.go:320-322`
  「规则必须让前端能从原图 URL 推导出档位 URL（前端不知道 alpha）」；
- 命名规则：`internal/shared/imagevariant/imagevariant.go:178-180`（`TierFilename`）。

**结论**：只要前端仍按后缀推导，`.png` 源就必须出 `.png` 档。
「不透明 PNG 出 JPEG 档」与「按后缀推导」二者只能留一个。

### 1.3 与「不比原图小不提供」的相互作用

- `internal/shared/imagevariant/imagevariant.go:57-60`（`tierIsSmaller`：派生字节必须 **严格小于** 原图字节）；
- 派生期：`internal/shared/imagevariant/imagevariant.go:245`（宽度 ≥ 原图宽度不派生）、`:252-255`（不比原图小不落盘）；
- 请求期：`internal/shared/imagevariant/imagevariant.go:283-294`（`RenderTier` 返回 `ErrTierNotSmaller`）、
  `internal/platform/http/uploadfs/handler.go:190-195`（该错误 → 404，前端回落原图）；
- 已存在的档位文件同样受这条规则约束：`internal/platform/http/uploadfs/handler.go:122-125` +
  `:214-233`（`tierNotSmallerThanOriginal`：档位字节 ≥ 原图字节 → 404）。

**这条规则是「先拒、不落盘」**：请求一个不存在的 640/768/1280 档位时，
后端派生出来发现不比原图小 → 直接 404，**不会写盘**
（此前读数：玉环 prod 只读 `ls`，490 次 GET 之后 640/768/1280 在盘上仍是 0 个）。

## 二、量化证据

### 2.1 样本

现网 `/api/v1/public/products` 的 35 个商品首图（路径 `/uploads/product/2026/12/*.png`）：
全部 **900×900、colortype 2（不透明）**，22,468–41,569 字节，合计 **1,198,805 B（1.14 MB）**，均值 34,251 B。
逐图逐档清单见 PR 描述（工具输出，可复跑）。

### 2.2 「离线」口径 = 仓库现成实现（`internal/shared/imagevariant`，面积平均缩放 + PNG/JPEG q82 编码）

| 档位宽度 | PNG 档（现行规则） | JPEG 档（983 假设） |
| --- | --- | --- |
| 64–384（8 档） | 280 档（35 张 × 8）合计 3,035,463 B（2.89 MB） | 280 档合计 1,650,231 B（1.57 MB） |
| 480 | **28/35 张**，953,695 B（0.91 MB） | 35 张全有，650,294 B（0.62 MB） |
| 640 | 0 张（派生后 ≥ 原图 → 不提供） | 35 张可用，合计 958,683 B（0.91 MB），单张 24,583–30,715 B |
| 768 / 960 / 1280 / 1600 | 0 张 | **0 张**（即使 JPEG 也不比原图小 → 仍不提供） |

单图示例（离线，slug 绑 URL）：

| slug | 原图 URL | 原图字节 | 480 PNG | 480 JPEG | 640 JPEG |
| --- | --- | --- | --- | --- | --- |
| github-copilot-sub | `/uploads/product/2026/12/de429158-ae46-4c9b-ba09-5d5e4accfbcf.png` | 39,831 | 37,903 | 21,048 | 30,715 |
| suno-sub | `/uploads/product/2026/12/18b3a9e0-7b57-42b0-a5bd-381b5db80a1c.png` | 28,078 | 26,784 | 16,966 | 24,583 |
| notion-business-account | `/uploads/product/2026/12/6adab6ab-d8eb-47e6-841a-1b57f1930767.png` | 28,904 | 不提供（28,904 → 派生后 ≥ 原图） | 17,274 | 25,399 |

**口径说明**：这里的数字来自仓库内的 Go 实现（`internal/shared/imagevariant` 的
`DeriveTiers` / `RenderTier`，缩放走 `internal/shared/imagevariant/scale.go:16` 的面积平均）。
玉环侧用 PIL 面积平均代理算法独立复算得到的是另一组数
（github-copilot-sub：PNG 480 = 26,709B、640 = 33,764B、768 = 39,411B；
JPEG 480 = 21,718B、640 = 32,498B、768 = 41,881B ≥ 原图、960 = 58,854B）。
**两套算法的字节不同（重采样与 PNG 编码器实现不同），但结论一致**：
「JPEG 可用到 640，768 及以上到头」。**以 main 的 Go 实现为准**
（它才是「真去派生会写出的字节」）；差异不影响任何结论。

### 2.3 「此前读数」= 现网 aeb1ddf 实况

| 事实 | 来源 |
| --- | --- |
| 前端包 `/assets/index-DrmRrD5u.js`（338,834 B）内含 14 档表 `64,96,…,1280,1600` | 此前读数（bundle 抓取） |
| `github-copilot-sub` 现存 `-240` = 15,105 B、`-288` = 19,393 B、`-384` = 27,332 B | 此前读数（URL 探测） |
| `suno-sub` 现存 `-240` = 10,148 B、`-288` = 12,797 B、`-384` = 18,120 B | 此前读数（URL 探测） |
| `notion-business-account` 现存 `-240` = 12,207 B、`-288` = 15,426 B、`-384` = 21,964 B | 此前读数（URL 探测） |
| `github-copilot-sub` 现存 `-480` = **45,538 B**（> 原图 39,831 B）、`-960` = 39,831 B（= 原图）、`-1600` = 39,831 B | 玉环 prod 只读 `ls` |
| 上传卷档位文件计数：480→45、960→43、1600→35、64/96/128/160/192/240/288/384 各 35 | 玉环 prod 只读 `ls` |
| DPR1 首屏图片字节 264,347 B；DPR2/3 首屏图片字节 579,512 B（回落原图） | 此前读数（浏览器 10 次采样） |

**据此可以确定**：`-480` 的 404 **不是缺文件**，而是**规则拒**——
盘上的 `-480`（45,538 B）比原图（39,831 B）大，被
`internal/platform/http/uploadfs/handler.go:122-125` 的「不比原图小不提供」判成 404。
这也说明：**「重新派生」能救回 480 档**（离线算出的新 480 档是 37,903 B < 39,831 B，规则放行），
但收益只有 ~5%（见 2.2）。

## 三、要「不透明 PNG 出 JPEG 档」需要什么（两条路，都超 509 范围）

### 方案 A：per-档位元数据（前端拿到格式）

前端不再靠后缀推导，而是拿到每个档位的真实 URL 与格式：

- 数据/接口侧：商品图片返回里增加档位清单（如 `variants: [{width, url, format}]`），
  或新增「档位清单」接口 → **数据模型 + API 契约变更**；
- 前端侧：`getImageSrcSet` 消费清单，`getImageVariantUrl` 的后缀推导退化为兜底；
- 后端侧：上传期把无 alpha 的 `.png` 源额外派生 JPEG 档（目录里多一套 `-<width>.jpg`）；
- 代价：API 响应变大、存储与缓存语义变化、前后端必须同时发版
  （旧前端拿不到清单仍按后缀推导，能继续工作，属兼容）。

### 方案 B：上传时把无 alpha 的 PNG 归一为 `.jpg`（只影响新上传）

- 后端上传期判定「PNG 且无 alpha」→ 存成 `.jpg`，原图与档位统一 JPEG；
- **只对新上传生效**：存量 35 张迁移 = 改原图文件 + 改商品记录里的图片路径 + 处理旧 URL 失效
  （属于商品数据变更，超出 509 的硬边界）；
- 代价：PNG → JPEG 有损，对**线稿/文字/细边缘**类图片（这批营销卡片正是这类）有可见损失；
  老链接要保留或做重定向。

### 成本对比

| | 收益 | 代价 | 风险 |
| --- | --- | --- | --- |
| 方案 A（档位清单） | 新旧图都能出 JPEG 档；按图选格式 | 接口/数据模型变更，前后端联动发版 | 中（面大，但不动存量数据） |
| 方案 B（归一为 jpg） | 实现最简，链路最短 | 存量迁移要动商品数据；PNG→JPEG 有损 | 高（迁移 + 画质） |
| 509 内的存量补 PNG 档 | DPR2 不再回落原图 | 首屏字节只省 ~5%（480 档 PNG） | 低 |
| 983 方案 A + 只给不透明 PNG 出 JPEG 档 | DPR2 首屏图片字节 579KB → 约 297KB（离线估算） | 同方案 A | 中 |

**建议**：

1. **509 内不改规则**：只交付「存量补档位」工具（默认 dry-run、纯离线、不写生产），
   并把「DPR2 的 480 档被规则拒」的事实与「陈旧档位」清单交给运维；
2. **983 走方案 A**（档位清单）：先解掉「前端不知道格式」这个根问题，
   再按图决定 PNG 还是 JPEG 档（可以只给无 alpha 的 PNG 出 JPEG 档）；
3. 方案 B 作为后续「上传归一」的独立项，单独评估画质与存量迁移。

## 四、复现方式（全部离线，不碰生产）

```bash
# 1) 逐图逐档体积估算（PNG 现行规则 vs JPEG 假设），只读本地目录
go run ./scripts/estimate-image-variant-sizes.go -dir <uploads 副本> -json sizes.json

# 2) 存量补档位 dry-run（纯离线：不发任何网络请求，有自检）
go run ./scripts/backfill-image-variants.go -dir <uploads 副本> -dry-run -json plan.json
```

> 两个脚本都不 import 网络包、不拼 URL；`backfill` 包有测试守住「零网络依赖」，
> 且传入 URL 会直接报错（生产档位 URL 是**惰性物化**的，请求不存在的档位会写盘）。

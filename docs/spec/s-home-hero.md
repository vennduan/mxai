# §S-HOMEHERO 首页改版：hero 建模动画 / 热门商品 5 位 / 全部商品（分类 × 平台筛选）+ 前台 logo 容器去边框去背景

背景：首页 card 模式（默认模板）的 hero 只在有 banner 时渲染，banner 为空时顶部直接是商品区；
「精选商品」固定取 15 条且没有筛选；前台 Navbar 的 `.theme-wordmark` logo 容器带边框、底色和角标。

本节规定改版后的可观察行为，判据全部为「命令 + 期望输出 + 失败判据」。

## 行为规格

### H1 hero 区始终渲染 + 建模动画画布

- 首页 card 模式（classic `frontend/user/src/views/Home.vue` 的 card 分支，默认；vault
  `frontend/user/src/templates/vault/Home.vue` 的卡片模式同步）顶部有 hero 区，**始终渲染**，
  不再依赖 banner 是否有内容。banner 存在时 hero 内仍展示 banner 图片、标题、副标题、CTA 与轮播控件；
  banner 为空时 hero 显示 `home.hero.*` 文案。
- hero 内含一个建模动画画布 `<canvas data-hero-scene>`，用**零依赖**原生 WebGL
  （`getContext('webgl2')` 或 `getContext('webgl')`，顶点/片元着色器与矩阵手写）绘制三维几何体，
  `requestAnimationFrame` 驱动；`devicePixelRatio` 适配。WebGL 不可用时降级为 2D Canvas
  （`getContext('2d')`）绘制旋转的线框，同样有帧循环。静态图 / 纯 CSS 动画不算。
- `prefers-reduced-motion: reduce` 时只画一帧静态画面，不启动帧循环。
- 组件卸载时 `cancelAnimationFrame` 并释放 GL 上下文（`WEBGL_lose_context.loseContext()`）。
- banner 文案覆盖在画布上方，渐变遮罩保证文字可读。

### H2 hero 文案走 i18n

hero 文案用 `home.hero.title` / `home.hero.subtitle` / `home.hero.cta`（以及既有的 `home.hero.badge`），
zh-CN / zh-TW / en-US 三语齐全，不写死中文。

### H3 「精选商品」→「热门商品」，恰好 5 位

- `home.featured.title` 三语改为 zh-CN「热门商品」/ zh-TW「熱門商品」/ en-US「Hot Products」；
  classic 与 vault 两处标题都吃这个键。
- 热门商品**恰好 5 位**：请求 `productAPI.list({ page: 1, page_size: 5 })`（或取 15 条后 `.slice(0, 5)`）；
  DOM 里热门区商品卡数量必须 == 5（接口返回多于 5 条也只展示 5 条）；**不足 5 条不补齐**
  （不出现骨架 / 占位卡）。加载骨架也是 5 格。

### H4 「全部商品」区 + 两组独立筛选维度（分类 × 平台）

热门商品下方（card 模式）是「全部商品」区：

- 顶部筛选条含**两组**独立维度：
  - 「分类」组：`全部分类` + `/api/v1/public/categories` 返回的每个一级类目（`parent_id` 为 0 / 空），
    名称走本地化；默认选中「全部分类」。点某分类后列表只显示该类目商品：调
    `productAPI.list({ page, page_size, category_id })` 服务端过滤；切回「全部分类」不带 `category_id`。
  - 「平台」组：`全部平台` + 平台值列表，平台值由商品 slug 前缀映射（见 H7 表）。选某平台后列表
    只显示该平台商品；切回「全部平台」不带平台条件。
- 两组可**组合**（分类 × 平台，结果为交集），任一维度单独生效也可；切换筛选时热门商品区不随之变化。
- 列表带分页（`PaginationNav`）。
- 平台筛选是**前端维度**：后端 `GET /api/v1/public/products` 没有平台参数，前端按
  `page_size` 上限 200（`internal/platform/http/ginutil/pagination.go` `NormalizePagination`）
  拉取当前分类下的全量商品，按 `platformOfSlug(slug)` 过滤后**再**分页。
  数据规模假设：单分类下商品数 ≤ 200（现网 3 个一级类目共 35 条商品，每类最多 18 条）。
  超过 200 条时平台筛选只覆盖前 200 条——届时需要后端平台参数，**本次不改后端接口**。

### H5 失败 / 空态三态

- 接口失败显示「加载失败 + 重试」（`products.loadFailed` / `products.retry`），**不得**显示成「暂无商品」。
- 选中的筛选组合无商品时显示空态 + 「清除筛选」按钮（`products.emptyFiltered` / `products.clearFilters`）。

### H6 list 模式不变

`templateMode === 'list'` 的首页（classic）保持既有 `CategorySidebar + ProductFilterBar + 分组列表 + 分页`，
行为不变。

### H7 平台维度映射表（按商品 slug 前缀，最长前缀优先）

| slug 前缀 | 平台值（zh-CN / zh-TW / en-US） |
| --- | --- |
| `github-copilot-` | GitHub Copilot / GitHub Copilot / GitHub Copilot |
| `chatgpt-` | ChatGPT / ChatGPT / ChatGPT |
| `claude-` | Claude / Claude / Claude |
| `gemini-` | Gemini / Gemini / Gemini |
| `grok-` | Grok / Grok / Grok |
| `suno-` | Suno / Suno / Suno |
| `cursor-` | Cursor / Cursor / Cursor |
| `perplexity-` | Perplexity / Perplexity / Perplexity |
| `midjourney-` | Midjourney / Midjourney / Midjourney |
| `poe-` | Poe / Poe / Poe |
| `notion-` | Notion / Notion / Notion |
| `deepseek-` | DeepSeek / DeepSeek / DeepSeek |
| `openai-` | OpenAI / OpenAI / OpenAI |
| `codex-` | OpenAI / OpenAI / OpenAI |

- 纯函数 `platformOfSlug(slug)`（`frontend/user/src/utils/platformFacet.ts`）：按上表**最长前缀优先**匹配，
  返回平台 key；未命中任何前缀返回 `null` → 不归任何平台（「全部平台」下照常显示，平台组里不新增「其他」项）。
- 现网 35 条商品 slug 全部命中上表（逐条写在 `frontend/user/tests/homeHero.test.ts` 的 `LIVE_SLUGS` 常量里）：

  `github-copilot-sub` `suno-sub` `notion-business-account` `poe-sub` `suno-account` `cursor-pro-sub`
  `grok-account` `perplexity-pro-sub` `codex-credit` `gemini-basic-account` `midjourney-sub`
  `deepseek-api-50` `gemini-pro-account` `grok-premium-sub` `gemini-api-20` `claude-shared-account`
  `gemini-advanced-sub` `claude-api-50` `claude-max5x-account` `claude-max20x-sub` `claude-api-20`
  `claude-pro-account` `claude-max5x-sub` `openai-api-100` `chatgpt-team-account` `claude-pro-sub`
  `openai-api-50` `chatgpt-basic-account` `chatgpt-go-sub` `openai-api-20` `chatgpt-pro-account`
  `chatgpt-pro-sub` `openai-api-5` `chatgpt-plus-account` `chatgpt-plus-sub`
- 现有三类类目（`ai-topup` / `ai-accounts` / `api-credit`）保持不动；不新建生产类目、不改生产数据。
  「平台」不是 DB 类目，是前端筛选维度。

### H8 前台 Navbar logo 容器 `.theme-wordmark`

- 无边框（computed `border-*-width` 四边 `0px`）、无背景色（`background-color: rgba(0, 0, 0, 0)`）、
  无 `::before` 角标（`content: none`）、hover 不出边框不出 `box-shadow`。
- 文字与 logo 图照常显示、点击仍回首页；`:focus-visible` 键盘可达性保留（outline / ring 允许）。

## 判据（命令 + 期望输出 + 失败判据）

### J1 热门 5 位

命令：
```sh
cd frontend/user && pnpm test
```
期望输出：退出码 0；`homeHero.test.ts` 中「热门商品恰好 5 位」用例通过。
该用例断言：`views/Home.vue`（classic）与 `templates/vault/Home.vue` 的热门商品渲染源是
`page_size: 5`（或 `.slice(0, 5)`），骨架 `v-for="i in 5"`，且 i18n 三语 `home.featured.title` 为
热门商品 / 熱門商品 / Hot Products。
失败判据：出现旧值「精选商品」（`home.featured.title`）或渲染源 > 5。

### J2 hero 建模动画

静态（同 `homeHero.test.ts`）：`views/Home.vue` 模板含 `<canvas` 且带 `data-hero-scene`，
`components/HeroScene.vue` 含 `requestAnimationFrame`、`getContext('webgl2')`/`getContext('webgl')`
与 2D 降级、`cancelAnimationFrame`、`loseContext`。

运行时（本地实例，见文末「验证环境」）：CDP `Runtime.evaluate`
`document.querySelector('canvas[data-hero-scene]').toDataURL()` 间隔 ≥300ms 取两次**不相等**（动画在动），
且 `canvas.width > 0`。
失败判据：两次相同 = 静态图；无 canvas = 未做。

### J3 全部商品 + 分类筛选

静态（同 `homeHero.test.ts`）：`views/Home.vue` 含分类筛选状态与「全部分类」项（`home.allProducts.allCategories`），
`productAPI.list` 调用带 `category_id`。

运行时（本地实例）：点某分类后，网络序列出现 `GET /api/v1/public/products?...category_id=<id>`，
且 DOM 商品卡链接 slug 集合 ⊆ 该分类 slug 集合。
失败判据：点击后无 `category_id` 请求，或列表仍含其他分类商品。

### J4 平台维度映射

命令：
```sh
cd frontend/user && pnpm test
```
期望输出：退出码 0；`homeHero.test.ts` 中「平台映射」用例通过。
该用例断言：上表 14 个前缀各映射到对应平台 key；`codex-credit` → OpenAI；35 个现网 slug 全部有平台值；
未知前缀返回 `null`；最长前缀优先（`github-copilot-` 不被其他前缀误伤）。
失败判据：任一前缀映射错、任一现网 slug 为 `null`、未知前缀有值。

### J5 平台筛选可用

运行时（本地实例）：点某平台值后 DOM 商品卡 slug 集合 == 该平台 slug 集合（按映射表计算）；
「全部平台」恢复全部；与分类组合后为交集。
失败判据：点击后集合不符或无法组合。

### J6 logo 容器

命令：
```sh
grep -n "theme-wordmark" frontend/user/src/style.css
```
期望输出：`.theme-wordmark` 规则块内不得出现 `border`（含 `@apply ... border`）、`background-color`、
`::before`、`box-shadow`。
运行时（本地实例，CDP `getComputedStyle`）：`borderTopWidth/RightWidth/BottomWidth/LeftWidth` 全为 `0px`，
`backgroundColor` 为 `rgba(0, 0, 0, 0)`，`getComputedStyle(el,'::before').content` 为 `none`，
hover 态下 border-width 仍为 `0px`。
失败判据：任一非 0 / 非透明 / `::before` 有 content。

### J7 构建

命令：
```sh
cd frontend/user && pnpm test && pnpm build
```
期望输出：两条命令退出码均为 0（`vue-tsc -b && vite build`）。

### J8 失败路径三格

运行时（本地实例）：
- 接口失败 → 全部商品区显示「加载失败 + 重试」（`products.loadFailed`），不是「暂无商品」；
- 无商品 → 空态（`products.empty` / `products.emptyFiltered`）；
- banner 为空 → hero 仍渲染（`canvas[data-hero-scene]` 在）。

失败判据：失败态显示成空态，或 banner 为空时 hero 消失。

## 验证环境

本地实例（非生产）：`go build ./cmd/server` + `-mode all` :8081、SQLite 新库、Redis 5+、
`frontend/user` vite dev；CDP（ego-lite / chrome --remote-debugging）在首页取读数。
J1 / J4 / J7 不依赖实例。

## 明确不做

- 不引新依赖（含 three / gsap 等动画库），`package.json` / lock 不变。
- 不改后端契约 / 接口 / 数据模型，不跑迁移。
- 不写生产数据（不新建类目、不改商品挂接），不在 spec 里写生产现网读数。
- 不按厂商 / 平台重组现有三类类目（平台只是前端筛选维度）。
- 不碰 `templateMode === 'list'` 的既有行为。

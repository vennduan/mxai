# §S-LEGAL 法律页 / 公告 / 博客入口层核对

背景（item 1086 · ④）：前台的法律页（`/about` `/terms` `/privacy`）、公告（`/notice`）与博客（`/blog`）
有多个入口来源（顶栏主导航、移动端「更多」抽屉、首页板块、页脚、注册页、404 页、列表页跳转）。
本节只管**入口层**：路由是否存在、入口是否指得到、有没有死链、两个模板（classic / vault）的入口集合是否一致。
**法律文案本身（about / terms / privacy 的正文）不在本节范围内**，正文由后台「站点配置」下发。

## 入口清单（核对基线）

classic 模板（`frontend/user/src/`）：

| # | 入口位置 | 代码位置 | 指向 |
| --- | --- | --- | --- |
| 1 | 顶栏主导航（桌面 ≥lg） | `components/Navbar.vue` → `composables/useNavConfig.ts` `builtinNavDefs` | `/blog` `/notice` `/about` |
| 2 | 顶栏「更多」抽屉（移动端） | `components/Navbar.vue` → `useNavConfig` `secondaryNavItems` | `/blog` `/notice` `/about` |
| 3 | 首页「最新」板块右上 | `views/Home.vue` | `/blog` `/notice`（受 `nav_config.builtin` 开关） |
| 4 | 页脚「快速链接」列 | `components/Footer.vue` `quickLinks` | `/` `/products` `/notice` `/blog` `/about` |
| 5 | 页脚版权行 | `components/Footer.vue` | `/privacy` `/terms` |
| 6 | 注册页协议勾选区 | `views/auth/Register.vue` | `/privacy` `/terms` |
| 7 | 404 页快捷入口 | `views/NotFound.vue` | `/notice` `/blog` |
| 8 | 博客列表「返回」 | `views/BlogDetail.vue` | `/blog` |
| 9 | 公告列表点击 | `views/Notice.vue` → `composables/usePostList.ts` `goToPost` | `/blog/:slug` |

vault 模板（`frontend/user/src/templates/vault/`）：

| # | 入口位置 | 代码位置 | 指向 |
| --- | --- | --- | --- |
| 10 | 顶栏导航 | `layout/VaultLayout.vue` | `/notice` `/blog` `/about`（受开关） |
| 11 | 顶栏「更多」菜单 | `layout/VaultLayout.vue` `menuItems` | `useNavConfig` 同源 |
| 12 | 页脚「商城」列 | `layout/VaultLayout.vue` | `/products` `/notice` `/blog` `/me` |
| 13 | 页脚「支持」列 | `layout/VaultLayout.vue` | `/about` `/guest/orders` |
| 14 | 页脚「法律」列 | `layout/VaultLayout.vue` | `/terms` `/privacy` |
| 15 | 注册页协议勾选区 | `auth/Register.vue` | `/privacy` `/terms` |
| 16 | 404 页快捷入口 | `NotFound.vue` | `/notice` `/blog` |
| 17 | 博客详情「返回」 | `BlogDetail.vue` | `/blog` |
| 18 | 公告列表点击 | `Notice.vue` → 共用 `usePostList` | `/blog/:slug` |

路由定义：`router/index.ts` —— `/about` `about`、`/terms` `terms`、`/privacy` `privacy`、`/notice` `notice`、
`/blog` `blog`、`/blog/:slug` `blog-detail`。**没有 `/notice/:slug`**：公告详情与博客详情共用 `/blog/:slug`
（后端 sitemap 同口径，见 `internal/modules/sitemap/application/service.go`）。

## 本轮改了什么

- **classic 页脚「快速链接」补上 `/notice`**（`components/Footer.vue`）。
  改前：classic 页脚只有 `/blog` `/about`，`/notice` 只出现在顶栏主导航（桌面 ≥lg 可见）与移动端「更多」抽屉里；
  vault 页脚「商城」列本来就有 `/notice`。改后两套模板页脚入口集合一致，且经典模板在移动端也有常驻公告入口。
  开关语义与 `/blog`、`/about` 保持一致：`nav_config.builtin.notice === false` 时同样不显示。

## 判据

### J1：入口层守卫（路由解析 + 源码扫描）

命令：

```sh
cd frontend/user && node --experimental-strip-types --test tests/legalEntryLinks.test.ts
```

期望输出：

```
✔ §S-LEGAL: 法律/公告/博客路由存在，且不是 not-found 兜底
✔ §S-LEGAL: 前台所有静态入口都解析到真实路由（无死链）
✔ §S-LEGAL: 每个法律/公告/博客页面至少有一个站内入口（不可指不到）
✔ §S-LEGAL: classic 与 vault 两套模板的页脚入口集合一致
ℹ tests 4
ℹ pass 4
ℹ fail 0
```

失败判据：任一用例红。用例内容：

1. `/about` `/terms` `/privacy` `/notice` `/blog` 经 **真实 router**（`src/router/index.ts` 的 `router.resolve`）
   解析后不得落到 `not-found`，且路由名必须分别是 `about` `terms` `privacy` `notice` `blog`；
   公告详情 `/blog/<slug>` 必须落在 `blog-detail`。
2. 前台所有静态入口目标（模板里的 `to="/xxx"` 与导航配置里的 `path: '/xxx'`）都必须解析到真实路由 —— 死链即红。
3. `/about` `/terms` `/privacy` `/notice` `/blog` 每个都至少有一个站内入口 —— 页面存在但指不到即红。
4. classic 页脚（`components/Footer.vue`）与 vault 页脚（`templates/vault/layout/VaultLayout.vue`）
   必须各自包含这 5 条路径 —— 改一个模板忘了另一个即红。

### J2：本地实例实跑（路由 200 + 渲染结果不是 404 兜底）

本地实例：后端 `-mode api`（sqlite，端口 18080，`queue.enabled=false`）+ 前端 dev server（端口 15173，
代理指向 18080）。**不连生产**，数据为本地 sqlite（见「本地实例怎么起」）。

先看 HTTP 状态码（SPA 兜底，任何路径都返回 index.html，所以 200 只是必要条件）：

```sh
for p in /about /terms /privacy /notice /blog /blog/local-notice-1 /nonexistent; do
  printf '%-24s ' "$p"
  curl -s -o /dev/null -w '%{http_code}\n' "http://127.0.0.1:15173$p"
done
```

期望输出：7 行全部 `200`（含 `/nonexistent`——它由前端 404 页接管，不是后端 404）。

再验渲染结果（headless 浏览器取 DOM，看 `<title>` 是目标页、且不含 404 页文案「页面不存在」）：

```sh
EDGE="/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe"   # macOS/Linux 换 chromium，参数相同
check() {  # $1=路径 $2=期望标题前缀
  "$EDGE" --headless=new --disable-gpu --virtual-time-budget=9000 --dump-dom "http://127.0.0.1:15173$1" > /tmp/dom.html
  if grep -q "<title>$2 - " /tmp/dom.html && ! grep -q "页面不存在" /tmp/dom.html; then
    echo "OK   $1"
  else
    echo "FAIL $1"
  fi
}
check /about 关于
check /terms 服务条款
check /privacy 隐私政策
check /notice 公告
check /blog 博客
```

期望输出：

```
OK   /about
OK   /terms
OK   /privacy
OK   /notice
OK   /blog
```

失败判据：任一行 `FAIL`（路由落到 404 兜底页、或页面标题不是目标页）。
对照组：把 `check /about 关于` 换成 `check /nope-404 关于`，必须输出 `FAIL /nope-404`
（证明判据真的能分辨 404 兜底页，而不是恒真）。

### J3：源码层快速核对（coordinator 口径）

命令：

```sh
grep -c "path: '/notice'" frontend/user/src/components/Footer.vue
grep -c "path: '/blog'"   frontend/user/src/components/Footer.vue
grep -c "path: '/about'"  frontend/user/src/components/Footer.vue
grep -c 'to="/terms"'      frontend/user/src/components/Footer.vue
grep -c 'to="/privacy"'    frontend/user/src/components/Footer.vue
grep -c 'to="/terms"'      frontend/user/src/templates/vault/layout/VaultLayout.vue
grep -c 'to="/privacy"'    frontend/user/src/templates/vault/layout/VaultLayout.vue
grep -c 'to="/notice"'     frontend/user/src/templates/vault/layout/VaultLayout.vue
grep -c 'to="/blog"'       frontend/user/src/templates/vault/layout/VaultLayout.vue
grep -c 'to="/about"'      frontend/user/src/templates/vault/layout/VaultLayout.vue
```

期望输出：10 行全部 `1`。
失败判据：任一为 `0`（入口被删）或 `≥2`（同一入口重复渲染）。

## 变异证据（证明 J1 非空断言）

变异 A：把 classic 页脚的 `/notice` 入口删掉（还原修复前写法），跑 J1：

```
✖ §S-LEGAL: classic 与 vault 两套模板的页脚入口集合一致
  AssertionError [ERR_ASSERTION]: classic 页脚（components/Footer.vue）缺少 /notice 入口
ℹ tests 4
ℹ pass 3
ℹ fail 1
```

变异 B：把 classic 页脚的 `to="/privacy"` 改成 `to="/privcy"`（制造死链），跑 J1：

```
✖ §S-LEGAL: 前台所有静态入口都解析到真实路由（无死链）
  AssertionError [ERR_ASSERTION]: 死链：/privcy（出现在 components/Footer.vue）落到 not-found 兜底
✖ §S-LEGAL: classic 与 vault 两套模板的页脚入口集合一致
ℹ tests 4
ℹ pass 2
ℹ fail 2
```

两次变异后 `tests` 计数不变（文件确实跑起来了），失败来自断言而不是文件级错误。

## 本地实例怎么起（可复现）

```sh
# 1) 后端（不进仓库，配置与数据都放在临时目录）
mkdir -p /tmp/mxai-legal-run && cd /tmp/mxai-legal-run
#    config.yml：sqlite(dsn ./db/legal.db)、server.port 18080、queue.enabled=false、redis.enabled=false、
#    bootstrap.default_admin_username/password 固定本地账号
go build -o /tmp/mxai-legal.exe ./cmd/server      # 在仓库根目录执行
/tmp/mxai-legal.exe -mode api

# 2) 前端 dev server（端口 15173，代理改指本地后端 18080）
cd frontend/user && pnpm install
npx vite --host 127.0.0.1 --port 15173            # 默认代理指向 8080，需要覆盖时用临时 vite 配置
```

本地数据：全新 sqlite；`site_config` 里写入 `legal.terms` / `legal.privacy` / `about` / `contact` 样例正文
（用于确认页面确实渲染出正文而不是空壳），并建 1 条公告（`local-notice-1`）与 1 篇博客（`local-blog-1`）。
**不涉及生产库、生产数据、迁移。**

## 明确不做（本节范围外）

- 不改法律文案（about / terms / privacy 正文由后台「站点配置」下发）。
- 不新增 `/notice/:slug` 路由：公告详情与博客详情共用 `/blog/:slug`，前后端与 sitemap 口径一致。
- 不改后端契约 / 数据模型 / sitemap 生成逻辑。

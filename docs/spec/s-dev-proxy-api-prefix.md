# §S-DEVPROXY dev 代理只吃 `/api` 与 `/api/`，不误吞 SPA 路由

背景（item 1086 · D-A3）：dev 下直接访问（或刷新）后台 `/api-credentials`（API 凭证页），
拿到的是后端纯文本 `404 page not found`，而不是 SPA。

根因：两个 `vite.config.ts` 的 `server.proxy` 用**裸字符串键** `'/api'`。
Vite 字符串代理键是**前缀匹配**，于是任何以 `api` 开头的路径都被转给后端——
包括后台自身的 SPA 路由 `/api-credentials`。

> **生产不受影响**：后端保留前缀判定是 `p == r || strings.HasPrefix(p, r+"/")`
> （`internal/web/handler.go` `isReservedPath`），`/api-credentials` 不匹配 `/api`，会正常回退 SPA。
> 本 § 只约束 dev 代理配置，要求 dev 与 prod 行为一致。

## 行为规格

两个前端 `vite.config.ts` 的 dev `server.proxy` 里，API 代理的**匹配键**必须是正则
`'^/api(/|$)'`（只吃 `/api` 本身与 `/api/` 子路径），不能用裸字符串 `'/api'`。

`/uploads`、`/sitemap.xml`、`/robots.txt` 三个键保持原样——它们本身就是完整前缀，
后台没有以 `uploads` / `sitemap` / `robots` 开头的路由，不会冲突。

## 判据

### J1：静态代理键

命令：
```sh
grep -cF "'^/api(/|$)'" frontend/admin/vite.config.ts frontend/user/vite.config.ts
grep -nE "^\s+'/api':" frontend/admin/vite.config.ts frontend/user/vite.config.ts
```
期望输出：第一条两行均为 `1`；第二条**无输出**（rc=1）。
失败判据：第二条出现 `'/api':` = 裸前缀键回归。

### J2：运行时（需 `pnpm run dev` 起后台 :5174，见文末）

命令：
```sh
curl -s http://127.0.0.1:5174/api-credentials | head -c 15
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:5174/api/v1/public/config
```
期望输出：第 1 条 `<!doctype html>`（返回 SPA 入口）；第 2 条 `200`（真实 API 仍被代理）。
失败判据：第 1 条返回 `404 page not found` = 代理键又变回裸 `/api`。

## 修前 / 修后（本地实例 :5174）

BEFORE：
```
$ curl -s http://127.0.0.1:5174/api-credentials
404 page not found        ← 后端文本
```
AFTER：
```
$ curl -s http://127.0.0.1:5174/api-credentials | head -c 15
<!doctype html>           ← SPA 入口
$ curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:5174/api/v1/public/config
200
```

## 验证环境

`cd frontend/admin && pnpm run dev`（:5174），后端在 :8080（或本地实例任意端口，
只要 vite 起来即可；`/api-credentials` 是否返回 SPA 与后端端口无关，只取决于代理键匹配）。

## 明确不做

- 只动 dev `server.proxy` 配置，不改后端保留前缀逻辑、不改路由表、不改构建产物路径。
- 不改 `changeOrigin`（user 侧必须 `false` 以保留分销商子域名 Host，admin 侧 `true`，各自维持）。

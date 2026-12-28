# §S-ADMIN404 后台未匹配路由显示 404 页，不空白

背景（item 1086 · D-A2）：后台 SPA（`frontend/admin`）路由表**没有 catch-all**。
直接访问拼错的地址（或点失效书签）时 `router-view` 匹配不到组件，整页渲染成**空白**——
用户无从区分「页面坏了」和「我没权限」。

实测（本地实例 :5174，已登录）：
```
访问 /definitely-not-a-route
→ document.body.innerText === ""
→ #app innerHTML 仅剩 243 字节空壳
```

> 与 `/forbidden` 的区别：`/forbidden` 是**已登录但缺权限**（守卫按 `meta.permission` 判定后跳转）；
> 本 § 管的是**路由根本不存在**。两者语义不同，不可互相顶替。

## 行为规格

后台路由表必须有一条 catch-all（`path: ':pathMatch(.*)*'`），未匹配任何已定义路由时
渲染「页面不存在」提示页（`views/NotFound.vue`），带「返回上一页 / 返回首页」两个动作，
文案随界面语言三语切换。catch-all 放在 `AdminLayout` 的 children 末尾，
故 404 页**仍带侧栏与顶栏**（与 `/forbidden` 一致），让误入地址的管理员仍能从侧栏回到正常页面。

## 判据

### J1：路由表存在 catch-all

命令：
```sh
grep -c "path: ':pathMatch(.*)*'" frontend/admin/src/router/index.ts
```
期望输出：`1`。
失败判据：`0` = 无兜底路由。

### J2：兜底指向 NotFound 视图且该视图三语

命令：
```sh
grep -A2 "path: ':pathMatch(.*)*'" frontend/admin/src/router/index.ts | grep -c "NotFound.vue"
for s in "页面不存在" "頁面不存在" "Page Not Found"; do echo -n "$s "; grep -cF "$s" frontend/admin/src/views/NotFound.vue; done
```
期望输出：第一行 `1`；随后三行均为 `1`。
失败判据：任一行 `0` = 兜底没接到视图，或视图缺某语言。

### J3：运行时（需本地实例 :5174，已登录）

访问 `http://127.0.0.1:5174/definitely-not-a-route`。
期望：`main` 显示「页面不存在 / 您访问的地址不存在或已被移除…」与两个按钮。
失败判据：`document.body.innerText` 为空串（修复前的表现）。

## 修前 / 修后（本地实例 :5174）

BEFORE：`/definitely-not-a-route` → `document.body.innerText` = `""`，整页空白。
AFTER：
```
页面不存在 您访问的地址不存在或已被移除，请检查网址后再试。 返回上一页 返回首页
```

## 明确不做

- 不改后端保留前缀逻辑：生产 fullstack 下 `/api`、`/uploads`、`/health` 未命中仍返回后端 404，
  不走此页（`internal/web/handler.go` `isReservedPath` 判定不变）。
- 不改鉴权：`requiresAuth` 守卫仍在最上层，未登录访问未知地址依旧先跳 `/login`。
- 不改任何既有路由。

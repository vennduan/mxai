/**
 * 首屏不等待站点配置（config）即可用的路由清单。
 *
 * 用途有两处，必须共用这一份：
 * 1. `router/index.ts` 的导航守卫：命中清单时后台加载 config，不阻塞路由解析；
 * 2. `App.vue`：后台加载失败时在这些路由上给出可重试的局部提示条。
 *
 * 两处若各写一份，加路由时很容易只加了一边——表现为「该页不等待 config，
 * 但 config 失败时也不提示」，用户看到的是一个静默降级的店铺。
 */
export const BACKGROUND_CONFIG_ROUTES: ReadonlySet<string> = new Set([
    'home',
    'products',
    'category-products',
    'product-detail',
])
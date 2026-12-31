import { fileURLToPath, URL } from 'node:url'
import { dirname, resolve } from 'node:path'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import VueI18nPlugin from '@intlify/unplugin-vue-i18n/vite'
import { loadStaticHeadDefaults, renderStaticHead } from './build/staticHead.ts'

const userRoot = dirname(fileURLToPath(import.meta.url))

// item 1169：构建期从默认语言包注入静态 title / description（纯 CSR 首页原始 HTML 可被抓取）。
// canonical 不静态注入（SPA 多路由共用 index.html，会误伤子路由），见 docs/spec/s-static-head-seo.md。
const staticHeadPlugin = () => ({
  name: 'static-head-seo',
  transformIndexHtml(html: string) {
    const defaults = loadStaticHeadDefaults(resolve(userRoot, 'src/i18n/locales/zh-CN.json'))
    return renderStaticHead(html, defaults)
  },
})

const cfAsyncModuleScriptPlugin = () => ({
  name: 'cfasync-module-script',
  transformIndexHtml(html: string) {
    return html.replace(
      /<script\s+type="module"(?![^>]*data-cfasync)/g,
      '<script data-cfasync="false" type="module"',
    )
  },
})

// https://vite.dev/config/
export default defineConfig(({ mode }) => ({
  plugins: [
    vue(),
    // 语言包 JSON 构建期预编译为 AST，运行时无需 message compiler（vue-i18n 走 runtime-only 构建）
    VueI18nPlugin({
      include: [resolve(userRoot, 'src/i18n/locales/**')],
      dropMessageCompiler: true,
    }),
    cfAsyncModuleScriptPlugin(),
    staticHeadPlugin(),
  ],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  esbuild: mode === 'production' ? { drop: ['console', 'debugger'] } : {},
  build: {
    rollupOptions: {
      output: {
        manualChunks: {
          'vendor-qrcode': ['qrcode'],
          'vendor-vue-i18n': ['vue-i18n'],
        },
      },
    },
  },
  server: {
    host: '0.0.0.0', // 监听所有网络接口
    port: 5173,
    strictPort: true,
    // 允许通过分销商子域名(*.dujiao-next.test)访问 dev server，否则 Vite 5.4+ 会拦截非 localhost 的 Host
    allowedHosts: ['.dujiao.test'],
    proxy: {
      // changeOrigin 必须为 false：保留原始子域名 Host，后端才能据此解析分销商租户
      // 只代理 /api 本身与 /api/ 子路径。裸 '/api' 前缀会把 /api-credentials 这类
      // 后台 SPA 路由一起吞给后端，dev 下直接显示后端 "404 page not found"。
      '^/api(/|$)': {
        target: 'http://localhost:8080',
        changeOrigin: false,
      },
      '/uploads': {
        target: 'http://localhost:8080',
        changeOrigin: false,
      },
      '/sitemap.xml': {
        target: 'http://localhost:8080',
        changeOrigin: false,
      },
      '/robots.txt': {
        target: 'http://localhost:8080',
        changeOrigin: false,
      },
    }
  },
}))

<template>
  <div id="app" class="min-h-screen bg-background text-foreground flex flex-col">
    <!-- 外壳不再等待站点配置：首屏先按已知模板（预览覆盖 / 上次访问记录 / 默认 classic）渲染，
         配置到了再切换模板。之前 config 请求慢时整站被全屏遮罩挡住（Slow 3G 实测 12.9s）。 -->
    <!-- vault 模板：自带顶栏/页脚的外壳包裹页面（控制台仍走下方分支） -->
    <VaultLayout v-if="isVault && !isResellerConsole">
      <ErrorBoundary>
        <RouterView v-slot="{ Component }">
          <Transition name="page-fade" mode="out-in">
            <component :is="Component" />
          </Transition>
        </RouterView>
      </ErrorBoundary>
    </VaultLayout>

    <!-- classic 模板 / 分销控制台 -->
    <template v-else>
      <Navbar v-if="!isResellerConsole" />
      <!-- 首次渲染时商品/文章还在请求中，main 只有几百 px，页脚被顶到首屏内；
           数据回来后 main 撑到 1400+ px，页脚被推下近 1200 px——这是全站最大的布局位移
           （实测 CLS 0.539，全部来自这一次 footer 位移）。给 main 预留一屏高度，
           内容长短不再影响首屏内可见区域的位置。 -->
      <main class="flex-1 min-h-screen" :class="isResellerConsole ? '' : 'pb-14 lg:pb-0'">
        <ErrorBoundary>
          <RouterView v-slot="{ Component }">
            <Transition name="page-fade" mode="out-in">
              <component :is="Component" />
            </Transition>
          </RouterView>
        </ErrorBoundary>
      </main>
      <Footer v-if="!isResellerConsole" />
      <BackToTop v-if="!isResellerConsole" />
      <MobileBottomNav v-if="!isResellerConsole" />
    </template>

    <!-- 站点配置后台加载失败：只提示与重试，不遮挡页面。商品列表本身不依赖它。 -->
    <div
      v-if="showConfigError"
      role="status"
      class="fixed bottom-20 left-1/2 z-40 flex max-w-[calc(100%-2rem)] -translate-x-1/2 items-center gap-3 rounded-sm border border-danger/40 bg-card px-3.5 py-2.5 text-[13px] text-muted-foreground shadow-lg md:bottom-6"
    >
      <AlertCircle class="h-4 w-4 flex-none text-danger" />
      <span class="min-w-0">{{ t('common.configLoadFailed') }}</span>
      <Button variant="outline" size="sm" :disabled="appStore.configFetching" @click="retryConfig">
        {{ t('products.retry') }}
      </Button>
    </div>

    <Loading :loading="appStore.loading" />
    <Toast />
    <ConfirmDialog />
  </div>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { AlertCircle } from 'lucide-vue-next'
import { useAppStore } from './stores/app'
import { getActiveTemplate, rememberTemplate } from './templates/registry'
import { BACKGROUND_CONFIG_ROUTES } from './router/backgroundConfigRoutes'
import Navbar from './components/Navbar.vue'
import Footer from './components/Footer.vue'
import Loading from './components/Loading.vue'
import Toast from './components/Toast.vue'
import ConfirmDialog from './components/ConfirmDialog.vue'
import ErrorBoundary from './components/ErrorBoundary.vue'
import BackToTop from './components/BackToTop.vue'
import MobileBottomNav from './components/MobileBottomNav.vue'
import { Button } from '@/components/ui/button'

// vault 外壳按需加载，classic 用户不会拉取其 chunk/样式
const VaultLayout = defineAsyncComponent(() => import('./templates/vault/layout/VaultLayout.vue'))

const { t } = useI18n()
// config 由 router.beforeEach 加载（首页为后台加载），无需在此重复调用
const appStore = useAppStore()
const route = useRoute()
const isResellerConsole = computed(() => route.meta.resellerConsole === true)
// getActiveTemplate 读取 appStore.config（响应式），config 加载后会重新计算
const isVault = computed(() => getActiveTemplate() === 'vault')

// 配置提醒与「哪些路由后台加载 config」共用同一份清单（router/backgroundConfigRoutes.ts）：
// 这些路由不阻塞首屏，代价是 config 失败时页面按降级值渲染（默认货币、无公告/自定义导航/联系方式），
// 必须让用户看得到并可以重试，否则就是静默降级。
// 只在「从未拿到过 config」时提示：之前成功过、重试失败时降级幅度小得多，再用全宽提示打扰不划算。
const showConfigError = computed(
  () => BACKGROUND_CONFIG_ROUTES.has(String(route.name)) && appStore.configError && !appStore.config,
)

const retryConfig = () => {
  // 后台重试：失败/超时都不该把整站重新盖进全屏遮罩
  void appStore.loadConfig(false, { background: true })
}

watch(() => appStore.config?.storefront_template, (value) => rememberTemplate(value), { immediate: true })
</script>

<style>
.page-fade-enter-active,
.page-fade-leave-active {
  transition: opacity 200ms ease;
}

.page-fade-enter-from,
.page-fade-leave-to {
  opacity: 0;
}
</style>

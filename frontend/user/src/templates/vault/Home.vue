<template>
  <div>
    <!-- 站长配置的横幅轮播（两种模式共用，顶部展示） -->
    <VaultBannerHero />

    <!-- ==================== 列表模式 ==================== -->
    <template v-if="isListMode">
      <section class="mx-auto w-full max-w-[1180px] px-4 py-6 sm:px-6">
        <div class="grid items-start gap-5 lg:grid-cols-[248px_1fr] lg:gap-7">
          <VaultCategorySidebar
            :category-groups="categoryGroups"
            :selected-category="selectedCategory"
            :expanded-parent-ids="expandedParentIds"
            @select="selectCategory"
            @toggle="toggleParentCategory"
          />

          <main class="min-w-0">
            <!-- 搜索 -->
            <div class="relative mb-4">
              <Search class="pointer-events-none absolute left-3.5 top-1/2 h-[18px] w-[18px] -translate-y-1/2 text-muted-foreground" />
              <Input
                v-model="searchQuery"
                class="h-11 pl-10 pr-10 text-[15px]"
                :placeholder="t('products.searchBoxPlaceholder')"
                :aria-label="t('products.searchLabel')"
              />
              <button v-if="searchQuery" type="button" class="absolute right-2.5 top-1/2 grid h-6 w-6 -translate-y-1/2 place-items-center rounded-sm text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground" :aria-label="t('blog.searchClear')" @click="clearSearch"><X class="h-3.5 w-3.5" /></button>
            </div>

            <!-- 排序 / 价格区间 / 标签筛选 -->
            <ProductFilterBar
              :sort-key="sortKey"
              :price-min="priceMin"
              :price-max="priceMax"
              :tag="tag"
              :has-active-filters="hasActiveFilters"
              @update:sort-key="setSort"
              @update:price-range="setPriceRange"
              @update:tag="setTag"
              @clear="clearExtraFilters"
            />

            <!-- 骨架 -->
            <div v-if="listLoading" class="space-y-2.5">
              <div v-for="i in 8" :key="i" class="h-[76px] rounded-md border border-border bg-card"></div>
            </div>

            <!-- 加载失败 -->
            <div v-else-if="loadFailed" class="flex flex-col items-center gap-3 rounded-md border border-dashed border-danger/40 bg-danger/5 py-16 text-center text-muted-foreground">
              <AlertCircle class="h-10 w-10 opacity-70 text-danger" />
              <p>{{ t('products.loadFailed') }}</p>
              <Button variant="outline" size="sm" class="mt-2" @click="listLoadProducts">{{ t('products.retry') }}</Button>
            </div>
            <!-- 分组列表 -->
            <div v-else-if="listProductGroups.length" class="space-y-6">
              <div v-for="group in listProductGroups" :key="group.categoryId ?? 'uncategorized'">
                <div class="mb-2.5 flex items-center gap-2.5 px-0.5">
                  <span class="h-[18px] w-[3px] flex-none bg-primary"></span>
                  <img v-if="group.categoryIcon" :src="getImageUrl(group.categoryIcon)" :alt="group.categoryName" loading="lazy" class="h-5 w-5 flex-none rounded-sm object-cover" />
                  <span class="min-w-0 truncate text-sm font-bold text-foreground">{{ group.categoryName }}</span>
                  <span class="flex-none font-mono text-[12px] text-muted-foreground tabular-nums">({{ group.products.length }})</span>
                </div>
                <div class="space-y-2">
                  <VaultProductListItem
                    v-for="(product, idx) in group.products"
                    :key="product.id"
                    :product="product"
                    :index="idx"
                    @quick-buy="openQuickBuy"
                  />
                </div>
              </div>

              <!--
                分页控件只在「商品数 > pageSize」时渲染（listTotalPages > 1）。
                当前测试数据下首页走分组列表、不分页，所以这三处**未被运行时直接观察到**；
                形态按 templates/vault/Products.vue 的同构控件验证（同一套 min-w-10 分页样式）。
                商品数量增加到需要分页时，请重新验证这三处的按压反馈（应为 .mx-press 0.97/120ms）。
              -->
              <nav v-if="listTotalPages > 1" class="mt-[30px] flex flex-wrap justify-center gap-2">
                <button class="mx-press grid h-10 min-w-10 place-items-center rounded-sm border border-border bg-card px-3 font-mono text-sm text-muted-foreground transition hover:border-primary hover:text-primary disabled:cursor-not-allowed disabled:opacity-40" :disabled="listCurrentPage <= 1" @click="listChangePage(listCurrentPage - 1)"><ChevronLeft class="h-[17px] w-[17px]" /></button>
                <button
                  v-for="p in listPageWindow"
                  :key="p"
                  class="mx-press grid h-10 min-w-10 place-items-center rounded-sm border px-3 font-mono text-sm tabular-nums"
                  :class="p === listCurrentPage ? 'border-primary bg-primary text-primary-foreground' : 'border-border bg-card text-muted-foreground hover:border-primary hover:text-primary'"
                  @click="listChangePage(p)"
                >{{ p }}</button>
                <button class="mx-press grid h-10 min-w-10 place-items-center rounded-sm border border-border bg-card px-3 font-mono text-sm text-muted-foreground transition hover:border-primary hover:text-primary disabled:cursor-not-allowed disabled:opacity-40" :disabled="listCurrentPage >= listTotalPages" @click="listChangePage(listCurrentPage + 1)"><ChevronRight class="h-[17px] w-[17px]" /></button>
              </nav>
            </div>

            <!-- 空态 -->
            <div v-else class="flex flex-col items-center gap-3 rounded-md border border-dashed py-16 text-center text-muted-foreground">
              <component :is="(searchQuery || selectedCategory || hasActiveFilters) ? SearchX : PackageOpen" class="h-10 w-10 opacity-60" />
              <p>{{ (searchQuery || selectedCategory || hasActiveFilters) ? t('products.emptyFiltered') : t('products.empty') }}</p>
              <Button v-if="searchQuery || selectedCategory || hasActiveFilters" variant="outline" size="sm" class="mt-2" @click="resetFilters">{{ t('products.clearFilters') }}</Button>
            </div>
          </main>
        </div>
      </section>
    </template>

    <!-- ==================== 卡片模式（默认） ==================== -->
    <template v-else>
      <!-- 分类块 -->
      <section v-if="topCategories.length" class="mx-auto w-full max-w-[1180px] px-4 py-9 sm:px-6">
        <div class="mb-[22px] flex flex-wrap items-end justify-between gap-4">
          <div>
            <p class="mx-label">{{ t('products.categoryLabel') }}</p>
            <h2 class="mt-2 text-[28px] font-extrabold tracking-[-0.02em]">{{ t('vault.categoriesTitle') }}</h2>
          </div>
          <Button as-child variant="ghost" size="sm"><RouterLink to="/products">{{ t('vault.allCategories') }} <ChevronRight /></RouterLink></Button>
        </div>
        <div class="grid gap-3.5 grid-cols-[repeat(auto-fill,minmax(150px,1fr))]">
          <RouterLink
            v-for="(cat, idx) in topCategories"
            :key="cat.id"
            class="mx-panel mx-panel-hover relative flex min-h-[116px] flex-col justify-between gap-2.5 overflow-hidden rounded-md border border-border bg-card p-[18px]"
            :to="`/categories/${cat.slug}`"
          >
            <span class="grid h-9 w-9 place-items-center rounded-sm" :class="catColor(idx)">
              <img v-if="cat.icon" :src="getImageUrl(cat.icon)" :alt="catName(cat)" loading="lazy" class="h-6 w-6 object-contain" />
              <Tag v-else class="h-[22px] w-[22px]" />
            </span>
            <div class="min-w-0"><div class="line-clamp-2 break-words font-bold">{{ catName(cat) }}</div></div>
          </RouterLink>
        </div>
      </section>

      <!-- 热门商品 -->
      <section class="mx-auto w-full max-w-[1180px] px-4 py-9 sm:px-6">
        <div class="mb-[22px] flex flex-wrap items-end justify-between gap-4">
          <div>
            <p class="mx-label">{{ t('nav.products') }}</p>
            <h2 class="mt-2 text-[28px] font-extrabold tracking-[-0.02em]">{{ t('home.featured.title') }}</h2>
          </div>
          <Button as-child variant="outline" size="sm"><RouterLink to="/products">{{ t('home.featured.viewAll') }}</RouterLink></Button>
        </div>

        <div v-if="productsLoading" class="grid gap-4 grid-cols-[repeat(auto-fill,minmax(228px,1fr))]">
          <div v-for="i in 5" :key="i" class="h-[280px] rounded-md border border-border bg-card"></div>
        </div>
        <div v-else-if="productsLoadFailed" class="flex flex-col items-center gap-3 rounded-md border border-dashed border-danger/40 bg-danger/5 py-16 text-center text-muted-foreground">
          <AlertCircle class="h-10 w-10 opacity-70 text-danger" />
          <p>{{ t('products.loadFailed') }}</p>
          <Button variant="outline" size="sm" class="mt-2" @click="loadProducts">{{ t('products.retry') }}</Button>
        </div>
        <div v-else-if="products.length" class="grid gap-4 grid-cols-[repeat(auto-fill,minmax(228px,1fr))]">
          <VaultProductCard
            v-for="(product, idx) in hotProducts"
            :key="product.id"
            :product="product"
            :index="idx"
            @quick-buy="openQuickBuy"
          />
        </div>
        <div v-else class="flex flex-col items-center gap-3 rounded-md border border-dashed py-16 text-center text-muted-foreground">
          <PackageOpen class="h-10 w-10 opacity-60" />
          <p>{{ t('home.featured.empty') }}</p>
        </div>
      </section>

      <!-- §S-HOMEHERO H4/H5：全部商品 + 分类 × 平台 两组筛选 -->
      <HomeAllProducts
        :top-categories="allTopCategories"
        :selected-category-id="allSelectedCategoryId"
        :selected-platform="allSelectedPlatform"
        :loading="allLoading"
        :load-failed="allLoadFailed"
        :visible-products="allVisibleProducts"
        :current-page="allCurrentPage"
        :total-pages="allTotalPages"
        :has-active-filters="allHasActiveFilters"
        :card-component="VaultProductCard"
        compact
        @select-category="allSelectCategory"
        @select-platform="allSelectPlatform"
        @change-page="allChangePage"
        @clear-filters="allClearFilters"
        @retry="allLoadProducts"
        @quick-buy="openQuickBuy"
      />

      <!-- 最新动态 -->
      <section v-if="latestVisible && posts.length" class="mx-auto w-full max-w-[1180px] px-4 py-9 sm:px-6">
        <div class="mb-[22px] flex flex-wrap items-end justify-between gap-4">
          <div>
            <p class="mx-label">{{ blogEnabled ? t('nav.blog') : t('nav.notice') }}</p>
            <h2 class="mt-2 text-[28px] font-extrabold tracking-[-0.02em]">{{ t('home.latest.title') }}</h2>
            <p class="mt-1.5 text-sm text-muted-foreground">{{ t('home.latest.description') }}</p>
          </div>
        </div>
        <div class="grid gap-4 grid-cols-[repeat(auto-fill,minmax(228px,1fr))]">
          <RouterLink
            v-for="post in posts"
            :key="post.id"
            class="mx-panel mx-panel-hover block h-full rounded-md border border-border bg-card p-[22px]"
            :to="`/blog/${post.slug}`"
          >
            <span class="font-mono text-[11px] text-muted-foreground tabular-nums">{{ formatDate(post.published_at) }}</span>
            <h3 class="mt-2 line-clamp-2 text-[17px] font-bold">{{ getLocalizedText(post.title) }}</h3>
            <p class="mt-2 line-clamp-2 text-sm text-muted-foreground">{{ getLocalizedText(post.summary) }}</p>
            <span class="mt-3.5 inline-flex items-center gap-1.5 font-mono text-[11px] uppercase tracking-[0.14em] text-primary">{{ t('blog.readMore') }} <ChevronRight class="h-3.5 w-3.5" /></span>
          </RouterLink>
        </div>
      </section>
    </template>

    <ProductQuickBuy
      v-if="quickBuyProduct"
      :product="quickBuyProduct"
      :visible="quickBuyVisible"
      @update:visible="quickBuyVisible = $event"
    />

    <AnnouncementModal
      v-if="activeAnnouncement"
      :announcement="activeAnnouncement"
      :visible="announcementVisible"
      @update:visible="announcementVisible = $event"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { AlertCircle, ChevronLeft, ChevronRight, PackageOpen, Search, SearchX, Tag, X } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { categoryAPI, postAPI, productAPI } from '../../api'
import { buildCategoryGroups, type PublicCategory } from '../../utils/category'
import { getImageUrl } from '../../utils/image'
import { useLocalized } from '../../composables/useProduct'
import { useProductList } from '../../composables/useProductList'
import { useProductListGroups } from '../../composables/useProductListGroups'
import { usePageSeo } from '../../composables/usePageSeo'
import { useAppStore } from '../../stores/app'
import VaultProductCard from './components/VaultProductCard.vue'
import VaultProductListItem from './components/VaultProductListItem.vue'
import VaultCategorySidebar from './components/VaultCategorySidebar.vue'
import VaultBannerHero from './components/VaultBannerHero.vue'
import ProductQuickBuy from '../../components/ProductQuickBuy.vue'
import ProductFilterBar from '../../components/ProductFilterBar.vue'
import AnnouncementModal from '../../components/AnnouncementModal.vue'
import HomeAllProducts from '../../components/HomeAllProducts.vue'
import { useHomeProductFilters } from '../../composables/useHomeProductFilters'
import { useAnnouncement, type HomeAnnouncement } from '../../composables/useAnnouncement'

const route = useRoute()
const { t } = useI18n()
const { getLocalizedText } = useLocalized()
const appStore = useAppStore()

const isListMode = computed(() => appStore.config?.template_mode === 'list')

// ==================== 快速购买 ====================
const quickBuyProduct = ref<any>(null)
const quickBuyVisible = ref(false)
const openQuickBuy = (product: any) => {
  quickBuyProduct.value = product
  quickBuyVisible.value = true
}

// ==================== 列表模式 ====================
const {
  loading: listLoading,
  loadFailed,
  products: listProducts,
  selectedCategory,
  searchQuery,
  currentPage: listCurrentPage,
  totalPages: listTotalPages,
  expandedParentIds,
  categoryGroups,
  categoryMap: listCategoryMap,
  sortKey,
  priceMin,
  priceMax,
  tag,
  hasActiveFilters,
  selectCategory,
  toggleParentCategory,
  changePage: listChangePage,
  clearSearch,
  clearExtraFilters,
  setSort,
  setPriceRange,
  setTag,
  loadProducts: listLoadProducts,
  initialize: listInitialize,
  cleanup: listCleanup,
} = useProductList({ pageSize: 20, homeRouteName: 'home' })

const listProductGroups = useProductListGroups(listProducts, listCategoryMap)

const listPageWindow = computed(() => {
  const total = listTotalPages.value
  const cur = listCurrentPage.value
  const start = Math.max(1, cur - 2)
  const end = Math.min(total, start + 4)
  const realStart = Math.max(1, end - 4)
  const pages: number[] = []
  for (let p = realStart; p <= end; p++) pages.push(p)
  return pages
})

const resetFilters = () => {
  clearSearch()
  selectCategory(null)
}

// ==================== 卡片模式 ====================
const products = ref<any[]>([])
const productsLoading = ref(true)
const posts = ref<any[]>([])
const topCategories = ref<PublicCategory[]>([])

const catColors = [
  'bg-primary/10 text-primary',
  'bg-info/10 text-info',
  'bg-warm/10 text-warm',
  'bg-success/10 text-success',
  'bg-secondary text-muted-foreground',
]
const catColor = (idx: number) => catColors[idx % catColors.length]
const hotProducts = computed(() => products.value.slice(0, 5))
const catName = (cat: PublicCategory) => getLocalizedText(cat.name) || cat.slug || ''

const navBuiltin = computed(() => (appStore.config?.nav_config as { builtin?: Record<string, boolean> } | undefined)?.builtin)
const blogEnabled = computed(() => navBuiltin.value?.blog !== false)
const noticeEnabled = computed(() => navBuiltin.value?.notice !== false)
const latestVisible = computed(() => blogEnabled.value || noticeEnabled.value)

const formatDate = (value: string) => (value ? new Date(value).toLocaleDateString() : '')

// ==================== 公告弹窗（版本化可关闭，两种模式共用） ====================
const { shouldShow, scheduleShow } = useAnnouncement()
const activeAnnouncement = ref<HomeAnnouncement | null>(null)
const announcementVisible = ref(false)
// 公告延后弹出（#441）：首屏先可用，6s 后或首屏加载完再弹；用户已滚动/操作则不打扰。
let cancelPendingAnnouncement: (() => void) | null = null
const showAnnouncementIfNeeded = () => {
  // config 到达与首屏内容加载完成可能各触发一次，避免重复排程导致弹两次
  if (cancelPendingAnnouncement) return
  const announcement = appStore.config?.announcement as HomeAnnouncement | undefined
  if (!announcement || !shouldShow(announcement)) return
  cancelPendingAnnouncement = scheduleShow(() => {
    activeAnnouncement.value = announcement
    announcementVisible.value = true
  })
}

// 卡片模式的首页热门商品：失败与「确实没有商品」必须分开，否则接口挂掉会显示成「暂无商品」。
const productsLoadFailed = ref(false)
const loadProducts = async () => {
  productsLoading.value = true
  try {
    // §S-HOMEHERO H3：热门商品恰好 5 位（不足 5 条不补齐）
    const res = await productAPI.list({ page: 1, page_size: 5 })
    products.value = (res.data.data || []).slice(0, 5)
    productsLoadFailed.value = false
  } catch (err) {
    products.value = []
    productsLoadFailed.value = true
    console.error('Failed to load products:', err)
  } finally {
    productsLoading.value = false
  }
}

// §S-HOMEHERO H4/H5：全部商品区（分类走服务端 category_id，平台按 slug 前缀前端过滤）
const {
  topCategories: allTopCategories,
  selectedCategoryId: allSelectedCategoryId,
  selectedPlatform: allSelectedPlatform,
  currentPage: allCurrentPage,
  totalPages: allTotalPages,
  loading: allLoading,
  loadFailed: allLoadFailed,
  visibleProducts: allVisibleProducts,
  hasActiveFilters: allHasActiveFilters,
  selectCategory: allSelectCategory,
  selectPlatform: allSelectPlatform,
  changePage: allChangePage,
  clearFilters: allClearFilters,
  loadAllProducts: allLoadProducts,
  initialize: allInitialize,
} = useHomeProductFilters()

const loadCategories = async () => {
  try {
    const res = await categoryAPI.list()
    topCategories.value = buildCategoryGroups(res.data.data || []).slice(0, 10)
  } catch (err) {
    console.error('Failed to load categories:', err)
  }
}

const loadPosts = async () => {
  if (!latestVisible.value) return
  try {
    const params: Record<string, unknown> = { page: 1, page_size: 3 }
    if (blogEnabled.value && !noticeEnabled.value) params.type = 'blog'
    if (!blogEnabled.value && noticeEnabled.value) params.type = 'notice'
    const res = await postAPI.list(params)
    posts.value = res.data.data || []
  } catch (err) {
    console.error('Failed to load posts:', err)
  }
}

// ==================== SEO ====================
const seoCategoryName = computed(() => {
  if (!selectedCategory.value) return ''
  const cat = listCategoryMap.value.get(selectedCategory.value)
  return cat ? catName(cat) : ''
})
usePageSeo({
  canonicalPath: () => route.path,
  title: () => {
    if (route.name === 'category-products') return seoCategoryName.value || t('nav.products')
    if (route.name === 'products') return t('nav.products')
    return undefined
  },
})

onMounted(async () => {
  // 与 classic 首页一致：config 由导航守卫后台加载，这里不等它；公告等 config 到达后再处理
  loadedListMode = isListMode.value
  if (loadedListMode) {
    await listInitialize()
  } else {
    await Promise.all([loadProducts(), loadCategories(), allInitialize(), loadPosts()])
  }
  showAnnouncementIfNeeded()
})

let loadedListMode = false
// config 晚到且改变了展示模式时补一次加载（正常情况下 config 先于页面到达，不会触发）
watch(isListMode, (mode) => {
  if (mode === loadedListMode) return
  loadedListMode = mode
  void (mode ? listInitialize() : Promise.all([loadProducts(), loadCategories(), allInitialize(), loadPosts()]))
})

watch(() => appStore.config, () => {
  if (appStore.config) showAnnouncementIfNeeded()
})

onUnmounted(() => {
  cancelPendingAnnouncement?.()
  listCleanup()
})
</script>

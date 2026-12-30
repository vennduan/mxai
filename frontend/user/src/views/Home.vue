<template>
  <div class="home-page min-h-screen bg-background text-foreground">

    <!-- ==================== LIST MODE ==================== -->
    <template v-if="templateMode === 'list'">
      <!-- Hero Banner (shared with card mode) -->
      <section v-if="showHeroSection" class="relative z-10 border-b border-border pt-24 pb-10">
        <div class="container mx-auto px-4">
          <div class="relative overflow-hidden rounded-sm border border-border bg-card"
            @touchstart="onBannerTouchStart"
            @touchend="onBannerTouchEnd">
            <Transition name="banner-fade" mode="out-in">
              <img v-if="!bannerLoading && heroImage" :src="heroImage" :key="heroImage" class="absolute inset-0 h-full w-full object-cover" />
            </Transition>
            <div class="absolute inset-0 bg-black/55"></div>
            <div v-if="bannerLoading" class="relative flex min-h-[200px] flex-col justify-between p-5 sm:min-h-[240px] sm:p-6 md:min-h-[320px] md:p-10">
              <div class="space-y-3">
                <div class="h-4 w-24 theme-skeleton bg-white/35"></div>
                <div class="h-8 max-w-3xl theme-skeleton bg-white/35 md:h-10"></div>
                <div class="h-4 max-w-2xl theme-skeleton bg-white/30"></div>
              </div>
            </div>
            <div v-else class="relative flex min-h-[200px] flex-col justify-between p-5 sm:min-h-[240px] sm:p-6 md:min-h-[320px] md:p-10">
              <div v-if="bannerCount > 1" class="mb-3 flex items-center justify-end gap-2">
                <button type="button"
                  class="inline-flex h-8 w-8 items-center justify-center rounded-sm border border-white/30 bg-black/30 text-white transition hover:border-primary hover:text-primary md:h-9 md:w-9"
                  @click="handlePrevHeroBanner" :aria-label="t('common.previousBanner')">
                  <ChevronLeft class="h-3.5 w-3.5" />
                </button>
                <button type="button"
                  class="inline-flex h-8 w-8 items-center justify-center rounded-sm border border-white/30 bg-black/30 text-white transition hover:border-primary hover:text-primary md:h-9 md:w-9"
                  @click="handleNextHeroBanner" :aria-label="t('common.nextBanner')">
                  <ChevronRight class="h-3.5 w-3.5" />
                </button>
              </div>
              <div class="space-y-2 sm:space-y-3">
                <span :class="heroBadgeClass">
                  <span class="mx-dot"></span>
                  {{ heroBadge }}
                </span>
                <h1 class="glow-text max-w-4xl text-xl font-bold tracking-[-0.02em] text-white sm:text-2xl md:text-3xl">
                  {{ heroTitle }}
                </h1>
                <p class="max-w-3xl text-xs leading-relaxed text-gray-100 sm:text-sm">
                  {{ heroSubtitle }}
                </p>
              </div>
              <div v-if="bannerCount > 1" class="mt-4 flex items-center gap-2">
                <button v-for="(_, bIdx) in banners" :key="`list-dot-${bIdx}`" type="button"
                  class="h-1.5 transition-all"
                  :class="bIdx === currentBannerIndex ? 'w-7 bg-primary' : 'w-2.5 bg-white/40 hover:bg-white/70'"
                  @click="selectHeroBanner(bIdx)"></button>
              </div>
            </div>
          </div>
        </div>
      </section>

      <!-- Main: Left Categories + Right Product List -->
      <section class="relative z-10 pb-6" :class="showHeroSection ? 'pt-6' : 'pt-24'">
        <div class="container mx-auto px-4">
          <div class="flex flex-col lg:flex-row gap-6">

            <CategorySidebar
              :categories="listCategoryGroups"
              :selected-category="listSelectedCategory"
              :expanded-parent-ids="listExpandedParentIds"
              :show-drawer="listShowFilterDrawer"
              compact
              @select-category="listSelectCategory"
              @toggle-parent="listToggleParentCategory"
              @update:show-drawer="listShowFilterDrawer = $event"
            />

            <!-- Right: Product List -->
            <main class="flex-1 min-w-0">
              <!-- Search Bar -->
              <div class="relative mb-5">
                <div class="absolute inset-y-0 left-3 flex items-center pointer-events-none">
                  <Search class="w-4 h-4 text-muted-foreground" />
                </div>
                <input
                  v-model="listSearchQuery"
                  type="text"
                  class="w-full h-10 pl-10 pr-10 rounded-sm border border-border bg-card text-sm focus:outline-none focus:border-primary/60 text-foreground placeholder:text-muted-foreground transition-colors"
                  :placeholder="t('products.searchBoxPlaceholder')"
                  @keydown.enter="listOnSearch"
                />
                <button
                  v-if="listSearchQuery"
                  type="button"
                  class="absolute inset-y-0 right-3 flex items-center text-muted-foreground hover:text-primary transition-colors"
                  @click="listClearSearch"
                >
                  <X class="w-4 h-4" />
                </button>
              </div>

              <!-- 排序 / 价格区间 / 标签筛选 -->
              <ProductFilterBar
                :sort-key="listSortKey"
                :price-min="listPriceMin"
                :price-max="listPriceMax"
                :tag="listTag"
                :has-active-filters="listHasActiveFilters"
                @update:sort-key="listSetSort"
                @update:price-range="listSetPriceRange"
                @update:tag="listSetTag"
                @clear="listClearExtraFilters"
              />

              <!-- Loading Skeleton -->
              <div v-if="listLoading" class="space-y-6">
                <div v-for="i in 3" :key="i">
                  <div class="flex items-center gap-2 mb-3 px-0.5">
                    <div class="h-4 w-4 theme-skeleton"></div>
                    <div class="h-4 w-28 theme-skeleton"></div>
                  </div>
                  <div class="space-y-2">
                    <div v-for="j in 3" :key="j"
                      class="bg-card rounded-sm border border-border flex items-center h-[72px]">
                      <div class="w-14 h-14 m-2 theme-skeleton flex-shrink-0"></div>
                      <div class="flex-1 px-3 py-2 space-y-2">
                        <div class="h-3.5 w-1/3 theme-skeleton"></div>
                        <div class="h-3 w-1/4 theme-skeleton"></div>
                      </div>
                      <div class="px-4 py-2">
                        <div class="h-4 w-14 theme-skeleton"></div>
                      </div>
                    </div>
                  </div>
                </div>
              </div>

              <!-- Load Failure -->
              <EmptyState
                v-else-if="listLoadFailed"
                variant="soft"
                icon="alert"
                :title="t('products.loadFailed')"
                :action-label="t('products.retry')"
                @action="listLoadProducts"
              />

              <!-- Grouped Product List -->
              <div v-else-if="listProductGroups.length > 0" class="space-y-6">
                <div v-for="group in listProductGroups" :key="group.categoryId ?? 'uncategorized'">
                  <!-- Category Header -->
                  <div class="flex items-center gap-2 mb-3 px-0.5">
                    <span class="h-4 w-px bg-primary flex-shrink-0"></span>
                    <img v-if="group.categoryIcon" :src="getImageUrl(group.categoryIcon)"
                      :alt="group.categoryName" loading="lazy" class="h-5 w-5 object-cover flex-shrink-0" />
                    <span class="mx-label truncate">{{ group.categoryName }}</span>
                    <span class="font-mono text-xs tabular-nums text-muted-foreground">({{ group.products.length }})</span>
                  </div>
                  <!-- Products in this category -->
                  <div class="space-y-2">
                    <ProductListItem
                      v-for="(product, idx) in group.products"
                      :key="product.id"
                      :product="product"
                      :index="idx"
                      :animation-step="20"
                      @click="goToProduct"
                      @quick-buy="openQuickBuy"
                    />
                  </div>
                </div>

                <PaginationNav
                  :current-page="listCurrentPage"
                  :total-pages="listTotalPages"
                  :loading="listLoading"
                  compact
                  @change-page="listChangePage"
                />
              </div>

              <!-- Empty State -->
              <EmptyState
                v-else
                variant="soft"
                :icon="(listSearchQuery || listSelectedCategory || listHasActiveFilters) ? 'search' : 'package'"
                :title="(listSearchQuery || listSelectedCategory || listHasActiveFilters) ? t('products.emptyFiltered') : t('products.empty')"
              >
                <template v-if="listSearchQuery || listSelectedCategory || listHasActiveFilters" #action>
                  <Button variant="outline" @click="listClearSearch(); listSelectCategory(null); listClearExtraFilters()">
                    {{ t('products.clearFilters') }}
                  </Button>
                </template>
              </EmptyState>
            </main>
          </div>
        </div>
      </section>
    </template>

    <!-- ==================== CARD MODE (default) ==================== -->
    <template v-else>
    <!-- §S-HOMEHERO H1/H2：hero 始终渲染；banner 只决定轮播内容，为空时显示 home.hero.* 文案 -->
    <section data-home-hero class="relative z-10 border-b border-border pt-24 pb-10">
      <div class="container mx-auto px-4">
        <div class="relative overflow-hidden rounded-sm border border-border bg-card"
          @touchstart="onBannerTouchStart"
          @touchend="onBannerTouchEnd">
          <!-- 建模动画画布（零依赖原生 WebGL，降级 2D） -->
          <div class="absolute inset-0">
            <HeroScene />
          </div>
          <!-- Banner image with fade transition -->
          <Transition name="banner-fade" mode="out-in">
            <img v-if="!bannerLoading && heroImage" :src="heroImage" :key="heroImage" class="absolute inset-0 h-full w-full object-cover" />
          </Transition>
          <div class="absolute inset-0 bg-gradient-to-r from-black/80 via-black/45 to-black/20"></div>

          <div v-if="bannerLoading" class="relative flex min-h-[260px] flex-col justify-between p-5 sm:min-h-[320px] sm:p-6 md:min-h-[420px] md:p-12">
            <div class="mb-4 flex items-center justify-end">
              <span :class="heroBadgeClass">
                {{ t('common.loading') }}
              </span>
            </div>

            <div class="space-y-4">
              <div class="h-4 w-28 theme-skeleton bg-white/35"></div>
              <div class="h-10 max-w-4xl theme-skeleton bg-white/35 md:h-14"></div>
              <div class="h-5 max-w-3xl theme-skeleton bg-white/30"></div>
            </div>

            <div class="flex flex-wrap items-center gap-3 pt-6">
              <div class="h-11 w-36 theme-skeleton bg-white/35"></div>
              <div class="h-11 w-28 theme-skeleton bg-white/25"></div>
            </div>
          </div>

          <div v-else class="relative flex min-h-[260px] flex-col justify-between p-5 sm:min-h-[320px] sm:p-6 md:min-h-[420px] md:p-12">
            <div v-if="bannerCount > 1" class="mb-4 flex items-center justify-end gap-2">
              <button
                type="button"
                class="inline-flex h-9 w-9 items-center justify-center rounded-sm border border-white/30 bg-black/30 text-white transition hover:border-primary hover:text-primary md:h-10 md:w-10"
                @click="handlePrevHeroBanner"
                :aria-label="t('common.previousBanner')"
              >
                <ChevronLeft class="w-4 h-4" />
              </button>
              <button
                type="button"
                class="inline-flex h-9 w-9 items-center justify-center rounded-sm border border-white/30 bg-black/30 text-white transition hover:border-primary hover:text-primary md:h-10 md:w-10"
                @click="handleNextHeroBanner"
                :aria-label="t('common.nextBanner')"
              >
                <ChevronRight class="w-4 h-4" />
              </button>
            </div>

            <div class="space-y-3 sm:space-y-4">
              <span :class="heroBadgeClass">
                <span class="mx-dot"></span>
                {{ heroBadge }}
              </span>
              <h1 class="glow-text max-w-4xl text-2xl font-bold tracking-[-0.02em] text-white sm:text-3xl md:text-[2.85rem]">
                {{ heroTitle }}
              </h1>
              <p class="max-w-3xl text-xs leading-relaxed text-gray-100 sm:text-sm md:text-base">
                {{ heroSubtitle }}
              </p>
            </div>

            <div class="flex flex-wrap items-center gap-3 pt-5 sm:pt-6">
              <button
                type="button"
                @click="goToHeroLink"
                class="mx-action btn-press inline-flex min-h-[40px] items-center gap-2 rounded-md px-4 py-2.5 text-sm font-semibold sm:min-h-[44px] sm:px-5 sm:py-3"
              >
                {{ heroPrimaryButtonText }}
                <ArrowRight class="h-4 w-4" />
              </button>
              <router-link
                v-if="!hasHeroLink"
                to="/products"
                class="mx-action-ghost btn-press inline-flex min-h-[40px] items-center rounded-md px-4 py-2.5 text-sm font-medium sm:min-h-[44px] sm:px-5 sm:py-3"
              >
                {{ t('home.featured.viewAll') }}
              </router-link>
            </div>

            <div v-if="bannerCount > 1" class="mt-5 flex items-center gap-2">
              <button
                v-for="(_, index) in banners"
                :key="`hero-dot-${index}`"
                type="button"
                class="h-1.5 transition-all"
                :class="index === currentBannerIndex ? 'w-7 bg-primary' : 'w-2.5 bg-white/40 hover:bg-white/70'"
                @click="selectHeroBanner(index)"
                :aria-label="t('common.switchBanner', { n: index + 1 })"
              ></button>
            </div>
          </div>
        </div>
      </div>
    </section>

    <section id="featured" class="relative z-10 pb-14 pt-14">
      <div class="container mx-auto px-4">
        <div class="mb-8 flex items-end justify-between gap-4">
          <div>
            <div class="mx-label mb-2">{{ t('nav.products') }}</div>
            <h2 class="theme-section-heading text-2xl md:text-3xl">{{ t('home.featured.title') }}</h2>
            <p class="mt-2 max-w-2xl text-sm text-muted-foreground">{{ t('home.featured.description') }}</p>
          </div>
          <router-link
            v-if="!hasHeroLink"
            to="/products"
            class="mx-label-dim hover:text-primary transition-colors whitespace-nowrap"
          >
            {{ t('home.featured.viewAll') }}
          </router-link>
        </div>

        <div v-if="featuredLoadFailed" class="rounded-sm border border-dashed border-danger/40 bg-danger/5 py-16 text-center text-muted-foreground theme-slide-up">
          <AlertCircle class="mx-auto h-12 w-12 mb-4 text-danger opacity-70" :stroke-width="1.5" />
          <p>{{ t('products.loadFailed') }}</p>
          <Button variant="outline" size="sm" class="mt-4" @click="loadFeaturedProducts">{{ t('products.retry') }}</Button>
        </div>
        <!-- 首屏骨架：慢网下商品列表未到时先给出布局，避免一片空白 -->
        <div v-else-if="featuredLoading" class="grid grid-cols-2 gap-3 md:gap-4 md:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5" aria-busy="true">
          <div v-for="i in 5" :key="i" class="overflow-hidden rounded-md border border-border bg-card">
            <div class="aspect-[4/3] theme-skeleton"></div>
            <div class="space-y-2 p-3 md:p-4">
              <div class="h-3 w-1/3 theme-skeleton"></div>
              <div class="h-4 w-3/4 theme-skeleton"></div>
              <div class="h-3 w-1/2 theme-skeleton"></div>
            </div>
          </div>
        </div>
        <div v-else-if="products.length > 0" class="grid grid-cols-2 gap-3 md:gap-4 md:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5">
          <ProductCard
            v-for="(product, idx) in products"
            :key="product.id"
            :product="product"
            :index="idx"
            :animation-step="60"
            @click="goToProduct"
            @quick-buy="openQuickBuy"
          />
        </div>
        <div v-else class="rounded-sm border border-dashed border-border py-16 text-center text-muted-foreground theme-slide-up">
          <PackageOpen class="mx-auto h-12 w-12 mb-4 text-muted-foreground opacity-50" :stroke-width="1.5" />
          {{ t('home.featured.empty') }}
        </div>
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
      :card-component="ProductCard"
      card-emits-click
      @select-category="allSelectCategory"
      @select-platform="allSelectPlatform"
      @change-page="allChangePage"
      @clear-filters="allClearFilters"
      @retry="allLoadProducts"
      @open-product="goToProduct"
      @quick-buy="openQuickBuy"
    />

    <template v-if="latestSectionVisible">
    <hr class="theme-section-divider mx-4 md:mx-auto md:max-w-6xl" />

    <section class="relative z-10 py-12">
      <div class="container mx-auto px-4">
        <div class="mb-6 flex items-end justify-between gap-4">
          <div>
            <h2 class="theme-section-heading text-2xl md:text-[1.7rem]">{{ t('home.latest.title') }}</h2>
            <p class="mt-2 max-w-2xl text-sm text-muted-foreground">{{ t('home.latest.description') }}</p>
          </div>
          <div class="flex items-center gap-4 text-sm">
            <router-link v-if="blogEnabled" to="/blog" class="mx-label-dim hover:text-primary transition-colors">{{ t('nav.blog') }}</router-link>
            <router-link v-if="noticeEnabled" to="/notice" class="mx-label-dim hover:text-primary transition-colors">{{ t('nav.notice') }}</router-link>
          </div>
        </div>

        <div v-if="posts.length > 0" class="grid grid-cols-1 gap-4 md:grid-cols-3">
          <article
            v-for="post in posts"
            :key="post.id"
            class="cursor-pointer mx-panel mx-panel-hover p-5 flex flex-col"
            @click="goToPost(post.slug)"
          >
            <div class="mb-2 font-mono text-[11px] uppercase tracking-[0.16em] text-muted-foreground">{{ formatDate(post.published_at) }}</div>
            <h3 class="line-clamp-2 text-base font-semibold tracking-tight">{{ getLocalizedText(post.title) }}</h3>
            <p class="mt-2 line-clamp-2 flex-1 text-sm text-muted-foreground">{{ getLocalizedText(post.summary) }}</p>
            <div class="mt-4 font-mono text-[11px] uppercase tracking-[0.18em] text-primary">{{ t('blog.readMore') }}</div>
          </article>
        </div>
        <div v-else class="rounded-sm border border-dashed border-border py-12 text-center text-muted-foreground">
          {{ t('blog.empty') }}
        </div>
      </div>
    </section>
    </template>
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
import { useRouter, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { AlertCircle, ArrowRight, ChevronLeft, ChevronRight, PackageOpen, Search, X } from 'lucide-vue-next'
import { postAPI, productAPI } from '../api'
import { getImageUrl } from '../utils/image'
import { useLocalized } from '../composables/useProduct'
import { useBannerCarousel } from '../composables/useBannerCarousel'
import { useProductList } from '../composables/useProductList'
import { useProductListGroups } from '../composables/useProductListGroups'
import { usePageSeo } from '../composables/usePageSeo'
import { useAppStore } from '../stores/app'
import ProductCard from '../components/ProductCard.vue'
import ProductListItem from '../components/ProductListItem.vue'
import ProductFilterBar from '../components/ProductFilterBar.vue'
import ProductQuickBuy from '../components/ProductQuickBuy.vue'
import CategorySidebar from '../components/CategorySidebar.vue'
import PaginationNav from '../components/PaginationNav.vue'
import EmptyState from '../components/EmptyState.vue'
import { Button } from '@/components/ui/button'
import AnnouncementModal from '../components/AnnouncementModal.vue'
import HeroScene from '../components/HeroScene.vue'
import HomeAllProducts from '../components/HomeAllProducts.vue'
import { useHomeProductFilters } from '../composables/useHomeProductFilters'
import { useAnnouncement, type HomeAnnouncement } from '../composables/useAnnouncement'

const router = useRouter()
const { t } = useI18n()
const { getLocalizedText } = useLocalized()
const appStore = useAppStore()

// 英雄横幅上的玻璃态徽章(白字深底,跟随图片而非主题)
const heroBadgeClass = 'inline-flex items-center gap-2 rounded-sm border border-white/25 bg-black/55 px-2.5 py-1 font-mono text-[11px] font-medium uppercase tracking-[0.18em] text-white backdrop-blur-sm'

const templateMode = computed(() => appStore.config?.template_mode || 'card')
const navBuiltin = computed(() => (appStore.config?.nav_config as { builtin?: Record<string, boolean> } | undefined)?.builtin)
const blogEnabled = computed(() => navBuiltin.value?.blog !== false)
const noticeEnabled = computed(() => navBuiltin.value?.notice !== false)
const latestSectionVisible = computed(() => blogEnabled.value || noticeEnabled.value)

// ==================== Shared State ====================
const products = ref<any[]>([])
const posts = ref<any[]>([])
const quickBuyProduct = ref<any>(null)
const quickBuyVisible = ref(false)

const { shouldShow, scheduleShow } = useAnnouncement()
const activeAnnouncement = ref<HomeAnnouncement | null>(null)
const announcementVisible = ref(false)

const openQuickBuy = (product: any) => {
  quickBuyProduct.value = product
  quickBuyVisible.value = true
}

// ==================== Banner Carousel ====================
const {
  banners,
  bannerLoading,
  currentBannerIndex,
  bannerCount,
  showHeroSection,
  heroImage,
  heroBadge,
  heroTitle,
  heroSubtitle,
  hasHeroLink,
  heroPrimaryButtonText,
  loadBanners,
  handleNextHeroBanner,
  handlePrevHeroBanner,
  selectHeroBanner,
  goToHeroLink,
  onBannerTouchStart,
  onBannerTouchEnd,
  stopHeroAutoPlay,
} = useBannerCarousel()

// ==================== List Mode ====================
const {
  loading: listLoading,
  loadFailed: listLoadFailed,
  products: listProducts,
  selectedCategory: listSelectedCategory,
  searchQuery: listSearchQuery,
  currentPage: listCurrentPage,
  totalPages: listTotalPages,
  showFilterDrawer: listShowFilterDrawer,
  expandedParentIds: listExpandedParentIds,
  categoryGroups: listCategoryGroups,
  categoryMap: listCategoryMap,
  sortKey: listSortKey,
  priceMin: listPriceMin,
  priceMax: listPriceMax,
  tag: listTag,
  hasActiveFilters: listHasActiveFilters,
  selectCategory: listSelectCategory,
  toggleParentCategory: listToggleParentCategory,
  changePage: listChangePage,
  clearSearch: listClearSearch,
  clearExtraFilters: listClearExtraFilters,
  setSort: listSetSort,
  setPriceRange: listSetPriceRange,
  setTag: listSetTag,
  loadProducts: listLoadProducts,
  onSearch: listOnSearch,
  initialize: listInitialize,
  cleanup: listCleanup,
} = useProductList({ pageSize: 20, homeRouteName: 'home' })

const listProductGroups = useProductListGroups(listProducts, listCategoryMap)

// ==================== SEO ====================
const route = useRoute()
const seoCategoryName = computed(() => {
  if (!listSelectedCategory.value) return ''
  const cat = listCategoryMap.value.get(listSelectedCategory.value)
  return cat ? getLocalizedText(cat.name) : ''
})
usePageSeo({
  canonicalPath: () => route.path,
  title: () => {
    if (route.name === 'category-products') {
      return seoCategoryName.value || t('nav.products')
    }
    if (route.name === 'products') return t('nav.products')
    return undefined
  },
})

// ==================== Card Mode ====================
const formatDate = (dateString: string) => {
  if (!dateString) return ''
  return new Date(dateString).toLocaleDateString()
}

const goToProduct = (slug: string) => {
  router.push(`/products/${slug}`)
}

const goToPost = (slug: string) => {
  router.push(`/blog/${slug}`)
}

// 卡片模式首页热门商品：失败必须与「没有商品」区分，否则接口挂掉会显示成「暂无商品」。
const featuredLoadFailed = ref(false)
const featuredLoading = ref(true)
const loadFeaturedProducts = async () => {
  featuredLoading.value = true
  try {
    // §S-HOMEHERO H3：热门商品恰好 5 位（不足 5 条不补齐）
    const response = await productAPI.list({ page: 1, page_size: 5 })
    products.value = (response.data.data || []).slice(0, 5)
    featuredLoadFailed.value = false
  } catch (error) {
    products.value = []
    featuredLoadFailed.value = true
    console.error('Failed to load products:', error)
  } finally {
    featuredLoading.value = false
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

const loadLatestPosts = async () => {
  if (!latestSectionVisible.value) return
  try {
    const params: Record<string, unknown> = { page: 1, page_size: 3 }
    if (blogEnabled.value && !noticeEnabled.value) params.type = 'blog'
    if (!blogEnabled.value && noticeEnabled.value) params.type = 'notice'
    const response = await postAPI.list(params)
    posts.value = response.data.data || []
  } catch (error) {
    console.error('Failed to load posts:', error)
  }
}

// ==================== Lifecycle ====================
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

onMounted(async () => {
  // config 由导航守卫在后台发起（首页不 await），这里只拉与 config 无关的商品/横幅，
  // 首屏不等配置。config 到达后若站点是 list 模式，watch 会补一次加载。
  await loadHomeContent()
  showAnnouncementIfNeeded()
})

let loadedMode = templateMode.value
const loadHomeContent = async () => {
  loadedMode = templateMode.value
  if (loadedMode === 'list') {
    await Promise.all([loadBanners(), listInitialize()])
  } else {
    await Promise.all([loadBanners(), loadFeaturedProducts(), allInitialize(), loadLatestPosts()])
  }
}

// config 晚到且改变了展示模式时补一次加载（正常首访默认 card，多数情况不会触发）
watch(templateMode, (mode) => {
  if (mode === loadedMode) return
  void loadHomeContent()
})

// 公告、博客/公告开关都来自 config；config 到达后再决定是否弹公告
watch(() => appStore.config, () => {
  if (appStore.config) showAnnouncementIfNeeded()
})

onUnmounted(() => {
  cancelPendingAnnouncement?.()
  stopHeroAutoPlay()
  listCleanup()
})
</script>

<style scoped>
.banner-fade-enter-active,
.banner-fade-leave-active {
  transition: opacity 300ms ease;
}
.banner-fade-enter-from,
.banner-fade-leave-to {
  opacity: 0;
}
</style>

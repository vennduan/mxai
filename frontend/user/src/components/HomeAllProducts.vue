<template>
  <section id="all-products" class="relative z-10" :class="compact ? 'mx-auto w-full max-w-[1180px] px-4 py-9 sm:px-6' : 'pb-14'">
    <div :class="compact ? '' : 'container mx-auto px-4'">
      <div class="mb-6 flex flex-wrap items-end justify-between gap-4" :class="compact ? 'mb-[22px]' : 'mb-8'">
        <div>
          <div class="mx-label mb-2">{{ t('nav.products') }}</div>
          <h2 class="theme-section-heading" :class="compact ? 'text-[28px] font-extrabold tracking-[-0.02em]' : 'text-2xl md:text-3xl'">
            {{ t('home.allProducts.title') }}
          </h2>
          <p class="mt-2 max-w-2xl text-sm text-muted-foreground">{{ t('home.allProducts.description') }}</p>
        </div>
      </div>

      <!-- 筛选条：分类 × 平台 两组独立维度 -->
      <div class="mx-panel mb-5 space-y-3 rounded-sm border border-border bg-card px-3 py-3 md:px-4">
        <div class="flex flex-col gap-2 md:flex-row md:items-start md:gap-4" data-filter-group="category">
          <span class="mx-label-dim shrink-0 pt-1.5 md:w-16">{{ t('home.allProducts.categoryGroup') }}</span>
          <div class="flex flex-wrap gap-2" role="group" :aria-label="t('home.allProducts.categoryGroup')">
            <button
              type="button"
              data-category-option="all"
              class="mx-press inline-flex h-8 items-center rounded-sm border px-3 font-mono text-xs transition"
              :class="selectedCategoryId === null
                ? 'border-primary bg-primary text-primary-foreground'
                : 'border-border bg-card text-muted-foreground hover:border-primary hover:text-primary'"
              :aria-pressed="selectedCategoryId === null"
              @click="selectCategory(null)"
            >
              {{ t('home.allProducts.allCategories') }}
            </button>
            <button
              v-for="cat in topCategories"
              :key="cat.id"
              type="button"
              :data-category-option="cat.id"
              class="mx-press inline-flex h-8 items-center rounded-sm border px-3 font-mono text-xs transition"
              :class="selectedCategoryId === cat.id
                ? 'border-primary bg-primary text-primary-foreground'
                : 'border-border bg-card text-muted-foreground hover:border-primary hover:text-primary'"
              :aria-pressed="selectedCategoryId === cat.id"
              @click="selectCategory(cat.id)"
            >
              {{ categoryLabel(cat) }}
            </button>
          </div>
        </div>
        <div class="flex flex-col gap-2 md:flex-row md:items-start md:gap-4" data-filter-group="platform">
          <span class="mx-label-dim shrink-0 pt-1.5 md:w-16">{{ t('home.allProducts.platformGroup') }}</span>
          <div class="flex flex-wrap gap-2" role="group" :aria-label="t('home.allProducts.platformGroup')">
            <button
              type="button"
              data-platform-option="all"
              class="mx-press inline-flex h-8 items-center rounded-sm border px-3 font-mono text-xs transition"
              :class="selectedPlatform === null
                ? 'border-primary bg-primary text-primary-foreground'
                : 'border-border bg-card text-muted-foreground hover:border-primary hover:text-primary'"
              :aria-pressed="selectedPlatform === null"
              @click="selectPlatform(null)"
            >
              {{ t('home.allProducts.allPlatforms') }}
            </button>
            <button
              v-for="facet in PLATFORM_FACETS"
              :key="facet.key"
              type="button"
              :data-platform-option="facet.key"
              class="mx-press inline-flex h-8 items-center rounded-sm border px-3 font-mono text-xs transition"
              :class="selectedPlatform === facet.key
                ? 'border-primary bg-primary text-primary-foreground'
                : 'border-border bg-card text-muted-foreground hover:border-primary hover:text-primary'"
              :aria-pressed="selectedPlatform === facet.key"
              @click="selectPlatform(facet.key)"
            >
              {{ facet.label }}
            </button>
          </div>
        </div>
      </div>

      <!-- 加载骨架 -->
      <div
        v-if="loading"
        class="grid gap-3 md:gap-4 md:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5"
        :class="compact ? 'gap-4 grid-cols-[repeat(auto-fill,minmax(228px,1fr))]' : 'grid-cols-2'"
        aria-busy="true"
      >
        <div v-for="i in 10" :key="i" class="overflow-hidden rounded-md border border-border bg-card">
          <div class="aspect-[4/3] theme-skeleton"></div>
          <div class="space-y-2 p-3 md:p-4">
            <div class="h-3 w-1/3 theme-skeleton"></div>
            <div class="h-4 w-3/4 theme-skeleton"></div>
            <div class="h-3 w-1/2 theme-skeleton"></div>
          </div>
        </div>
      </div>

      <!-- 加载失败：必须与「暂无商品」区分 -->
      <div
        v-else-if="loadFailed"
        data-all-products-state="failed"
        class="flex flex-col items-center gap-3 rounded-sm border border-dashed border-danger/40 bg-danger/5 py-16 text-center text-muted-foreground"
      >
        <AlertCircle class="h-10 w-10 text-danger opacity-70" :stroke-width="1.5" />
        <p>{{ t('products.loadFailed') }}</p>
        <Button variant="outline" size="sm" class="mt-2" @click="loadAllProducts">{{ t('products.retry') }}</Button>
      </div>

      <!-- 商品网格 -->
      <template v-else-if="visibleProducts.length > 0">
        <div
          data-all-products-grid
          class="grid gap-3 md:gap-4 md:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5"
          :class="compact ? 'gap-4 grid-cols-[repeat(auto-fill,minmax(228px,1fr))]' : 'grid-cols-2'"
        >
          <div v-for="(product, idx) in visibleProducts" :key="product.id" :data-product-slug="product.slug" class="min-w-0">
            <component
              :is="cardComponent"
              :product="product"
              :index="idx"
              @quick-buy="$emit('quick-buy', $event)"
              @click="cardEmitsClick ? $emit('open-product', $event) : undefined"
            />
          </div>
        </div>

        <PaginationNav
          :current-page="currentPage"
          :total-pages="totalPages"
          :loading="loading"
          compact
          @change-page="changePage"
        />
      </template>

      <!-- 空态 -->
      <div
        v-else
        data-all-products-state="empty"
        class="flex flex-col items-center gap-3 rounded-sm border border-dashed border-border py-16 text-center text-muted-foreground"
      >
        <PackageOpen class="h-10 w-10 opacity-50" :stroke-width="1.5" />
        <p>{{ hasActiveFilters ? t('products.emptyFiltered') : t('products.empty') }}</p>
        <Button v-if="hasActiveFilters" variant="outline" size="sm" class="mt-2" @click="clearFilters">
          {{ t('products.clearFilters') }}
        </Button>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { AlertCircle, PackageOpen } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import PaginationNav from './PaginationNav.vue'
import { PLATFORM_FACETS } from '../utils/platformFacet'
import { useLocalized } from '../composables/useProduct'
import type { PublicCategory } from '../utils/category'

defineProps<{
  topCategories: PublicCategory[]
  selectedCategoryId: number | null
  selectedPlatform: string | null
  loading: boolean
  loadFailed: boolean
  visibleProducts: any[]
  currentPage: number
  totalPages: number
  hasActiveFilters: boolean
  cardComponent: unknown
  /** classic ProductCard 自己 emit click(slug)；vault VaultProductCard 是 RouterLink 自带跳转 */
  cardEmitsClick?: boolean
  compact?: boolean
}>()

const emit = defineEmits<{
  'select-category': [categoryId: number | null]
  'select-platform': [platformKey: string | null]
  'change-page': [page: number]
  'clear-filters': []
  'retry': []
  'open-product': [slug: string]
  'quick-buy': [product: any]
}>()

const { t } = useI18n()
const { getLocalizedText } = useLocalized()

const categoryLabel = (cat: PublicCategory) => getLocalizedText(cat.name) || cat.slug || ''
const selectCategory = (id: number | null) => emit('select-category', id)
const selectPlatform = (key: string | null) => emit('select-platform', key)
const changePage = (page: number) => emit('change-page', page)
const clearFilters = () => emit('clear-filters')
const loadAllProducts = () => emit('retry')
</script>

import { computed, ref, watch } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { productAPI, categoryAPI } from '../api'
import { buildCategoryGroups, createCategoryMap, normalizeCategoryParentId, type PublicCategory } from '../utils/category'
import { debounceAsync } from '../utils/debounce'
import { resetListScrollSignal, resolveListScrollSignal } from '../utils/listScrollSignal'
import { applyProductListFailure, applyProductListSuccess } from '../utils/productListViewState'

export interface UseProductListOptions {
  pageSize?: number
  homeRouteName?: string
  categoryRouteName?: string
}

/** 前台排序键，与后端白名单保持一致；空串表示默认排序。 */
export type ProductSortKey = '' | 'price_asc' | 'price_desc' | 'newest'

/** 价格区间输入框的原始文本，解析与合法性由后端兜底。 */
export interface ProductPriceRange {
  min: string
  max: string
}

const SORT_KEYS: ProductSortKey[] = ['price_asc', 'price_desc', 'newest']

const normalizeSortKey = (raw: unknown): ProductSortKey => {
  const value = Array.isArray(raw) ? raw[0] : raw
  return typeof value === 'string' && (SORT_KEYS as string[]).includes(value)
    ? (value as ProductSortKey)
    : ''
}

const normalizePriceText = (raw: unknown): string => {
  const value = Array.isArray(raw) ? raw[0] : raw
  if (typeof value !== 'string') return ''
  const trimmed = value.trim()
  return /^\d+(\.\d+)?$/.test(trimmed) ? trimmed : ''
}

const normalizeTagText = (raw: unknown): string => {
  const value = Array.isArray(raw) ? raw[0] : raw
  return typeof value === 'string' ? value.trim() : ''
}

export function useProductList(options: UseProductListOptions = {}) {
  const {
    pageSize: defaultPageSize = 20,
    homeRouteName = 'home',
    categoryRouteName = 'category-products',
  } = options

  const router = useRouter()
  const route = useRoute()

  const loading = ref(true)
  // 网络/服务端失败与「确实没有商品」是两种状态：失败时必须让用户看到可重试的报错，
  // 否则空列表会渲染成「暂无商品」，客户会以为商品下架了。
  const loadFailed = ref(false)
  const products = ref<any[]>([])
  const categories = ref<PublicCategory[]>([])
  const selectedCategory = ref<number | null>(null)
  const searchQuery = ref('')
  const currentPage = ref(1)
  const pageSize = ref(defaultPageSize)
  const totalPages = ref(0)
  const showFilterDrawer = ref(false)
  const expandedParentIds = ref<number[]>([])
  const sortKey = ref<ProductSortKey>('')
  const priceMin = ref('')
  const priceMax = ref('')
  const tag = ref('')

  // 仅统计筛选栏自身的状态（排序/价格/标签）；关键词与分类各自有独立的重置入口。
  const hasActiveFilters = computed(
    () => Boolean(sortKey.value || priceMin.value || priceMax.value || tag.value.trim()),
  )

  const categoryGroups = computed(() => buildCategoryGroups(categories.value))
  const categoryMap = computed(() => createCategoryMap(categories.value))

  let initializing = true
  // 记录最近一次真正用于请求的页码/关键词/筛选，URL 监听据此判断是否需要重新加载。
  // 不能用 currentPage / searchQuery 比对：它们可能已被 changePage、清空搜索等提前改写过。
  let appliedPage = 1
  let appliedKeyword = ''
  let appliedSort: ProductSortKey = ''
  let appliedPriceMin = ''
  let appliedPriceMax = ''
  let appliedTag = ''

  const isParentExpanded = (categoryId: number) => {
    return expandedParentIds.value.includes(categoryId)
  }

  const expandParentCategory = (categoryId: number) => {
    if (!categoryId || isParentExpanded(categoryId)) return
    expandedParentIds.value = [...expandedParentIds.value, categoryId]
  }

  const toggleParentCategory = (categoryId: number) => {
    if (isParentExpanded(categoryId)) {
      expandedParentIds.value = expandedParentIds.value.filter((id) => id !== categoryId)
      return
    }
    expandParentCategory(categoryId)
  }

  const getParentToggleButtonClass = (categoryId: number) => {
    return isParentExpanded(categoryId)
      ? 'bg-primary text-primary-foreground border-transparent'
      : 'bg-card/70 text-muted-foreground hover:text-foreground'
  }

  const syncExpandedCategoryState = () => {
    if (!selectedCategory.value) return

    const matched = categoryMap.value.get(selectedCategory.value)
    if (!matched) return

    const parentId = normalizeCategoryParentId(matched.parent_id)
    if (parentId > 0) {
      expandParentCategory(parentId)
      return
    }

    const selectedGroup = categoryGroups.value.find((group) => group.id === matched.id)
    if (selectedGroup?.children.length) {
      expandParentCategory(selectedGroup.id)
    }
  }

  const selectCategory = (categoryId: number | null, closeDrawer = false) => {
    selectedCategory.value = categoryId
    if (closeDrawer) {
      showFilterDrawer.value = false
    }
  }

  /**
   * 计算需要写入 URL 的分页/搜索状态，基于最新 route.query 合并，
   * 避免多个写入点互相覆盖。
   * page=1、关键词为空时不带参数，保持 URL 简洁。
   */
  const buildQuery = (): Record<string, string> => {
    const query: Record<string, string> = { ...route.query as Record<string, string> }
    if (currentPage.value > 1) {
      query.page = String(currentPage.value)
    } else {
      delete query.page
    }
    const keyword = searchQuery.value.trim()
    if (keyword) {
      query.q = keyword
    } else {
      delete query.q
    }
    if (sortKey.value) {
      query.sort = sortKey.value
    } else {
      delete query.sort
    }
    if (priceMin.value) {
      query.price_min = priceMin.value
    } else {
      delete query.price_min
    }
    if (priceMax.value) {
      query.price_max = priceMax.value
    } else {
      delete query.price_max
    }
    const tagValue = tag.value.trim()
    if (tagValue) {
      query.tag = tagValue
    } else {
      delete query.tag
    }
    return query
  }

  /** 把分页/搜索状态写入 URL；URL 没有实际变化时返回 false，不会触发导航 */
  const syncQuery = (): boolean => {
    const query = buildQuery()
    const current = route.query as Record<string, string>
    const unchanged =
      Object.keys(query).length === Object.keys(current).length &&
      Object.entries(query).every(([key, value]) => current[key] === value)
    if (unchanged) return false
    // 连续输入时后一次导航会中止前一次，忽略这类可预期的 rejection
    router.replace({ query }).catch(() => {})
    return true
  }

  const createStateSnapshot = () => ({
    loading: loading.value,
    loadFailed: loadFailed.value,
    products: products.value,
  })

  const loadProducts = async () => {
    loading.value = true
    resetListScrollSignal()
    const page = currentPage.value
    const keyword = searchQuery.value.trim()
    appliedPage = page
    appliedKeyword = keyword
    appliedSort = sortKey.value
    appliedPriceMin = priceMin.value
    appliedPriceMax = priceMax.value
    appliedTag = tag.value.trim()
    try {
      const params: any = {
        page,
        page_size: pageSize.value,
      }
      if (selectedCategory.value) {
        params.category_id = selectedCategory.value
      }
      if (keyword) {
        params.search = keyword
      }
      if (appliedSort) {
        params.sort = appliedSort
      }
      if (appliedPriceMin) {
        params.price_min = appliedPriceMin
      }
      if (appliedPriceMax) {
        params.price_max = appliedPriceMax
      }
      if (appliedTag) {
        params.tag = appliedTag
      }
      const response = await productAPI.list(params)
      // 成功/失败的状态迁移统一走 productListViewState，模板按同一优先级分支，
      // 避免「失败但旧列表还在」把数据分支先命中。
      const loaded = applyProductListSuccess(createStateSnapshot(), response.data.data || [])
      products.value = loaded.products
      loadFailed.value = loaded.loadFailed
      if (response.data.pagination) {
        totalPages.value = response.data.pagination.total_page || 0
      }
      // 页码超出范围时回落到末页并重新加载
      if (totalPages.value > 0 && page > totalPages.value) {
        currentPage.value = totalPages.value
        syncQuery()
        await loadProducts()
        return
      }
    } catch (error) {
      // 失败时必须清空 products：否则模板的数据分支会先命中，第 2 页失败时
      // 页面继续显示第 1 页的旧列表，且完全没有任何报错。
      const failed = applyProductListFailure(createStateSnapshot())
      products.value = failed.products
      loadFailed.value = failed.loadFailed
      console.error('Failed to load products:', error)
    } finally {
      loading.value = false
      resolveListScrollSignal()
    }
  }

  const loadCategories = async () => {
    try {
      const response = await categoryAPI.list()
      categories.value = response.data.data || []
    } catch (error) {
      console.error('Failed to load categories:', error)
    }
  }

  const debouncedLoadProducts = debounceAsync(loadProducts, 300)

  const changePage = (page: number) => {
    if (page < 1 || page > totalPages.value) return
    currentPage.value = page
    // URL 更新后由 watch(route.query.page) 触发加载，避免双重请求
    syncQuery()
  }

  const clearSearch = () => {
    if (!searchQuery.value) return
    // watch(searchQuery) 负责写 URL；URL 已不含 q 时（例如刚进页面 q 为空）直接加载
    searchQuery.value = ''
    if (!syncQuery()) {
      currentPage.value = 1
      debouncedLoadProducts()
    }
  }

  /** 排序、价格区间、标签统一走一个入口：先写状态，再同步 URL 或直接加载。 */
  const applyFilterChange = () => {
    currentPage.value = 1
    if (!syncQuery()) {
      debouncedLoadProducts()
    }
  }

  const setSort = (value: ProductSortKey) => {
    if (sortKey.value === value) return
    sortKey.value = value
    applyFilterChange()
  }

  const setPriceRange = (range: ProductPriceRange) => {
    const nextMin = normalizePriceText(range.min)
    const nextMax = normalizePriceText(range.max)
    if (nextMin === priceMin.value && nextMax === priceMax.value) return
    priceMin.value = nextMin
    priceMax.value = nextMax
    applyFilterChange()
  }

  const setTag = (value: string) => {
    const next = value.trim()
    if (next === tag.value.trim()) return
    tag.value = next
    applyFilterChange()
  }

  const clearExtraFilters = () => {
    if (!sortKey.value && !priceMin.value && !priceMax.value && !tag.value) return
    sortKey.value = ''
    priceMin.value = ''
    priceMax.value = ''
    tag.value = ''
    applyFilterChange()
  }

  const onSearch = () => {
    currentPage.value = 1
    // 关键词没变时 URL 不变，watch(route.query.q) 不会触发，需主动加载一次
    if (!syncQuery()) {
      debouncedLoadProducts()
    }
  }

  const syncSelectedCategoryFromRoute = () => {
    if (route.name !== categoryRouteName) {
      if (selectedCategory.value !== null) {
        selectedCategory.value = null
      }
      return false
    }

    const slugParam = route.params.slug as string | undefined
    if (!slugParam || categories.value.length === 0) return false

    const matched = categories.value.find((category) => category.slug === slugParam)
    if (!matched) return false

    if (selectedCategory.value !== matched.id) {
      selectedCategory.value = matched.id
    }

    return true
  }

  /** 从 URL query.page 读取页码，非法值回落到 1 */
  const readPageFromQuery = (): number => {
    const raw = route.query.page
    const parsed = parseInt(Array.isArray(raw) ? (raw[0] ?? '') : (raw ?? ''), 10)
    return Number.isFinite(parsed) && parsed >= 1 ? parsed : 1
  }

  watch(selectedCategory, () => {
    if (initializing) return
    currentPage.value = 1
    syncExpandedCategoryState()
    debouncedLoadProducts()

    if (selectedCategory.value) {
      const matched = categories.value.find((category) => category.id === selectedCategory.value)
      if (matched?.slug && route.params.slug !== matched.slug) {
        // 切分类时保留关键词、丢掉页码，让 URL 简洁
        router.replace({ name: categoryRouteName, params: { slug: matched.slug }, query: buildQuery() })
      }
    } else if (route.name === categoryRouteName) {
      router.replace({ name: homeRouteName, query: buildQuery() })
    }
  })

  /**
   * 从 URL query.q 读取搜索关键词（已 trim）。
   * 输入框内容与它一致时，说明 searchQuery 的这次变化来自 URL（后退/前进/首次进入），
   * 不应该再写回 URL 或重置页码。
   */
  const readKeywordFromQuery = (): string => {
    const raw = route.query.q
    return (Array.isArray(raw) ? (raw[0] ?? '') : (raw ?? '')).trim()
  }

  watch(searchQuery, () => {
    if (initializing) return
    if (searchQuery.value.trim() === readKeywordFromQuery()) return
    currentPage.value = 1
    syncQuery()
    // 加载由 watch(route.query.q) 触发，避免一次输入发出两次请求
  })

  watch(
    () => route.params.slug,
    () => {
      if (initializing) return
      if (categories.value.length === 0) return
      syncSelectedCategoryFromRoute()
    },
  )

  // URL 里的 page / q / 排序 / 价格 / 标签变化时（包括浏览器后退/前进）同步状态并加载
  watch(
    () => [route.query.page, route.query.q, route.query.sort, route.query.price_min, route.query.price_max, route.query.tag] as const,
    () => {
      if (initializing) return
      const page = readPageFromQuery()
      const keyword = readKeywordFromQuery()
      const nextSort = normalizeSortKey(route.query.sort)
      const nextPriceMin = normalizePriceText(route.query.price_min)
      const nextPriceMax = normalizePriceText(route.query.price_max)
      const nextTag = normalizeTagText(route.query.tag)
      const unchanged =
        page === appliedPage &&
        keyword === appliedKeyword &&
        nextSort === appliedSort &&
        nextPriceMin === appliedPriceMin &&
        nextPriceMax === appliedPriceMax &&
        nextTag === appliedTag
      if (unchanged) return
      const keywordChanged = keyword !== appliedKeyword
      currentPage.value = page
      // 只在 URL 与输入框真正不一致时回写（后退/前进、外部链接）。
      // 用 trim 后比较，避免把用户正在输入的尾随空格吃掉。
      if (searchQuery.value.trim() !== keyword) {
        searchQuery.value = keyword
      }
      if (sortKey.value !== nextSort) {
        sortKey.value = nextSort
      }
      if (priceMin.value !== nextPriceMin) {
        priceMin.value = nextPriceMin
      }
      if (priceMax.value !== nextPriceMax) {
        priceMax.value = nextPriceMax
      }
      if (tag.value.trim() !== nextTag) {
        tag.value = nextTag
      }
      debouncedLoadProducts()
      // 关键词变化时已回到第 1 页并重置列表，不需要额外滚动
      if (!keywordChanged) {
        window.scrollTo({ top: 0, behavior: 'smooth' })
      }
    },
  )

  const initialize = async () => {
    await loadCategories()
    if (syncSelectedCategoryFromRoute()) {
      syncExpandedCategoryState()
    }
    // 初始化时从 URL 恢复关键词、排序与筛选，再加载
    const keyword = readKeywordFromQuery()
    if (keyword) {
      searchQuery.value = keyword
    }
    sortKey.value = normalizeSortKey(route.query.sort)
    priceMin.value = normalizePriceText(route.query.price_min)
    priceMax.value = normalizePriceText(route.query.price_max)
    tag.value = normalizeTagText(route.query.tag)
    currentPage.value = readPageFromQuery()
    await loadProducts()
    initializing = false
  }

  const cleanup = () => {
    debouncedLoadProducts.cancel()
  }

  return {
    loading,
    loadFailed,
    products,
    categories,
    selectedCategory,
    searchQuery,
    currentPage,
    pageSize,
    totalPages,
    showFilterDrawer,
    expandedParentIds,
    categoryGroups,
    categoryMap,
    sortKey,
    priceMin,
    priceMax,
    tag,
    hasActiveFilters,
    isParentExpanded,
    toggleParentCategory,
    getParentToggleButtonClass,
    selectCategory,
    loadProducts,
    loadCategories,
    changePage,
    clearSearch,
    clearExtraFilters,
    setSort,
    setPriceRange,
    setTag,
    onSearch,
    syncSelectedCategoryFromRoute,
    syncExpandedCategoryState,
    initialize,
    cleanup,
  }
}

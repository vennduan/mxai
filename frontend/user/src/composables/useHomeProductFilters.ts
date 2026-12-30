import { computed, ref } from 'vue'
import { categoryAPI, productAPI } from '../api'
import { buildCategoryGroups, type PublicCategory } from '../utils/category'
import { isPlatformKey, platformOfSlug } from '../utils/platformFacet'

// §S-HOMEHERO H4/H5：首页「全部商品」区的 分类 × 平台 两组筛选。
// 分类走服务端 category_id；平台是前端维度（后端无平台参数），
// 拉取该分类下全量商品（page_size 上限 200）后前端过滤再分页。
export const HOME_ALL_PAGE_SIZE = 20
export const HOME_FETCH_PAGE_SIZE = 200

export interface HomeProductFiltersOptions {
  pageSize?: number
  fetchPageSize?: number
}

export function useHomeProductFilters(options: HomeProductFiltersOptions = {}) {
  const pageSize = options.pageSize ?? HOME_ALL_PAGE_SIZE
  const fetchPageSize = options.fetchPageSize ?? HOME_FETCH_PAGE_SIZE

  const topCategories = ref<PublicCategory[]>([])
  const categoriesFailed = ref(false)
  const selectedCategoryId = ref<number | null>(null)
  const selectedPlatform = ref<string | null>(null)
  const currentPage = ref(1)

  const loading = ref(true)
  const loadFailed = ref(false)
  const fetchedProducts = ref<any[]>([])

  const platformFiltered = computed(() => {
    const platform = selectedPlatform.value
    if (!platform) return fetchedProducts.value
    return fetchedProducts.value.filter((product) => platformOfSlug(product?.slug) === platform)
  })

  const totalCount = computed(() => platformFiltered.value.length)
  const totalPages = computed(() => Math.max(1, Math.ceil(totalCount.value / pageSize)))
  const visibleProducts = computed(() => {
    const start = (currentPage.value - 1) * pageSize
    return platformFiltered.value.slice(start, start + pageSize)
  })

  const hasActiveFilters = computed(
    () => selectedCategoryId.value !== null || selectedPlatform.value !== null,
  )

  let requestSeq = 0

  const loadAllProducts = async () => {
    const seq = ++requestSeq
    loading.value = true
    try {
      const params: Record<string, unknown> = { page: 1, page_size: fetchPageSize }
      if (selectedCategoryId.value) params.category_id = selectedCategoryId.value
      const response = await productAPI.list(params)
      if (seq !== requestSeq) return
      fetchedProducts.value = response.data.data || []
      loadFailed.value = false
      if (currentPage.value > totalPages.value) currentPage.value = totalPages.value
    } catch (error) {
      if (seq !== requestSeq) return
      fetchedProducts.value = []
      loadFailed.value = true
      console.error('Failed to load all products:', error)
    } finally {
      if (seq === requestSeq) loading.value = false
    }
  }

  const loadTopCategories = async () => {
    try {
      const response = await categoryAPI.list()
      topCategories.value = buildCategoryGroups(response.data.data || []).map((group) => group)
      categoriesFailed.value = false
    } catch (error) {
      topCategories.value = []
      categoriesFailed.value = true
      console.error('Failed to load categories:', error)
    }
  }

  const selectCategory = (categoryId: number | null) => {
    const next = categoryId ?? null
    if (next === selectedCategoryId.value) return
    selectedCategoryId.value = next
    currentPage.value = 1
    void loadAllProducts()
  }

  const selectPlatform = (platformKey: string | null) => {
    const next = isPlatformKey(platformKey) ? platformKey : null
    if (next === selectedPlatform.value) return
    selectedPlatform.value = next
    currentPage.value = 1
  }

  const changePage = (page: number) => {
    if (page < 1 || page > totalPages.value) return
    currentPage.value = page
  }

  const clearFilters = () => {
    const hadCategory = selectedCategoryId.value !== null
    selectedCategoryId.value = null
    selectedPlatform.value = null
    currentPage.value = 1
    if (hadCategory) void loadAllProducts()
  }

  const initialize = async () => {
    await Promise.all([loadTopCategories(), loadAllProducts()])
  }

  return {
    topCategories,
    categoriesFailed,
    selectedCategoryId,
    selectedPlatform,
    currentPage,
    totalPages,
    loading,
    loadFailed,
    visibleProducts,
    totalCount,
    hasActiveFilters,
    selectCategory,
    selectPlatform,
    changePage,
    clearFilters,
    loadAllProducts,
    initialize,
  }
}

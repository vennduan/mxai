<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useDebounceFn } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { BadgePercent, CircleHelp, Search } from 'lucide-vue-next'
import { adminAPI } from '@/api/admin'
import type { AdminProduct, AdminWholesalePrice } from '@/api/types'
import IdCell from '@/components/IdCell.vue'
import ListPagination from '@/components/ListPagination.vue'
import TableSkeleton from '@/components/TableSkeleton.vue'
import type { ListFetchOptions } from '@/composables/useListRefresh'
import { Button } from '@/components/ui/button'
import { Dialog, DialogHeader, DialogScrollContent, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { getLocalizedText, formatMoney } from '@/utils/format'
import { getFirstImageUrl } from '@/utils/image'
import { notifyError, notifySuccess } from '@/utils/notify'
import { confirmAction } from '@/utils/confirm'
import {
  buildWholesaleSkuPriceReferences,
  formatWholesaleSkuLabel,
  formatWholesaleTierScopeLabel,
  hasMultipleActiveWholesaleSkus,
  listActiveWholesaleSkus,
  wholesaleTierScopeValue,
} from '@/utils/wholesalePricing'

const { t, locale } = useI18n()
const loading = ref(false)
const searchQuery = ref('')
const wholesaleStatus = ref('all')
const siteCurrency = ref('CNY')
const products = ref<AdminProduct[]>([])

type WholesaleTierFormItem = {
  sku_id: number | string
  sku_code: string
  min_quantity: number | string
  unit_price: number | string
}

const showModal = ref(false)
const submitting = ref(false)
const editingProduct = ref<AdminProduct | null>(null)
const tierForm = ref<WholesaleTierFormItem[]>([])
const wholesaleRuleNoteKeys = [
  'admin.wholesalePrices.modal.ruleProductLevel',
  'admin.wholesalePrices.modal.ruleQuantityShared',
  'admin.wholesalePrices.modal.ruleNoRaise',
]

const pagination = reactive({
  page: 1,
  page_size: 20,
  total: 0,
  total_page: 0,
})

const statusQueryValue = computed(() => {
  if (wholesaleStatus.value === 'enabled') return 'enabled'
  if (wholesaleStatus.value === 'disabled') return 'disabled'
  return 'all'
})

const formatPrice = (amount: number | string) => formatMoney(amount, siteCurrency.value)

const productName = (product: AdminProduct) => getLocalizedText(product.title || {}) || `#${product.id}`

const activeSkuOptions = computed(() => {
  if (!editingProduct.value) return []
  return listActiveWholesaleSkus(editingProduct.value)
})

const skuPriceReferences = computed(() => {
  if (!editingProduct.value) return []
  return buildWholesaleSkuPriceReferences(editingProduct.value, {
    tiers: tierForm.value,
    locale: String(locale.value || 'zh-CN'),
    formatPrice: (amount) => formatPrice(amount),
  })
})

const showSkuPriceReference = computed(() => {
  return Boolean(editingProduct.value && hasMultipleActiveWholesaleSkus(editingProduct.value) && skuPriceReferences.value.length > 0)
})

const sortedWholesaleTiers = (product: AdminProduct): AdminWholesalePrice[] => {
  const tiers = Array.isArray(product.wholesale_prices) ? product.wholesale_prices : []
  return tiers
    .slice()
    .sort((a, b) => {
      const scopeA = wholesaleTierScopeValue(a)
      const scopeB = wholesaleTierScopeValue(b)
      if (scopeA !== scopeB) return scopeA.localeCompare(scopeB)
      return Number(a.min_quantity || 0) - Number(b.min_quantity || 0)
    })
}

const hasWholesalePrices = (product: AdminProduct) => sortedWholesaleTiers(product).length > 0

const formatWholesaleSummary = (product: AdminProduct) => {
  const tiers = sortedWholesaleTiers(product)
  if (!tiers.length) return t('admin.wholesalePrices.tiersEmpty')
  return tiers
    .map((tier) => {
      const scope = formatWholesaleTierScopeLabel(
        product,
        tier,
        String(locale.value || 'zh-CN'),
        t('admin.wholesalePrices.modal.skuAll'),
      )
      return `${scope} >=${Number(tier.min_quantity || 0)} ${formatPrice(tier.unit_price)}`
    })
    .join(' / ')
}

const createTierFormItem = (raw?: Partial<WholesaleTierFormItem>): WholesaleTierFormItem => ({
  sku_id: wholesaleTierScopeValue(raw),
  sku_code: String(raw?.sku_code || '').trim(),
  min_quantity: raw?.min_quantity ?? '',
  unit_price: raw?.unit_price ?? '',
})

const openConfigureModal = (product: AdminProduct) => {
  editingProduct.value = product
  tierForm.value = sortedWholesaleTiers(product).map((tier) => createTierFormItem({
    sku_id: tier.sku_id || 0,
    sku_code: tier.sku_code || '',
    min_quantity: Number(tier.min_quantity || 0),
    unit_price: Number(tier.unit_price || 0),
  }))
  showModal.value = true
}

const closeModal = () => {
  showModal.value = false
  submitting.value = false
  editingProduct.value = null
  tierForm.value = []
}

const addTier = () => {
  tierForm.value.push(createTierFormItem())
}

const removeTier = (index: number) => {
  tierForm.value.splice(index, 1)
}

const tierScopeLabel = (scopeValue: string | number) => {
  if (!editingProduct.value) return t('admin.wholesalePrices.modal.skuAll')
  return formatWholesaleTierScopeLabel(
    editingProduct.value,
    { sku_id: scopeValue },
    String(locale.value || 'zh-CN'),
    t('admin.wholesalePrices.modal.skuAll'),
  )
}

const skuScopeValue = (sku: { id?: number }) => `id:${Number(sku.id || 0)}`

const isKnownSkuScope = (scopeValue: string | number) => {
  const scope = wholesaleTierScopeValue({ sku_id: scopeValue })
  return scope === 'all' || activeSkuOptions.value.some((sku) => skuScopeValue(sku) === scope)
}

const buildTierScopePayload = (scopeValue: string | number) => {
  const scope = wholesaleTierScopeValue({ sku_id: scopeValue })
  if (scope.startsWith('id:')) {
    const skuID = Math.floor(Number(scope.slice(3)))
    const sku = activeSkuOptions.value.find((item) => Number(item.id || 0) === skuID)
    return {
      scope,
      sku_id: skuID,
      sku_code: String(sku?.sku_code || '').trim(),
    }
  }
  if (scope.startsWith('code:')) {
    return {
      scope,
      sku_id: 0,
      sku_code: scope.slice(5).trim(),
    }
  }
  return {
    scope: 'all',
    sku_id: 0,
    sku_code: '',
  }
}

const normalizeTiersForSubmit = (): AdminWholesalePrice[] => {
  const seen = new Set<string>()
  return tierForm.value
    .map((item, index) => {
      const minQuantity = Math.floor(Number(item.min_quantity))
      const unitPrice = Number(item.unit_price)
      if (!Number.isFinite(minQuantity) || minQuantity <= 0 || !Number.isFinite(unitPrice) || unitPrice <= 0) {
        throw new Error(t('admin.wholesalePrices.errors.invalidTier', { index: index + 1 }))
      }
      const scope = buildTierScopePayload(item.sku_id)
      const duplicateKey = `${scope.scope}:${minQuantity}`
      if (seen.has(duplicateKey)) {
        throw new Error(t('admin.wholesalePrices.errors.duplicateQuantity', {
          scope: tierScopeLabel(item.sku_id),
          quantity: minQuantity,
        }))
      }
      seen.add(duplicateKey)
      return {
        sku_id: scope.sku_id || undefined,
        sku_code: scope.sku_code || undefined,
        min_quantity: minQuantity,
        unit_price: unitPrice,
      }
    })
    .sort((a, b) => {
      const scopeA = wholesaleTierScopeValue(a)
      const scopeB = wholesaleTierScopeValue(b)
      if (scopeA !== scopeB) return scopeA.localeCompare(scopeB)
      return Number(a.min_quantity || 0) - Number(b.min_quantity || 0)
    })
}

const fetchSiteCurrency = async () => {
  try {
    const response = await adminAPI.getSettings({ key: 'site_config' })
    const data = response.data?.data as Record<string, unknown> | undefined
    const raw = String(data?.currency || 'CNY').trim().toUpperCase()
    siteCurrency.value = /^[A-Z]{3}$/.test(raw) ? raw : 'CNY'
  } catch {
    siteCurrency.value = 'CNY'
  }
}

const fetchProducts = async (options: ListFetchOptions = {}) => {
  if (!options.preserveRows) loading.value = true
  try {
    const response = await adminAPI.getProducts({
      page: pagination.page,
      page_size: pagination.page_size,
      search: searchQuery.value.trim() || undefined,
      wholesale: statusQueryValue.value,
    })
    products.value = response.data.data || []
    if (response.data.pagination) {
      Object.assign(pagination, response.data.pagination)
    }
  } catch {
    if (!options.preserveRows) products.value = []
  } finally {
    if (!options.preserveRows) loading.value = false
  }
}

const handleSearch = () => {
  pagination.page = 1
  fetchProducts()
}

const debouncedSearch = useDebounceFn(handleSearch, 300)

const handleStatusChange = () => {
  pagination.page = 1
  fetchProducts()
}

const resetFilters = () => {
  searchQuery.value = ''
  wholesaleStatus.value = 'all'
  pagination.page = 1
  fetchProducts({ preserveRows: true })
}

const changePage = (page: number) => {
  if (page < 1 || page > pagination.total_page) return
  pagination.page = page
  fetchProducts()
}

const pageSizeOptions = [10, 20, 50, 100]

const changePageSize = (size: number) => {
  if (size === pagination.page_size) return
  pagination.page_size = size
  pagination.page = 1
  fetchProducts()
}

const saveWholesalePrices = async () => {
  if (!editingProduct.value) return
  submitting.value = true
  try {
    const wholesalePrices = normalizeTiersForSubmit()
    await adminAPI.updateProductWholesalePrices(editingProduct.value.id, {
      wholesale_prices: wholesalePrices,
    })
    notifySuccess(t('admin.wholesalePrices.saveSuccess'))
    closeModal()
    await fetchProducts()
  } catch (err: any) {
    notifyError(err?.message || t('admin.wholesalePrices.errors.saveFailed'))
  } finally {
    submitting.value = false
  }
}

const clearWholesalePrices = async (product: AdminProduct) => {
  const confirmed = await confirmAction({
    description: t('admin.wholesalePrices.confirmClear', { name: productName(product) }),
    confirmText: t('admin.wholesalePrices.actions.clear'),
    variant: 'destructive',
  })
  if (!confirmed) return
  try {
    await adminAPI.updateProductWholesalePrices(product.id, { wholesale_prices: [] })
    notifySuccess(t('admin.wholesalePrices.saveSuccess'))
    await fetchProducts()
  } catch (err: any) {
    notifyError(err?.message || t('admin.wholesalePrices.errors.clearFailed'))
  }
}

onMounted(async () => {
  await fetchSiteCurrency()
  await fetchProducts()
})
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
      <div class="space-y-1.5">
        <div class="mx-label">{{ t('admin.navItems.wholesalePrices') }}</div>
        <h1 class="text-2xl font-semibold tracking-tight">{{ t('admin.wholesalePrices.title') }}</h1>
      </div>
    </div>

    <div class="mx-panel p-4">
      <div class="flex flex-col gap-3 lg:flex-row lg:items-center">
        <div class="relative w-full lg:max-w-md">
          <Search class="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            v-model="searchQuery"
            class="pl-9"
            :placeholder="t('admin.wholesalePrices.searchPlaceholder')"
            @input="debouncedSearch"
            @keyup.enter="handleSearch"
          />
        </div>
        <div class="w-full lg:w-56">
          <Select v-model="wholesaleStatus" @update:modelValue="handleStatusChange">
            <SelectTrigger class="h-9 w-full">
              <SelectValue :placeholder="t('admin.wholesalePrices.statusFilter')" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">{{ t('admin.wholesalePrices.statusAll') }}</SelectItem>
              <SelectItem value="enabled">{{ t('admin.wholesalePrices.statusEnabled') }}</SelectItem>
              <SelectItem value="disabled">{{ t('admin.wholesalePrices.statusDisabled') }}</SelectItem>
            </SelectContent>
          </Select>
        </div>
        <Button variant="outline" size="sm" class="h-9 w-full rounded-none sm:w-auto" @click="resetFilters">
          {{ t('admin.common.reset') }}
        </Button>
      </div>
    </div>

    <div class="mx-panel overflow-x-auto">
      <Table class="min-w-[960px]">
        <TableHeader class="border-b border-border bg-muted/40 font-mono text-[11px] uppercase tracking-[0.16em] text-muted-foreground">
          <TableRow>
            <TableHead class="px-6 py-3">{{ t('admin.wholesalePrices.table.id') }}</TableHead>
            <TableHead class="min-w-[320px] px-6 py-3">{{ t('admin.wholesalePrices.table.product') }}</TableHead>
            <TableHead class="px-6 py-3 text-right">{{ t('admin.wholesalePrices.table.price') }}</TableHead>
            <TableHead class="min-w-[260px] px-6 py-3">{{ t('admin.wholesalePrices.table.tiers') }}</TableHead>
            <TableHead class="px-6 py-3">{{ t('admin.wholesalePrices.table.status') }}</TableHead>
            <TableHead class="px-6 py-3 text-right">{{ t('admin.wholesalePrices.table.action') }}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody class="divide-y divide-border">
          <TableRow v-if="loading">
            <TableCell :colspan="6" class="p-0">
              <TableSkeleton :columns="6" :rows="5" />
            </TableCell>
          </TableRow>
          <TableRow v-else-if="products.length === 0">
            <TableCell colspan="6" class="px-6 py-10 text-center">
              <span class="mx-label-dim">{{ t('admin.wholesalePrices.empty') }}</span>
            </TableCell>
          </TableRow>
          <TableRow v-for="product in products" v-else :key="product.id" class="hover:bg-muted/30">
            <TableCell class="px-6 py-4">
              <IdCell :value="product.id" />
            </TableCell>
            <TableCell class="px-6 py-4">
              <div class="flex min-w-[320px] items-center gap-4">
                <div class="flex h-12 w-12 shrink-0 items-center justify-center overflow-hidden rounded-sm border border-border bg-muted/40 text-xs text-muted-foreground">
                  <img v-if="getFirstImageUrl(product.images)" :src="getFirstImageUrl(product.images)" class="h-full w-full object-cover" />
                  <span v-else>{{ t('admin.common.noImage') }}</span>
                </div>
                <div class="min-w-0 flex-1">
                  <div class="break-words font-medium text-foreground">{{ productName(product) }}</div>
                  <div class="break-all font-mono text-xs text-muted-foreground">{{ product.slug }}</div>
                </div>
              </div>
            </TableCell>
            <TableCell class="px-6 py-4 text-right font-mono tabular-nums text-foreground">
              {{ formatPrice(product.price_amount) }}
            </TableCell>
            <TableCell class="px-6 py-4">
              <div class="max-w-[360px] break-words font-mono text-sm tabular-nums" :class="hasWholesalePrices(product) ? 'text-success' : 'text-muted-foreground'">
                {{ formatWholesaleSummary(product) }}
              </div>
            </TableCell>
            <TableCell class="px-6 py-4">
              <span
                class="inline-flex items-center gap-1 rounded-sm border px-2 py-0.5 font-mono text-[11px] uppercase tracking-wider"
                :class="hasWholesalePrices(product) ? 'border-success/30 bg-success/10 text-success' : 'border-border bg-muted/40 text-muted-foreground'"
              >
                <BadgePercent class="h-3.5 w-3.5" />
                {{ hasWholesalePrices(product) ? t('admin.wholesalePrices.status.enabled') : t('admin.wholesalePrices.status.disabled') }}
              </span>
            </TableCell>
            <TableCell class="px-6 py-4 text-right">
              <div class="flex justify-end gap-2">
                <Button size="sm" variant="outline" class="rounded-none" @click="openConfigureModal(product)">
                  {{ t('admin.wholesalePrices.actions.configure') }}
                </Button>
                <Button
                  v-if="hasWholesalePrices(product)"
                  size="sm"
                  variant="destructive"
                  class="rounded-none"
                  @click="clearWholesalePrices(product)"
                >
                  {{ t('admin.wholesalePrices.actions.clear') }}
                </Button>
              </div>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>

      <ListPagination
        :page="pagination.page"
        :total-page="pagination.total_page"
        :total="pagination.total"
        :page-size="pagination.page_size"
        :page-size-options="pageSizeOptions"
        @change-page="changePage"
        @change-page-size="changePageSize"
      />
    </div>

    <Dialog v-model:open="showModal">
      <DialogScrollContent class="mx-panel mx-corner max-w-2xl">
        <DialogHeader>
          <DialogTitle class="font-mono text-sm uppercase tracking-[0.16em]">{{ t('admin.wholesalePrices.modal.title') }}</DialogTitle>
        </DialogHeader>

        <div v-if="editingProduct" class="space-y-5">
          <div class="rounded-sm border border-border bg-muted/20 p-4">
            <div class="mx-label-dim">{{ t('admin.wholesalePrices.modal.productInfo') }}</div>
            <div class="mt-2 flex flex-col gap-1 text-sm">
              <div class="font-medium text-foreground">#{{ editingProduct.id }} {{ productName(editingProduct) }}</div>
              <div class="break-all font-mono text-xs text-muted-foreground">{{ editingProduct.slug }}</div>
              <div class="font-mono text-xs tabular-nums text-muted-foreground">{{ formatPrice(editingProduct.price_amount) }}</div>
            </div>
          </div>

          <div class="rounded-sm border border-info/30 bg-info/10 p-4">
            <div class="flex items-start gap-3">
              <CircleHelp class="mt-0.5 h-4 w-4 shrink-0 text-info" />
              <div class="min-w-0">
                <div class="mx-label">{{ t('admin.wholesalePrices.modal.ruleTitle') }}</div>
                <ul class="mt-2 space-y-1 text-xs leading-5 text-muted-foreground">
                  <li v-for="ruleKey in wholesaleRuleNoteKeys" :key="ruleKey">
                    {{ t(ruleKey) }}
                  </li>
                </ul>
              </div>
            </div>
          </div>

          <div v-if="showSkuPriceReference" class="rounded-sm border border-border bg-background p-4">
            <div class="flex items-start gap-3">
              <BadgePercent class="mt-0.5 h-4 w-4 shrink-0 text-success" />
              <div class="min-w-0">
                <div class="mx-label">{{ t('admin.wholesalePrices.modal.skuReferenceTitle') }}</div>
                <div class="mt-1 text-xs leading-5 text-muted-foreground">{{ t('admin.wholesalePrices.modal.skuReferenceDesc') }}</div>
              </div>
            </div>

            <div class="mt-3 grid gap-2">
              <div
                v-for="item in skuPriceReferences"
                :key="item.id"
                class="grid grid-cols-[minmax(0,1fr)_auto] gap-3 rounded-sm border border-border bg-muted/20 px-3 py-2"
              >
                <div class="min-w-0">
                  <div class="truncate text-sm font-medium text-foreground">{{ item.label }}</div>
                  <div v-if="item.code" class="truncate font-mono text-[11px] text-muted-foreground">{{ item.code }}</div>
                </div>
                <div class="text-right">
                  <div class="font-mono text-sm tabular-nums text-foreground">{{ item.priceText }}</div>
                  <div
                    class="text-[11px]"
                    :class="item.tierApplies === true ? 'text-success' : 'text-muted-foreground'"
                  >
                    {{
                      item.tierApplies === null
                        ? t('admin.wholesalePrices.modal.skuReferencePending')
                        : item.tierApplies
                          ? t('admin.wholesalePrices.modal.skuReferenceApplies')
                          : t('admin.wholesalePrices.modal.skuReferenceNotApplies')
                    }}
                  </div>
                </div>
              </div>
            </div>
          </div>

          <div class="space-y-3">
            <div class="flex items-center justify-between">
              <div class="mx-label">{{ t('admin.wholesalePrices.table.tiers') }}</div>
              <Button type="button" size="sm" variant="outline" class="rounded-none" @click="addTier">
                {{ t('admin.wholesalePrices.actions.addTier') }}
              </Button>
            </div>

            <div v-if="tierForm.length === 0" class="rounded-sm border border-dashed border-border p-4 text-xs text-muted-foreground">
              {{ t('admin.wholesalePrices.modal.empty') }}
            </div>

            <div
              v-for="(tier, index) in tierForm"
              :key="`wholesale-tier-${index}`"
              class="grid grid-cols-1 gap-3 rounded-sm border border-border bg-background p-4 md:grid-cols-[1.2fr_1fr_1fr_auto] md:items-end"
            >
              <div>
                <label class="mx-label-dim mb-1.5 block">
                  {{ t('admin.wholesalePrices.modal.skuScope') }}
                </label>
                <Select v-model="tier.sku_id">
                  <SelectTrigger class="h-9 w-full">
                    <SelectValue :placeholder="t('admin.wholesalePrices.modal.skuAll')" />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="all">{{ t('admin.wholesalePrices.modal.skuAll') }}</SelectItem>
                    <SelectItem
                      v-for="sku in activeSkuOptions"
                      :key="sku.id"
                      :value="skuScopeValue(sku)"
                    >
                      {{ formatWholesaleSkuLabel(sku, String(locale || 'zh-CN')) }}
                    </SelectItem>
                    <SelectItem v-if="!isKnownSkuScope(tier.sku_id)" :value="String(tier.sku_id)">
                      {{ tierScopeLabel(tier.sku_id) }}
                    </SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div>
                <label class="mx-label-dim mb-1.5 block">
                  {{ t('admin.wholesalePrices.modal.minQuantity') }}
                </label>
                <Input
                  v-model.number="tier.min_quantity"
                  type="number"
                  min="1"
                  step="1"
                  :placeholder="t('admin.wholesalePrices.modal.minQuantityPlaceholder')"
                />
              </div>
              <div>
                <label class="mx-label-dim mb-1.5 block">
                  {{ t('admin.wholesalePrices.modal.unitPrice') }}
                </label>
                <Input
                  v-model.number="tier.unit_price"
                  type="number"
                  min="0"
                  step="0.01"
                  :placeholder="t('admin.wholesalePrices.modal.unitPricePlaceholder')"
                />
              </div>
              <Button type="button" size="sm" variant="destructive" class="rounded-none" @click="removeTier(index)">
                {{ t('admin.wholesalePrices.actions.removeTier') }}
              </Button>
            </div>
          </div>

          <div class="flex justify-end gap-2">
            <Button type="button" variant="outline" class="rounded-none" @click="closeModal">{{ t('admin.common.cancel') }}</Button>
            <Button type="button" class="mx-action" :disabled="submitting" @click="saveWholesalePrices">
              {{ submitting ? t('admin.wholesalePrices.actions.saving') : t('admin.wholesalePrices.actions.save') }}
            </Button>
          </div>
        </div>
      </DialogScrollContent>
    </Dialog>
  </div>
</template>

<style scoped>
/* MXAI: 直角发丝描边 + 主色 focus */
input,
textarea,
[role='combobox'] {
  border-radius: 0;
}

input:focus-visible,
textarea:focus-visible,
[role='combobox']:focus-visible {
  border-color: hsl(var(--primary) / 0.6);
  box-shadow: 0 0 0 1px hsl(var(--primary) / 0.35);
}
</style>

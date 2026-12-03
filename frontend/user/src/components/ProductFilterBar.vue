<template>
  <div class="mx-panel mb-5 rounded-sm border border-border bg-card px-3 py-3 md:px-4">
    <div class="flex flex-col gap-3 md:flex-row md:items-end md:gap-4">
      <!-- 排序 -->
      <label class="block min-w-0 md:w-44">
        <span class="mx-label-dim mb-1.5 block">{{ t('products.filterSort') }}</span>
        <Select :model-value="sortKey || DEFAULT_SORT" @update:model-value="onSortChange">
          <SelectTrigger class="h-9 w-full rounded-sm font-mono text-xs">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem v-for="option in sortOptions" :key="option.value" :value="option.value">
              {{ t(option.label) }}
            </SelectItem>
          </SelectContent>
        </Select>
      </label>

      <!-- 价格区间 -->
      <div class="min-w-0 md:w-64">
        <span class="mx-label-dim mb-1.5 block">{{ t('products.filterPriceRange') }}</span>
        <div class="flex items-center gap-2">
          <Input
            :model-value="priceMin"
            type="text"
            inputmode="decimal"
            class="h-9 rounded-sm font-mono text-xs"
            :placeholder="t('products.filterPriceMin')"
            :aria-label="t('products.filterPriceMin')"
            @update:model-value="onPriceInput('min', $event)"
            @keydown.enter="emitPrice"
            @blur="emitPrice"
          />
          <span class="flex-none text-muted-foreground">-</span>
          <Input
            :model-value="priceMax"
            type="text"
            inputmode="decimal"
            class="h-9 rounded-sm font-mono text-xs"
            :placeholder="t('products.filterPriceMax')"
            :aria-label="t('products.filterPriceMax')"
            @update:model-value="onPriceInput('max', $event)"
            @keydown.enter="emitPrice"
            @blur="emitPrice"
          />
        </div>
      </div>

      <!-- 标签 -->
      <label class="block min-w-0 md:w-52">
        <span class="mx-label-dim mb-1.5 block">{{ t('products.filterTag') }}</span>
        <Input
          :model-value="tag"
          type="text"
          class="h-9 rounded-sm text-xs"
          :placeholder="t('products.filterTagPlaceholder')"
          :aria-label="t('products.filterTag')"
          @update:model-value="onTagInput"
          @keydown.enter="emitTag"
          @blur="emitTag"
        />
      </label>

      <div class="flex items-center justify-between gap-3 md:ml-auto md:justify-end">
        <span v-if="hasActiveFilters" class="mx-dot flex-none" aria-hidden="true"></span>
        <Button
          variant="outline"
          size="sm"
          class="h-9 rounded-sm font-mono text-xs uppercase tracking-[0.08em]"
          :disabled="!hasActiveFilters"
          @click="$emit('clear')"
        >
          {{ t('products.clearFilters') }}
        </Button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import type { ProductSortKey } from '../composables/useProductList'

const props = defineProps<{
  sortKey: ProductSortKey
  priceMin: string
  priceMax: string
  tag: string
  hasActiveFilters: boolean
}>()

const emit = defineEmits<{
  (e: 'update:sortKey', value: ProductSortKey): void
  (e: 'update:priceRange', value: { min: string; max: string }): void
  (e: 'update:tag', value: string): void
  (e: 'clear'): void
}>()

const { t } = useI18n()

// 后端白名单之外的排序键会回退默认排序，因此「默认」用一个不在白名单里的稳定值表示。
const DEFAULT_SORT = 'default'

const sortOptions: Array<{ value: string; label: string }> = [
  { value: DEFAULT_SORT, label: 'products.sortDefault' },
  { value: 'price_asc', label: 'products.sortPriceAsc' },
  { value: 'price_desc', label: 'products.sortPriceDesc' },
  { value: 'newest', label: 'products.sortNewest' },
]

// 输入框保留本地草稿，提交（回车/失焦/排序切换）时才上抛，避免每敲一个字符就请求一次。
const draftMin = ref(props.priceMin)
const draftMax = ref(props.priceMax)
const draftTag = ref(props.tag)

watch(
  () => [props.priceMin, props.priceMax, props.tag] as const,
  ([min, max, tag]) => {
    draftMin.value = min
    draftMax.value = max
    draftTag.value = tag
  },
)

const onSortChange = (value: unknown) => {
  emit('update:sortKey', value === DEFAULT_SORT ? '' : (value as ProductSortKey))
}

const onPriceInput = (field: 'min' | 'max', value: string | number) => {
  const text = String(value ?? '')
  if (field === 'min') draftMin.value = text
  else draftMax.value = text
}

const PRICE_PATTERN = /^\d+(\.\d+)?$/

const normalizePriceDraft = (value: string) => {
  const trimmed = value.trim()
  return PRICE_PATTERN.test(trimmed) ? trimmed : ''
}

const emitPrice = () => {
  // 非法输入（含负数、表达式）在本地就清空，和后端「非法值按未传处理」的口径保持一致。
  draftMin.value = normalizePriceDraft(draftMin.value)
  draftMax.value = normalizePriceDraft(draftMax.value)
  emit('update:priceRange', { min: draftMin.value, max: draftMax.value })
}

const onTagInput = (value: string | number) => {
  draftTag.value = String(value ?? '')
}

const emitTag = () => {
  emit('update:tag', draftTag.value)
}
</script>

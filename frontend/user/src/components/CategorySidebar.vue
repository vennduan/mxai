<template>
  <!-- Mobile Filter Button -->
  <Button variant="outline" @click="$emit('update:showDrawer', true)"
    class="lg:hidden w-full justify-between gap-2 rounded-sm text-sm min-h-[44px]">
    <span class="flex items-center gap-2">
      <Filter class="w-4 h-4" />
      {{ t('products.filter') }}
    </span>
    <span v-if="selectedCategory" class="mx-dot"></span>
  </Button>

  <!-- Mobile Filter Drawer Overlay -->
  <Transition
    enter-active-class="transition duration-300 ease-out"
    enter-from-class="opacity-0"
    enter-to-class="opacity-100"
    leave-active-class="transition duration-200 ease-in"
    leave-from-class="opacity-100"
    leave-to-class="opacity-0">
    <div v-if="showDrawer" class="lg:hidden fixed inset-0 z-40 bg-black/60 cursor-pointer"
      @click="$emit('update:showDrawer', false)" style="overscroll-behavior: none;"></div>
  </Transition>

  <!-- Mobile Filter Drawer -->
  <Transition
    enter-active-class="transition duration-300 ease-out"
    enter-from-class="-translate-x-full"
    enter-to-class="translate-x-0"
    leave-active-class="transition duration-200 ease-in"
    leave-from-class="translate-x-0"
    leave-to-class="-translate-x-full">
    <div v-if="showDrawer"
      class="lg:hidden fixed left-0 top-0 bottom-0 z-50 w-72 max-w-[80vw] bg-card/95 backdrop-blur-xl border-r border-border overflow-y-auto"
      style="overscroll-behavior: none;">
      <div class="p-6">
        <div class="flex items-center justify-between mb-6">
          <span class="mx-label">
            {{ showSearch ? t('products.filter') : t('products.categories') }}
          </span>
          <Button variant="ghost" size="icon" class="min-w-[44px] min-h-[44px] [&_svg]:size-5" @click="$emit('update:showDrawer', false)">
            <X />
          </Button>
        </div>

        <!-- Search in drawer (only for Products page mode) -->
        <div v-if="showSearch" class="mb-6">
          <label class="mx-label-dim block">
            {{ t('products.searchLabel') }}
          </label>
          <div class="mt-3 flex items-center gap-2">
            <Input :model-value="searchQuery" @update:model-value="$emit('update:searchQuery', String($event))" type="text"
              class="min-w-0 flex-1"
              :placeholder="t('products.searchPlaceholder')" />
            <Button v-if="searchQuery" variant="secondary" size="sm" type="button" class="shrink-0 whitespace-nowrap rounded-sm text-xs" @click="$emit('clearSearch')">
              {{ t('common.cancel') }}
            </Button>
          </div>
        </div>

        <h2 v-if="showSearch" class="text-base font-bold tracking-tight mb-4 text-foreground">{{ t('products.categories') }}</h2>

        <!-- Category List -->
        <ul class="space-y-1">
          <li>
            <button @click="$emit('selectCategory', null, true)"
              class="w-full text-left px-3 py-2.5 rounded-sm transition-colors duration-200 border min-h-[44px] font-mono text-[12px] uppercase tracking-[0.12em]"
              :class="selectedCategory === null
                ? 'border-primary/50 bg-primary/10 text-primary'
                : 'border-transparent text-muted-foreground hover:text-foreground hover:bg-secondary'">
              {{ t('products.allCategories') }}
            </button>
          </li>
          <li v-for="group in categories" :key="group.id">
            <div class="space-y-1">
              <div class="flex items-stretch gap-1.5">
                <button @click="$emit('selectCategory', group.id, true)"
                  class="flex-1 min-w-0 text-left px-3 py-2.5 rounded-sm transition-colors duration-200 border flex items-center gap-2 min-h-[44px]"
                  :class="selectedCategory === group.id
                    ? 'border-primary/50 bg-primary/10 text-primary'
                    : 'border-transparent text-muted-foreground hover:text-foreground hover:bg-secondary'">
                  <img v-if="group.icon" :src="getImageUrl(group.icon)"
                    :alt="getLocalizedText(group.name)"
                    loading="lazy" class="h-4 w-4 object-cover" />
                  <span class="truncate">{{ getLocalizedText(group.name) }}</span>
                </button>
                <button
                  v-if="group.children.length > 0"
                  type="button"
                  class="h-10 w-10 shrink-0 self-center rounded-sm border border-border bg-card flex items-center justify-center transition-colors duration-200 hover:border-primary/50 hover:text-primary"
                  :class="expandedParentIds.includes(group.id) ? 'border-primary/50 text-primary bg-primary/10' : 'text-muted-foreground'"
                  @click.stop="$emit('toggleParent', group.id)"
                >
                  <ChevronRight class="w-4 h-4 transition-transform duration-200"
                    :class="expandedParentIds.includes(group.id) ? 'rotate-90' : ''" />
                </button>
              </div>
              <ul v-if="group.children.length > 0 && expandedParentIds.includes(group.id)" class="space-y-1 pl-3">
                <li v-for="child in group.children" :key="child.id">
                  <button @click="$emit('selectCategory', child.id, true)"
                    class="w-full text-left px-3 py-2.5 rounded-sm transition-colors duration-200 border flex items-center gap-2 min-h-[44px]"
                    :class="selectedCategory === child.id
                      ? 'border-primary/50 bg-primary/10 text-primary'
                      : 'border-transparent text-muted-foreground hover:text-foreground hover:bg-secondary'">
                    <img v-if="child.icon" :src="getImageUrl(child.icon)"
                      :alt="getLocalizedText(child.name)"
                      loading="lazy" class="h-4 w-4 object-cover" />
                    <span class="truncate">{{ getLocalizedText(child.name) }}</span>
                  </button>
                </li>
              </ul>
            </div>
          </li>
        </ul>
      </div>
    </div>
  </Transition>

  <!-- Desktop Sidebar -->
  <aside class="hidden lg:block flex-shrink-0" :class="compact ? 'lg:w-60' : 'lg:w-64'">
    <div class="mx-panel sticky top-24" :class="compact ? 'p-5' : 'p-6'">
      <!-- Search (desktop, only for Products page) -->
      <div v-if="showSearch" :class="compact ? 'mb-4' : 'mb-6'">
        <label class="mx-label-dim block">
          {{ t('products.searchLabel') }}
        </label>
        <div class="mt-3 flex items-center gap-2">
          <Input :model-value="searchQuery" @update:model-value="$emit('update:searchQuery', String($event))" type="text"
            class="min-w-0 flex-1"
            :placeholder="t('products.searchPlaceholder')" />
          <Button v-if="searchQuery" variant="secondary" size="sm" type="button" class="shrink-0 whitespace-nowrap rounded-sm text-xs" @click="$emit('clearSearch')">
            {{ t('common.cancel') }}
          </Button>
        </div>
      </div>

      <h2 :class="compact ? 'text-base font-bold mb-4' : 'text-lg font-bold mb-6'"
        class="text-foreground tracking-tight">
        {{ t('products.categories') }}
      </h2>

      <ul :class="compact ? 'space-y-1' : 'space-y-1.5'">
        <li>
          <button @click="$emit('selectCategory', null)"
            class="w-full text-left rounded-sm transition-colors duration-200 border font-mono text-[12px] uppercase tracking-[0.12em]"
            :class="[
              compact ? 'px-3 py-2.5 text-sm' : 'px-3 py-2.5 text-[13px]',
              selectedCategory === null
                ? 'border-primary/50 bg-primary/10 text-primary'
                : 'border-transparent text-muted-foreground hover:text-foreground hover:bg-secondary'
            ]">
            {{ t('products.allCategories') }}
          </button>
        </li>
        <li v-for="group in categories" :key="group.id">
          <div :class="compact ? 'space-y-1' : 'space-y-1.5'">
            <div class="flex items-stretch gap-1.5">
              <button @click="$emit('selectCategory', group.id)"
                class="flex-1 min-w-0 text-left rounded-sm transition-colors duration-200 border flex items-center gap-2"
                :class="[
                  compact ? 'px-3 py-2.5 text-sm' : 'px-3 py-2.5 text-[13px]',
                  selectedCategory === group.id
                    ? 'border-primary/50 bg-primary/10 text-primary'
                    : 'border-transparent text-muted-foreground hover:text-foreground hover:bg-secondary'
                ]">
                <img v-if="group.icon" :src="getImageUrl(group.icon)"
                  :alt="getLocalizedText(group.name)"
                  loading="lazy" :class="compact ? 'h-4 w-4' : 'h-5 w-5'"
                  class="object-cover" />
                <span class="truncate">{{ getLocalizedText(group.name) }}</span>
              </button>
              <button
                v-if="group.children.length > 0"
                type="button"
                class="shrink-0 self-center rounded-sm border border-border bg-card flex items-center justify-center transition-colors duration-200 hover:border-primary/50 hover:text-primary"
                :class="[
                  compact ? 'h-9 w-9' : 'h-10 w-10',
                  expandedParentIds.includes(group.id) ? 'border-primary/50 text-primary bg-primary/10' : 'text-muted-foreground'
                ]"
                @click.stop="$emit('toggleParent', group.id)"
              >
                <ChevronRight :class="[
                    compact ? 'w-3.5 h-3.5' : 'w-4 h-4',
                    expandedParentIds.includes(group.id) ? 'rotate-90' : ''
                  ]"
                  class="transition-transform duration-200" />
              </button>
            </div>
            <ul v-if="group.children.length > 0 && expandedParentIds.includes(group.id)"
              class="space-y-1 pl-3">
              <li v-for="child in group.children" :key="child.id">
                <button @click="$emit('selectCategory', child.id)"
                  class="w-full text-left rounded-sm transition-colors duration-200 border flex items-center gap-2"
                  :class="[
                    compact ? 'px-3 py-2.5 text-sm' : 'px-3 py-2.5 text-[13px]',
                    selectedCategory === child.id
                      ? 'border-primary/50 bg-primary/10 text-primary'
                      : 'border-transparent text-muted-foreground hover:text-foreground hover:bg-secondary'
                  ]">
                  <img v-if="child.icon" :src="getImageUrl(child.icon)"
                    :alt="getLocalizedText(child.name)"
                    loading="lazy" :class="compact ? 'h-4 w-4' : 'h-5 w-5'"
                    class="object-cover" />
                  <span class="truncate">{{ getLocalizedText(child.name) }}</span>
                </button>
              </li>
            </ul>
          </div>
        </li>
      </ul>
    </div>
  </aside>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Filter, X, ChevronRight } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { getImageUrl } from '../utils/image'
import { useLocalized } from '../composables/useProduct'
import type { CategoryGroup } from '../utils/category'

const { t } = useI18n()
const { getLocalizedText } = useLocalized()

defineProps<{
  categories: CategoryGroup[]
  selectedCategory: number | null
  expandedParentIds: number[]
  showDrawer: boolean
  compact?: boolean
  showSearch?: boolean
  searchQuery?: string
}>()

defineEmits<{
  'selectCategory': [categoryId: number | null, closeDrawer?: boolean]
  'toggleParent': [categoryId: number]
  'update:showDrawer': [value: boolean]
  'update:searchQuery': [value: string]
  'clearSearch': []
}>()
</script>

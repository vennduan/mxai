<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useDebounceFn } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { adminAPI } from '@/api/admin'
import type { AdminResellerLedgerEntry } from '@/api/types'
import {
  RESELLER_LEDGER_STATUS_AVAILABLE,
  RESELLER_LEDGER_STATUS_CANCELED,
  RESELLER_LEDGER_STATUS_LOCKED,
  RESELLER_LEDGER_STATUS_PENDING_CONFIRM,
  RESELLER_LEDGER_STATUS_WITHDRAWN,
  RESELLER_LEDGER_TYPE_MANUAL_ADJUST,
  RESELLER_LEDGER_TYPE_ORDER_PROFIT,
  RESELLER_LEDGER_TYPE_REFUND_DEDUCT,
  RESELLER_LEDGER_TYPE_WITHDRAW_LOCK,
  RESELLER_LEDGER_TYPE_WITHDRAW_PAID,
} from '@/constants/reseller'
import IdCell from '@/components/IdCell.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import TableSkeleton from '@/components/TableSkeleton.vue'
import ListPagination from '@/components/ListPagination.vue'
import { useListRefresh, type ListFetchOptions } from '@/composables/useListRefresh'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { formatDate, toRFC3339 } from '@/utils/format'
import ComplianceGuardWrapper from '@/components/ComplianceGuardWrapper.vue'
import { adminUrl } from '@/utils/adminBase'

const { t } = useI18n()
const route = useRoute()
const loading = ref(true)
const { refreshing, refreshList } = useListRefresh()
const rows = ref<AdminResellerLedgerEntry[]>([])
const pagination = ref({
  page: 1,
  page_size: 20,
  total: 0,
  total_page: 1,
})

const filters = reactive({
  keyword: '',
  resellerId: '',
  userId: '',
  orderId: '',
  orderNo: '',
  type: '__all__',
  status: '__all__',
  createdFrom: '',
  createdTo: '',
})

const queryString = (value: unknown) => (Array.isArray(value) ? value[0] : value)

const initFiltersFromQuery = () => {
  const resellerId = String(queryString(route.query.reseller_id) || '').trim()
  if (resellerId) filters.resellerId = resellerId
}

const normalizeFilterValue = (value: string) => (value === '__all__' ? '' : value)
const pageSizeOptions = [10, 20, 50, 100]
const userDetailLink = (userId: number) => adminUrl(`/users/${userId}`)
const orderLink = (orderNo: string) => adminUrl(`/orders?order_no=${encodeURIComponent(orderNo)}`)

const fetchRows = async (page = 1, options: ListFetchOptions = {}) => {
  if (!options.preserveRows) loading.value = true
  try {
    const response = await adminAPI.getResellerLedgerEntries({
      page,
      page_size: pagination.value.page_size,
      keyword: filters.keyword || undefined,
      reseller_id: filters.resellerId || undefined,
      user_id: filters.userId || undefined,
      order_id: filters.orderId || undefined,
      order_no: filters.orderNo || undefined,
      type: normalizeFilterValue(filters.type) || undefined,
      status: normalizeFilterValue(filters.status) || undefined,
      created_from: toRFC3339(filters.createdFrom),
      created_to: toRFC3339(filters.createdTo),
    })
    rows.value = response.data.data || []
    pagination.value = response.data.pagination || pagination.value
  } catch {
    if (!options.preserveRows) rows.value = []
  } finally {
    if (!options.preserveRows) loading.value = false
  }
}

const handleSearch = () => {
  fetchRows(1, { preserveRows: true })
}
const debouncedSearch = useDebounceFn(handleSearch, 300)

const refreshCurrentPage = () => {
  refreshList(() => fetchRows(pagination.value.page, { preserveRows: true }))
}

const changePage = (page: number) => {
  if (page < 1 || page > pagination.value.total_page) return
  fetchRows(page)
}

const changePageSize = (size: number) => {
  if (size === pagination.value.page_size) return
  pagination.value.page_size = size
  fetchRows(1)
}

const resolveResellerUserID = (item: AdminResellerLedgerEntry) => Number(item?.profile?.user_id || item?.profile?.user?.id || 0)

const ledgerTypeLabel = (type?: string) => {
  if (type === RESELLER_LEDGER_TYPE_ORDER_PROFIT) return t('admin.resellerLedgerEntries.types.order_profit')
  if (type === RESELLER_LEDGER_TYPE_REFUND_DEDUCT) return t('admin.resellerLedgerEntries.types.refund_deduct')
  if (type === RESELLER_LEDGER_TYPE_MANUAL_ADJUST) return t('admin.resellerLedgerEntries.types.manual_adjust')
  if (type === RESELLER_LEDGER_TYPE_WITHDRAW_LOCK) return t('admin.resellerLedgerEntries.types.withdraw_lock')
  if (type === RESELLER_LEDGER_TYPE_WITHDRAW_PAID) return t('admin.resellerLedgerEntries.types.withdraw_paid')
  return type || '-'
}

const statusLabel = (status?: string) => {
  if (status === RESELLER_LEDGER_STATUS_PENDING_CONFIRM) return t('admin.resellerLedgerEntries.status.pending_confirm')
  if (status === RESELLER_LEDGER_STATUS_AVAILABLE) return t('admin.resellerLedgerEntries.status.available')
  if (status === RESELLER_LEDGER_STATUS_LOCKED) return t('admin.resellerLedgerEntries.status.locked')
  if (status === RESELLER_LEDGER_STATUS_WITHDRAWN) return t('admin.resellerLedgerEntries.status.withdrawn')
  if (status === RESELLER_LEDGER_STATUS_CANCELED) return t('admin.resellerLedgerEntries.status.canceled')
  return status || '-'
}

const statusClass = (status?: string) => {
  if (status === RESELLER_LEDGER_STATUS_PENDING_CONFIRM) return 'border-warning/30 bg-warning/10 text-warning'
  if (status === RESELLER_LEDGER_STATUS_AVAILABLE) return 'border-success/30 bg-success/10 text-success'
  if (status === RESELLER_LEDGER_STATUS_LOCKED) return 'border-info/30 bg-info/10 text-info'
  if (status === RESELLER_LEDGER_STATUS_WITHDRAWN) return 'border-border bg-muted/40 text-muted-foreground'
  if (status === RESELLER_LEDGER_STATUS_CANCELED) return 'border-destructive/30 bg-destructive/10 text-destructive'
  return 'border-border bg-muted/40 text-muted-foreground'
}

onMounted(() => {
  initFiltersFromQuery()
  fetchRows()
})
</script>

<template>
  <ComplianceGuardWrapper>
    <div class="space-y-6">
      <div class="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
        <div class="space-y-1.5">
          <div class="mx-label">{{ t('admin.navItems.resellerLedgerEntries') }}</div>
          <h1 class="text-2xl font-semibold tracking-tight">{{ t('admin.resellerLedgerEntries.title') }}</h1>
        </div>
      </div>

      <div class="mx-panel p-4">
        <div class="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-center">
          <div class="w-full md:w-56">
            <Input v-model="filters.keyword" :placeholder="t('admin.resellerLedgerEntries.filters.keyword')" @update:modelValue="debouncedSearch"  class="rounded-none"/>
          </div>
          <div class="w-full md:w-36">
            <Input v-model="filters.resellerId" :placeholder="t('admin.resellerLedgerEntries.filters.resellerId')" @update:modelValue="debouncedSearch"  class="rounded-none"/>
          </div>
          <div class="w-full md:w-32">
            <Input v-model="filters.userId" :placeholder="t('admin.resellerLedgerEntries.filters.userId')" @update:modelValue="debouncedSearch"  class="rounded-none"/>
          </div>
          <div class="w-full md:w-36">
            <Input v-model="filters.orderId" :placeholder="t('admin.resellerLedgerEntries.filters.orderId')" @update:modelValue="debouncedSearch"  class="rounded-none"/>
          </div>
          <div class="w-full md:w-52">
            <Input v-model="filters.orderNo" :placeholder="t('admin.resellerLedgerEntries.filters.orderNo')" @update:modelValue="debouncedSearch"  class="rounded-none"/>
          </div>
          <div class="w-full md:w-44">
            <Select v-model="filters.type" @update:modelValue="handleSearch">
              <SelectTrigger class="rounded-none h-9 w-full">
                <SelectValue :placeholder="t('admin.resellerLedgerEntries.filters.typeAll')" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="__all__">{{ t('admin.resellerLedgerEntries.filters.typeAll') }}</SelectItem>
                <SelectItem :value="RESELLER_LEDGER_TYPE_ORDER_PROFIT">{{ t('admin.resellerLedgerEntries.types.order_profit') }}</SelectItem>
                <SelectItem :value="RESELLER_LEDGER_TYPE_REFUND_DEDUCT">{{ t('admin.resellerLedgerEntries.types.refund_deduct') }}</SelectItem>
                <SelectItem :value="RESELLER_LEDGER_TYPE_MANUAL_ADJUST">{{ t('admin.resellerLedgerEntries.types.manual_adjust') }}</SelectItem>
                <SelectItem :value="RESELLER_LEDGER_TYPE_WITHDRAW_LOCK">{{ t('admin.resellerLedgerEntries.types.withdraw_lock') }}</SelectItem>
                <SelectItem :value="RESELLER_LEDGER_TYPE_WITHDRAW_PAID">{{ t('admin.resellerLedgerEntries.types.withdraw_paid') }}</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div class="w-full md:w-44">
            <Select v-model="filters.status" @update:modelValue="handleSearch">
              <SelectTrigger class="rounded-none h-9 w-full">
                <SelectValue :placeholder="t('admin.resellerLedgerEntries.filters.statusAll')" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="__all__">{{ t('admin.resellerLedgerEntries.filters.statusAll') }}</SelectItem>
                <SelectItem :value="RESELLER_LEDGER_STATUS_PENDING_CONFIRM">{{ t('admin.resellerLedgerEntries.status.pending_confirm') }}</SelectItem>
                <SelectItem :value="RESELLER_LEDGER_STATUS_AVAILABLE">{{ t('admin.resellerLedgerEntries.status.available') }}</SelectItem>
                <SelectItem :value="RESELLER_LEDGER_STATUS_LOCKED">{{ t('admin.resellerLedgerEntries.status.locked') }}</SelectItem>
                <SelectItem :value="RESELLER_LEDGER_STATUS_WITHDRAWN">{{ t('admin.resellerLedgerEntries.status.withdrawn') }}</SelectItem>
                <SelectItem :value="RESELLER_LEDGER_STATUS_CANCELED">{{ t('admin.resellerLedgerEntries.status.canceled') }}</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div class="flex w-full flex-col gap-2 md:w-auto md:flex-row md:flex-wrap md:items-center">
            <span class="text-xs text-muted-foreground whitespace-nowrap">{{ t('admin.resellerLedgerEntries.filters.createdRange') }}</span>
            <Input v-model="filters.createdFrom" type="datetime-local" class="rounded-none h-9 w-full md:w-auto" @update:modelValue="handleSearch" />
            <span class="hidden text-muted-foreground md:inline">-</span>
            <Input v-model="filters.createdTo" type="datetime-local" class="rounded-none h-9 w-full md:w-auto" @update:modelValue="handleSearch" />
          </div>
          <div class="hidden flex-1 sm:block"></div>
          <Button size="sm" variant="outline" class="w-full rounded-none sm:w-auto" :disabled="refreshing" @click="refreshCurrentPage">{{ t('admin.common.refresh') }}</Button>
        </div>
      </div>

      <div class="mx-panel overflow-x-auto">
        <Table class="min-w-[1120px]">
          <TableHeader class="border-b border-border bg-muted/40 font-mono text-[11px] uppercase tracking-[0.16em] text-muted-foreground">
            <TableRow>
              <TableHead class="px-6 py-3">{{ t('admin.resellerLedgerEntries.table.id') }}</TableHead>
              <TableHead class="min-w-[180px] px-6 py-3">{{ t('admin.resellerLedgerEntries.table.reseller') }}</TableHead>
              <TableHead class="min-w-[160px] px-6 py-3">{{ t('admin.resellerLedgerEntries.table.orderNo') }}</TableHead>
              <TableHead class="min-w-[110px] px-6 py-3">{{ t('admin.resellerLedgerEntries.table.type') }}</TableHead>
              <TableHead class="px-6 py-3 text-right">{{ t('admin.resellerLedgerEntries.table.amount') }}</TableHead>
              <TableHead class="px-6 py-3 text-right">{{ t('admin.resellerLedgerEntries.table.currency') }}</TableHead>
              <TableHead class="min-w-[110px] px-6 py-3">{{ t('admin.resellerLedgerEntries.table.status') }}</TableHead>
              <TableHead class="min-w-[140px] px-6 py-3">{{ t('admin.resellerLedgerEntries.table.availableAt') }}</TableHead>
              <TableHead class="min-w-[100px] px-6 py-3">{{ t('admin.resellerLedgerEntries.table.withdrawRequest') }}</TableHead>
              <TableHead class="min-w-[140px] px-6 py-3">{{ t('admin.resellerLedgerEntries.table.createdAt') }}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody class="divide-y divide-border">
            <TableRow v-if="loading">
              <TableCell :colspan="10" class="p-0">
                <TableSkeleton :columns="10" :rows="5" />
              </TableCell>
            </TableRow>
            <TableRow v-else-if="rows.length === 0">
              <TableCell colspan="10" class="px-6 py-10 text-center">
                <span class="mx-label-dim">{{ t('admin.resellerLedgerEntries.empty') }}</span>
              </TableCell>
            </TableRow>
            <TableRow v-for="item in rows" :key="item.id" class="hover:bg-muted/30">
              <TableCell class="px-6 py-4">
                <IdCell :value="item.id" />
              </TableCell>
              <TableCell class="min-w-[180px] px-6 py-4 text-xs text-muted-foreground">
                <div class="text-foreground break-words">{{ item?.profile?.user?.display_name || '-' }}</div>
                <div v-if="item?.profile?.user?.email" class="mt-0.5 break-all">{{ item.profile.user.email }}</div>
                <div class="mt-0.5 break-all">
                  <a
                    v-if="resolveResellerUserID(item) > 0"
                    :href="userDetailLink(resolveResellerUserID(item))"
                    target="_blank"
                    rel="noopener"
                    class="font-mono text-primary underline-offset-4 hover:underline"
                  >
                    #{{ resolveResellerUserID(item) }}
                  </a>
                  <span v-else class="font-mono text-foreground">-</span>
                  <span class="ml-1 font-mono text-muted-foreground">/ R#{{ item.reseller_id }}</span>
                </div>
              </TableCell>
              <TableCell class="min-w-[160px] px-6 py-4 font-mono text-xs text-foreground break-all">
                <a v-if="item?.order?.order_no" :href="orderLink(item.order.order_no)" target="_blank" rel="noopener" class="text-primary underline-offset-4 hover:underline">
                  {{ item.order.order_no }}
                </a>
                <span v-else>-</span>
              </TableCell>
              <TableCell class="min-w-[110px] px-6 py-4 text-xs text-foreground">{{ ledgerTypeLabel(item.type) }}</TableCell>
              <TableCell class="px-6 py-4 text-right font-mono text-xs tabular-nums text-foreground">{{ item.amount || '0.00' }}</TableCell>
              <TableCell class="px-6 py-4 text-right font-mono text-xs tabular-nums text-muted-foreground">{{ item.currency || '-' }}</TableCell>
              <TableCell class="min-w-[110px] px-6 py-4 text-xs">
                <span class="inline-flex items-center rounded-sm border px-2 py-0.5 font-mono text-[11px] uppercase tracking-wider" :class="statusClass(item.status)">
                  {{ statusLabel(item.status) }}
                </span>
              </TableCell>
              <TableCell class="min-w-[140px] px-6 py-4 text-xs text-muted-foreground">{{ formatDate(item.available_at) || '-' }}</TableCell>
              <TableCell class="min-w-[100px] px-6 py-4 font-mono text-xs text-foreground">
                <span v-if="item.withdraw_request_id">#{{ item.withdraw_request_id }}</span>
                <span v-else>-</span>
              </TableCell>
              <TableCell class="min-w-[140px] px-6 py-4 text-xs text-muted-foreground">{{ formatDate(item.created_at) }}</TableCell>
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
    </div>
  </ComplianceGuardWrapper>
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

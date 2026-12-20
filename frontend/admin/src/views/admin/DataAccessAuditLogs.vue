<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDebounceFn } from '@vueuse/core'
import { adminAPI, type AdminDataAccessLog } from '@/api/admin'
import IdCell from '@/components/IdCell.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import TableSkeleton from '@/components/TableSkeleton.vue'
import { useListRefresh, type ListFetchOptions } from '@/composables/useListRefresh'
import { notifyError } from '@/utils/notify'
import { formatDate, toRFC3339 } from '@/utils/format'

const { t, locale } = useI18n()
const { refreshing, refreshList } = useListRefresh()

// 页面文案随组件本地维护，与 AuthzAuditLogs.vue 同款；三语同步补齐。
// 表头刻意只有「访问事实」列（谁、取了什么类别/编号、多少行、何时），没有任何内容/明文列。
const messages = {
  'zh-CN': {
    title: '敏感数据访问审计',
    subtitle: '查看哪个管理员在何时取走了哪类数据的多少行；本表不记录被取走的内容本身。',
    filters: {
      operator: '操作管理员（用户名）',
      resourceNo: '订单号 / 资源编号',
      resourceId: '资源 ID',
      action: '动作',
      resourceType: '资源类型',
      createdFrom: '开始时间',
      createdTo: '结束时间',
      allActions: '全部动作',
      allTypes: '全部类型',
    },
    actions: {
      refresh: '刷新',
      search: '查询',
      reset: '重置',
      prev: '上一页',
      next: '下一页',
    },
    table: {
      id: 'ID',
      operator: '操作人',
      resourceType: '资源类型',
      resourceNo: '资源编号',
      resourceId: '资源 ID',
      action: '动作',
      recordCount: '行数',
      requestId: '请求 ID',
      createdAt: '时间',
      empty: '暂无访问审计记录',
    },
  },
  'zh-TW': {
    title: '敏感資料存取審計',
    subtitle: '查看哪個管理員在何時取走了哪類資料的多少行；本表不記錄被取走的內容本身。',
    filters: {
      operator: '操作管理員（使用者名稱）',
      resourceNo: '訂單號 / 資源編號',
      resourceId: '資源 ID',
      action: '動作',
      resourceType: '資源類型',
      createdFrom: '開始時間',
      createdTo: '結束時間',
      allActions: '全部動作',
      allTypes: '全部類型',
    },
    actions: {
      refresh: '重新整理',
      search: '查詢',
      reset: '重置',
      prev: '上一頁',
      next: '下一頁',
    },
    table: {
      id: 'ID',
      operator: '操作人',
      resourceType: '資源類型',
      resourceNo: '資源編號',
      resourceId: '資源 ID',
      action: '動作',
      recordCount: '行數',
      requestId: '請求 ID',
      createdAt: '時間',
      empty: '暫無存取審計記錄',
    },
  },
  'en-US': {
    title: 'Sensitive Data Access Audit',
    subtitle: 'See which admin took which kind of data, how many rows, and when; this table never stores the taken content itself.',
    filters: {
      operator: 'Operator (username)',
      resourceNo: 'Order No / Resource No',
      resourceId: 'Resource ID',
      action: 'Action',
      resourceType: 'Resource Type',
      createdFrom: 'Created From',
      createdTo: 'Created To',
      allActions: 'All Actions',
      allTypes: 'All Types',
    },
    actions: {
      refresh: 'Refresh',
      search: 'Search',
      reset: 'Reset',
      prev: 'Prev',
      next: 'Next',
    },
    table: {
      id: 'ID',
      operator: 'Operator',
      resourceType: 'Resource Type',
      resourceNo: 'Resource No',
      resourceId: 'Resource ID',
      action: 'Action',
      recordCount: 'Rows',
      requestId: 'Request ID',
      createdAt: 'Time',
      empty: 'No access audit records',
    },
  },
} as const

const text = computed(() => {
  if (locale.value === 'zh-TW') return messages['zh-TW']
  if (locale.value === 'en-US') return messages['en-US']
  return messages['zh-CN']
})

const loading = ref(false)
const logs = ref<AdminDataAccessLog[]>([])
const pagination = ref({ page: 1, page_size: 20, total: 0, total_page: 1 })

const filters = reactive({
  operator_username: '',
  resource_no: '',
  resource_id: '',
  action: '__all__',
  resource_type: '__all__',
  created_from: '',
  created_to: '',
})

const actionOptions = ['download']
const resourceTypeOptions = ['fulfillment']

const fetchLogs = async (page = 1, options: ListFetchOptions = {}) => {
  if (!options.preserveRows) loading.value = true
  try {
    const response = await adminAPI.listDataAccessLogs({
      page,
      page_size: pagination.value.page_size,
      operator_username: filters.operator_username || undefined,
      resource_no: filters.resource_no || undefined,
      resource_id: filters.resource_id || undefined,
      action: filters.action !== '__all__' ? filters.action || undefined : undefined,
      resource_type: filters.resource_type !== '__all__' ? filters.resource_type || undefined : undefined,
      created_from: toRFC3339(filters.created_from),
      created_to: toRFC3339(filters.created_to),
    })
    logs.value = Array.isArray(response.data.data) ? response.data.data : []
    pagination.value = response.data.pagination || pagination.value
  } catch (err: any) {
    if (!options.preserveRows) logs.value = []
    notifyError(err?.message || 'Fetch data access audit logs failed')
  } finally {
    if (!options.preserveRows) loading.value = false
  }
}

const handleSearch = () => fetchLogs(1, { preserveRows: true })
const debouncedSearch = useDebounceFn(handleSearch, 300)

const handleReset = () => {
  filters.operator_username = ''
  filters.resource_no = ''
  filters.resource_id = ''
  filters.action = '__all__'
  filters.resource_type = '__all__'
  filters.created_from = ''
  filters.created_to = ''
  fetchLogs(1, { preserveRows: true })
}

const refresh = () => refreshList(() => fetchLogs(pagination.value.page, { preserveRows: true }))

const changePage = (next: number) => {
  if (next < 1 || next > pagination.value.total_page) return
  fetchLogs(next)
}

onMounted(() => fetchLogs())
</script>

<template>
  <div class="space-y-6">
    <div class="min-w-0">
      <p class="mx-label">{{ t('admin.navItems.dataAccessAudit') }}</p>
      <h1 class="mt-1.5 text-2xl font-bold tracking-tight">{{ text.title }}</h1>
      <p class="mt-1 text-sm text-muted-foreground">{{ text.subtitle }}</p>
    </div>

    <section class="mx-panel p-4 space-y-3">
      <div class="grid gap-3 md:grid-cols-2 xl:grid-cols-4">
        <Input v-model="filters.operator_username" type="text" :placeholder="text.filters.operator" class="h-9" @update:modelValue="debouncedSearch" />
        <Input v-model="filters.resource_no" type="text" :placeholder="text.filters.resourceNo" class="h-9" @update:modelValue="debouncedSearch" />
        <Input v-model="filters.resource_id" type="number" min="1" :placeholder="text.filters.resourceId" class="h-9" @update:modelValue="debouncedSearch" />
        <Select v-model="filters.action" @update:modelValue="handleSearch">
          <SelectTrigger class="h-9">
            <SelectValue :placeholder="text.filters.allActions" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="__all__">{{ text.filters.allActions }}</SelectItem>
            <SelectItem v-for="item in actionOptions" :key="item" :value="item">{{ item }}</SelectItem>
          </SelectContent>
        </Select>
      </div>

      <div class="grid gap-3 md:grid-cols-2 xl:grid-cols-4">
        <Select v-model="filters.resource_type" @update:modelValue="handleSearch">
          <SelectTrigger class="h-9">
            <SelectValue :placeholder="text.filters.allTypes" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="__all__">{{ text.filters.allTypes }}</SelectItem>
            <SelectItem v-for="item in resourceTypeOptions" :key="item" :value="item">{{ item }}</SelectItem>
          </SelectContent>
        </Select>
        <Input v-model="filters.created_from" type="datetime-local" class="h-9" :placeholder="text.filters.createdFrom" @update:modelValue="handleSearch" />
        <Input v-model="filters.created_to" type="datetime-local" class="h-9" :placeholder="text.filters.createdTo" @update:modelValue="handleSearch" />
      </div>

      <div class="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-end">
        <Button size="sm" variant="outline" class="w-full sm:w-auto" @click="handleReset">{{ text.actions.reset }}</Button>
        <Button size="sm" variant="outline" class="w-full sm:w-auto" :disabled="refreshing" @click="refresh">{{ text.actions.refresh }}</Button>
        <Button size="sm" class="w-full sm:w-auto" @click="handleSearch">{{ text.actions.search }}</Button>
      </div>
    </section>

    <section class="mx-panel overflow-hidden overflow-x-auto">
      <Table class="min-w-[1000px]">
        <TableHeader class="border-b border-border bg-muted/20">
          <TableRow>
            <TableHead class="px-4 py-3">{{ text.table.id }}</TableHead>
            <TableHead class="min-w-[100px] px-4 py-3">{{ text.table.operator }}</TableHead>
            <TableHead class="min-w-[90px] px-4 py-3">{{ text.table.resourceType }}</TableHead>
            <TableHead class="min-w-[120px] px-4 py-3">{{ text.table.resourceNo }}</TableHead>
            <TableHead class="min-w-[90px] px-4 py-3">{{ text.table.resourceId }}</TableHead>
            <TableHead class="min-w-[90px] px-4 py-3">{{ text.table.action }}</TableHead>
            <TableHead class="min-w-[70px] px-4 py-3">{{ text.table.recordCount }}</TableHead>
            <TableHead class="min-w-[90px] px-4 py-3">{{ text.table.requestId }}</TableHead>
            <TableHead class="min-w-[100px] px-4 py-3">{{ text.table.createdAt }}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody class="divide-y divide-border">
          <TableRow v-if="loading">
            <TableCell :colspan="9" class="p-0">
              <TableSkeleton :columns="9" :rows="5" />
            </TableCell>
          </TableRow>
          <TableRow v-else-if="logs.length === 0">
            <TableCell colspan="9" class="px-4 py-6 text-center text-muted-foreground">{{ text.table.empty }}</TableCell>
          </TableRow>
          <TableRow v-for="item in logs" :key="item.id" class="hover:bg-muted/30">
            <TableCell class="px-4 py-3"><IdCell :value="item.id" /></TableCell>
            <TableCell class="min-w-[100px] px-4 py-3 text-xs">
              <div class="break-words">#{{ item.operator_admin_id }} {{ item.operator_username || '-' }}</div>
            </TableCell>
            <TableCell class="min-w-[90px] px-4 py-3 text-xs break-words">{{ item.resource_type || '-' }}</TableCell>
            <TableCell class="min-w-[120px] px-4 py-3 font-mono text-xs text-foreground break-all">{{ item.resource_no || '-' }}</TableCell>
            <TableCell class="min-w-[90px] px-4 py-3 text-xs">{{ item.resource_id || '-' }}</TableCell>
            <TableCell class="min-w-[90px] px-4 py-3 text-xs">{{ item.action || '-' }}</TableCell>
            <TableCell class="min-w-[70px] px-4 py-3 text-xs">{{ item.record_count }}</TableCell>
            <TableCell class="min-w-[90px] px-4 py-3 font-mono text-xs text-muted-foreground break-all">{{ item.request_id || '-' }}</TableCell>
            <TableCell class="min-w-[100px] px-4 py-3 text-xs text-muted-foreground">{{ formatDate(item.created_at) }}</TableCell>
          </TableRow>
        </TableBody>
      </Table>

      <div class="flex flex-wrap items-center justify-between gap-3 border-t border-border px-4 py-3 text-sm text-muted-foreground">
        <span>{{ pagination.page }} / {{ pagination.total_page }} · {{ pagination.total }}</span>
        <div class="flex items-center gap-2">
          <Button size="sm" variant="outline" :disabled="pagination.page <= 1" @click="changePage(pagination.page - 1)">{{ text.actions.prev }}</Button>
          <Button size="sm" variant="outline" :disabled="pagination.page >= pagination.total_page" @click="changePage(pagination.page + 1)">{{ text.actions.next }}</Button>
        </div>
      </div>
    </section>
  </div>
</template>

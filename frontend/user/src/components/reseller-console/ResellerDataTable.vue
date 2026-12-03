<template>
  <div class="mx-panel overflow-hidden">
    <Table>
      <slot />
    </Table>
  </div>
</template>

<script setup lang="ts">
import { Table } from '@/components/ui/table'
</script>

<style scoped>
/* 表头底色 + 数据行直角分隔线（字体/大写由 ui/table TableHead 统一） */
:deep(thead th) {
  background-color: var(--ui-bg-soft);
}

:deep(tbody tr) {
  border-bottom: 1px solid var(--ui-border);
}

:deep(tbody tr:last-child) {
  border-bottom: 0;
}

:deep(tbody tr:hover td) {
  background-color: color-mix(in oklab, var(--ui-accent) 4%, transparent);
}
</style>

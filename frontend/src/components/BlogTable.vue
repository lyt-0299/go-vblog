<script setup>
import { Table as ATable, Tag as ATag } from '@arco-design/web-vue'

defineProps({
  items: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
})

const columns = [
  { title: 'ID', dataIndex: 'id', width: 80 },
  { title: '标题', dataIndex: 'title' },
  { title: '作者', dataIndex: 'author_name', width: 140 },
  { title: '状态', slotName: 'status', width: 120 },
  { title: '更新时间', slotName: 'updated_at', width: 190 },
]

const statusColor = {
  draft: 'orange',
  published: 'green',
  archived: 'gray',
}

function formatTime(value) {
  return value ? new Date(value).toLocaleString() : '-'
}
</script>

<template>
  <a-table :columns="columns" :data="items" :loading="loading" row-key="id" :pagination="false">
    <template #status="{ record }">
      <a-tag :color="statusColor[record.status] || 'blue'">{{ record.status }}</a-tag>
    </template>
    <template #updated_at="{ record }">{{ formatTime(record.updated_at) }}</template>
  </a-table>
</template>

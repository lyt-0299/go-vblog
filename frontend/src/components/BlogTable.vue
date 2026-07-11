<script setup>
import dayjs from 'dayjs'
import {
  Button as AButton,
  Popconfirm as APopconfirm,
  Space as ASpace,
  Table as ATable,
  Tag as ATag,
} from '@arco-design/web-vue'

defineProps({
  items: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
})
const emit = defineEmits(['edit', 'delete'])

const columns = [
  { title: 'ID', dataIndex: 'id', width: 80 },
  { title: '标题', dataIndex: 'title', ellipsis: true, tooltip: true },
  { title: '作者', dataIndex: 'author_name', width: 130 },
  { title: '状态', slotName: 'status', width: 110 },
  { title: '更新时间', slotName: 'updated_at', width: 180 },
  { title: '操作', slotName: 'actions', width: 150, fixed: 'right' },
]

const statusText = { draft: '草稿', published: '已发布', archived: '已归档' }
const statusColor = { draft: 'orange', published: 'green', archived: 'gray' }
</script>

<template>
  <a-table :columns="columns" :data="items" :loading="loading" row-key="id" :pagination="false" :scroll="{ x: 900 }">
    <template #status="{ record }">
      <a-tag :color="statusColor[record.status] || 'blue'">{{ statusText[record.status] || record.status }}</a-tag>
    </template>
    <template #updated_at="{ record }">{{ record.updated_at ? dayjs(record.updated_at).format('YYYY-MM-DD HH:mm') : '-' }}</template>
    <template #actions="{ record }">
      <a-space>
        <a-button type="text" size="small" @click="emit('edit', record)">编辑</a-button>
        <a-popconfirm content="删除后无法恢复，确定继续吗？" type="warning" @ok="emit('delete', record)">
          <a-button type="text" status="danger" size="small">删除</a-button>
        </a-popconfirm>
      </a-space>
    </template>
  </a-table>
</template>

<script setup>
defineProps({ items: { type: Array, default: () => [] } })

function formatTime(value) {
  return value ? new Date(value).toLocaleString() : '-'
}
</script>

<template>
  <div class="table-scroll">
    <table>
      <thead><tr><th>ID</th><th>标题</th><th>作者</th><th>状态</th><th>更新时间</th></tr></thead>
      <tbody><tr v-for="item in items" :key="item.id"><td>{{ item.id }}</td><td>{{ item.title }}</td><td>{{ item.author_name || '-' }}</td><td>{{ item.status }}</td><td>{{ formatTime(item.updated_at) }}</td></tr></tbody>
    </table>
  </div>
</template>

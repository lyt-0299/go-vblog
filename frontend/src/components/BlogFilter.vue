<script setup>
import { reactive } from 'vue'

defineProps({ disabled: { type: Boolean, default: false } })
const emit = defineEmits(['search'])
const filter = reactive({ keyword: '', status: '' })

function submit() {
  emit('search', { keyword: filter.keyword.trim(), status: filter.status, page: 1, pageSize: 20 })
}
</script>

<template>
  <form class="form-grid" @submit.prevent="submit">
    <label>关键字<input v-model="filter.keyword" type="search" maxlength="128" placeholder="标题或摘要" /></label>
    <label>状态<select v-model="filter.status"><option value="">全部</option><option value="draft">草稿</option><option value="published">已发布</option><option value="archived">已归档</option></select></label>
    <button type="submit" :disabled="disabled">查询</button>
  </form>
</template>

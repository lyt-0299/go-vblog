<script setup>
import { onMounted, ref } from 'vue'
import { Alert as AAlert, Card as ACard, Empty as AEmpty, Spin as ASpin, Table as ATable } from '@arco-design/web-vue'
import { listRoles } from '../services/rbacService.js'

const roles = ref([])
const loading = ref(false)
const errorMessage = ref('')
const columns = [
  { title: '角色编码', dataIndex: 'code' },
  { title: '角色名称', dataIndex: 'name' },
  { title: '说明', dataIndex: 'description' },
]

onMounted(async () => {
  loading.value = true
  try {
    roles.value = await listRoles()
  } catch (error) {
    errorMessage.value = error?.message || '加载角色失败'
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <a-card title="角色管理">
    <a-alert v-if="errorMessage" type="error" :content="errorMessage" />
    <a-spin :loading="loading" style="width: 100%">
      <a-empty v-if="!loading && !errorMessage && roles.length === 0" description="暂无角色" />
      <a-table v-else :columns="columns" :data="roles" :pagination="false" row-key="id" />
    </a-spin>
  </a-card>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { Alert as AAlert, Button as AButton, Card as ACard, Empty as AEmpty, Spin as ASpin, Table as ATable } from '@arco-design/web-vue'
import { listRoles } from '../services/rbacService.js'
import { getErrorInfo } from '../services/http.js'

const roles = ref([])
const loading = ref(false)
const errorInfo = ref(null)
const errorText = computed(() => {
  if (!errorInfo.value) return ''
  const requestID = errorInfo.value.requestID ? `（request_id=${errorInfo.value.requestID}）` : ''
  return `${errorInfo.value.message}${requestID}`
})
const columns = [
  { title: '角色编码', dataIndex: 'code' },
  { title: '角色名称', dataIndex: 'name' },
  { title: '说明', dataIndex: 'description' },
]

async function loadRoles() {
  loading.value = true
  errorInfo.value = null
  try {
    roles.value = await listRoles()
  } catch (error) {
    roles.value = []
    errorInfo.value = getErrorInfo(error)
  } finally {
    loading.value = false
  }
}

onMounted(loadRoles)
</script>

<template>
  <a-card title="角色管理">
    <template #extra>
      <!-- 指令只控制入口显示；GET /rbac/roles 仍由后端 Require 再检查。 -->
      <a-button v-permission="'rbac:role:list'" size="small" :loading="loading" @click="loadRoles">刷新</a-button>
    </template>
    <a-alert v-if="errorInfo" type="error" :content="errorText">
      <template #action><a-button size="small" @click="loadRoles">重试</a-button></template>
    </a-alert>
    <a-spin :loading="loading" style="width: 100%">
      <a-empty v-if="!loading && !errorInfo && roles.length === 0" description="暂无角色" />
      <a-table v-else-if="!loading && !errorInfo" :columns="columns" :data="roles" :pagination="false" row-key="id" />
    </a-spin>
  </a-card>
</template>

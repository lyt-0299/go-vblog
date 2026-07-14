<script setup>
import { onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import {
  Alert as AAlert,
  Button as AButton,
  Card as ACard,
  Empty as AEmpty,
  Input as AInput,
  Pagination as APagination,
  Space as ASpace,
  Spin as ASpin,
  Table as ATable,
} from '@arco-design/web-vue'
import { cancelHostList, listHosts } from '../../services/cmdbService.js'

const query = reactive({ keyword: '', page: 1, page_size: 20 })
const items = ref([])
const total = ref(0)
const loading = ref(false)
const errorMessage = ref('')
let requestSequence = 0
const columns = [
  { title: '主机名', dataIndex: 'hostname' },
  { title: '内网 IP', dataIndex: 'private_ip' },
  { title: '公网 IP', dataIndex: 'public_ip' },
  { title: '环境', dataIndex: 'environment' },
  { title: '状态', dataIndex: 'status' },
  { title: '版本', dataIndex: 'version' },
]

async function load() {
  const current = ++requestSequence
  loading.value = true
  errorMessage.value = ''
  try {
    // Abort 节省旧请求资源；sequence 继续阻止旧 Promise 的回调覆盖新状态。
    const result = await listHosts({ ...query, keyword: query.keyword.trim() })
    if (current !== requestSequence) return
    items.value = result.items || []
    total.value = result.total || 0
  } catch (error) {
    if (current !== requestSequence || error?.name === 'CanceledError' || error?.code === 'ERR_CANCELED') return
    errorMessage.value = error?.message || '加载主机失败'
  } finally {
    if (current === requestSequence) loading.value = false
  }
}

function search() {
  query.page = 1
  load()
}

function changePage(page) {
  query.page = page
  load()
}

onMounted(load)
onBeforeUnmount(() => {
  requestSequence += 1
  cancelHostList()
})
</script>

<template>
  <a-card title="CMDB 主机">
    <a-space class="toolbar">
      <a-input v-model="query.keyword" allow-clear placeholder="主机名或 IP" @press-enter="search" />
      <a-button type="primary" @click="search">查询</a-button>
    </a-space>
    <a-alert v-if="errorMessage" type="error" :content="errorMessage" closable />
    <a-spin :loading="loading" style="width: 100%">
      <a-empty v-if="!loading && !errorMessage && items.length === 0" description="暂无主机" />
      <a-table v-else :columns="columns" :data="items" :pagination="false" row-key="id" />
    </a-spin>
    <a-pagination
      v-if="total > query.page_size"
      :current="query.page"
      :page-size="query.page_size"
      :total="total"
      @change="changePage"
    />
  </a-card>
</template>

<style scoped>
.toolbar { margin-bottom: 16px; }
</style>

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
  TableColumn as ATableColumn,
  Tag as ATag,
} from '@arco-design/web-vue'
import { cancelAuditEventList, listAuditEvents } from '../../services/auditService.js'
import { getErrorInfo } from '../../services/http.js'

const query = reactive({
  actor_id: '',
  resource_type: '',
  action: '',
  start_at: localDateTime(Date.now() - 24 * 60 * 60 * 1000),
  end_at: localDateTime(Date.now()),
  page: 1,
  page_size: 20,
})
const items = ref([])
const total = ref(0)
const loading = ref(false)
const errorInfo = ref(null)
let requestSequence = 0

function localDateTime(value) {
  const date = new Date(value)
  const shifted = new Date(date.getTime() - date.getTimezoneOffset() * 60 * 1000)
  return shifted.toISOString().slice(0, 16)
}

function requestParams() {
  return {
    page: query.page,
    page_size: query.page_size,
    actor_id: query.actor_id.trim() || undefined,
    resource_type: query.resource_type.trim() || undefined,
    action: query.action.trim() || undefined,
    start_at: query.start_at ? new Date(query.start_at).toISOString() : undefined,
    end_at: query.end_at ? new Date(query.end_at).toISOString() : undefined,
  }
}

function displayPayload(payload) {
  try {
    return JSON.stringify(payload ?? {}, null, 2)
  } catch {
    return '{"redacted":"display-error"}'
  }
}

async function load() {
  const current = ++requestSequence
  loading.value = true
  errorInfo.value = null
  try {
    const result = await listAuditEvents(requestParams())
    if (current !== requestSequence) return
    items.value = result.items || []
    total.value = result.total || 0
  } catch (error) {
    if (current !== requestSequence || error?.name === 'CanceledError' || error?.code === 'ERR_CANCELED') return
    items.value = []
    total.value = 0
    errorInfo.value = getErrorInfo(error)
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
  cancelAuditEventList()
})
</script>

<template>
  <a-card title="审计中心">
    <a-space class="toolbar" wrap>
      <a-input v-model="query.actor_id" allow-clear placeholder="操作者 ID" />
      <a-input v-model="query.resource_type" allow-clear placeholder="资源类型" />
      <a-input v-model="query.action" allow-clear placeholder="动作，例如 POST /api/v1/cmdb/hosts" />
      <label>开始 <input v-model="query.start_at" type="datetime-local" /></label>
      <label>结束 <input v-model="query.end_at" type="datetime-local" /></label>
      <a-button type="primary" @click="search">查询</a-button>
    </a-space>

    <a-alert v-if="errorInfo" type="error" closable>
      {{ errorInfo.message }}
      <span v-if="errorInfo.requestID">（request_id: {{ errorInfo.requestID }}）</span>
    </a-alert>

    <a-spin :loading="loading" style="width: 100%">
      <a-empty v-if="!loading && !errorInfo && items.length === 0" description="当前时间范围内暂无审计事件" />
      <a-table v-else-if="!errorInfo" :data="items" :pagination="false" row-key="id" :scroll="{ x: 1400 }">
        <a-table-column title="时间" data-index="occurred_at" :width="190" />
        <a-table-column title="操作者" :width="150">
          <template #cell="{ record }">{{ record.actor_name || record.actor_type }} #{{ record.actor_id }}</template>
        </a-table-column>
        <a-table-column title="动作" data-index="action" :width="250" />
        <a-table-column title="资源" :width="180">
          <template #cell="{ record }">{{ record.resource_type }} {{ record.resource_id }}</template>
        </a-table-column>
        <a-table-column title="结果" :width="100">
          <template #cell="{ record }">
            <a-tag :color="record.success ? 'green' : 'red'">{{ record.status_code }}</a-tag>
          </template>
        </a-table-column>
        <a-table-column title="request_id" data-index="request_id" :width="220" />
        <a-table-column title="客户端 IP" data-index="ip" :width="150" />
        <a-table-column title="负载" :width="280">
          <template #cell="{ record }"><pre>{{ displayPayload(record.payload) }}</pre></template>
        </a-table-column>
      </a-table>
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
label { color: var(--color-text-2); }
input[type='datetime-local'] { margin-left: 4px; padding: 6px 8px; border: 1px solid var(--color-border-2); border-radius: 4px; }
pre { max-height: 140px; margin: 0; overflow: auto; white-space: pre-wrap; word-break: break-all; }
</style>

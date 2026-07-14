<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import {
  Alert as AAlert,
  Button as AButton,
  Card as ACard,
  Form as AForm,
  FormItem as AFormItem,
  InputNumber as AInputNumber,
  Message,
  Pagination as APagination,
  Select as ASelect,
  Option as AOption,
  Space as ASpace,
  Table as ATable,
  TableColumn as ATableColumn,
  Tag as ATag,
} from '@arco-design/web-vue'

import { cancelJobList, listJobs, submitJob } from '../../services/jobService.js'
import { getErrorInfo } from '../../services/http.js'
import { can } from '../../stores/access.js'

const router = useRouter()
const loading = ref(false)
const submitting = ref(false)
const items = ref([])
const total = ref(0)
const errorInfo = reactive({ message: '', requestID: '' })
const query = reactive({ status: '', page: 1, page_size: 20 })
const form = reactive({ kind: 'node.snapshot', node_id: undefined })
const canSubmit = computed(() => can('job:submit'))
let loadGeneration = 0

function rememberError(error) {
  const info = getErrorInfo(error)
  errorInfo.message = info.message
  errorInfo.requestID = info.requestID
}

async function load() {
  const current = ++loadGeneration
  loading.value = true
  errorInfo.message = ''
  errorInfo.requestID = ''
  try {
    const data = await listJobs({
      status: query.status || undefined,
      page: query.page,
      page_size: query.page_size,
    })
    if (current !== loadGeneration) return
    items.value = data.items || []
    total.value = data.total || 0
  } catch (error) {
    if (current === loadGeneration && error?.code !== 'ERR_CANCELED') rememberError(error)
  } finally {
    if (current === loadGeneration) loading.value = false
  }
}

async function submit() {
  if (!form.node_id) {
    Message.warning('请输入执行节点 ID')
    return
  }
  submitting.value = true
  try {
    const item = await submitJob({ kind: form.kind, node_id: Number(form.node_id) })
    Message.success(`任务 #${item.id} 已进入队列`)
    await router.push({ name: 'job-detail', params: { id: item.id } })
  } catch (error) {
    rememberError(error)
  } finally {
    submitting.value = false
  }
}

function changeStatus() {
  query.page = 1
  load()
}

function changePage(page) {
  query.page = page
  load()
}

function statusColor(status) {
  return { queued: 'gray', running: 'blue', succeeded: 'green', failed: 'red' }[status] || 'gray'
}

onMounted(load)
onBeforeUnmount(() => {
  loadGeneration += 1
  cancelJobList()
})
</script>

<template>
  <a-space direction="vertical" fill :size="16">
    <a-alert v-if="errorInfo.message" type="error">
      {{ errorInfo.message }}
      <span v-if="errorInfo.requestID">（request_id: {{ errorInfo.requestID }}）</span>
    </a-alert>

    <a-card v-if="canSubmit" title="提交节点快照任务">
      <a-form :model="form" layout="inline" @submit-success="submit">
        <a-form-item field="kind" label="任务类型">
          <a-select v-model="form.kind" style="width: 180px">
            <a-option value="node.snapshot">node.snapshot</a-option>
          </a-select>
        </a-form-item>
        <a-form-item field="node_id" label="节点 ID" required>
          <a-input-number v-model="form.node_id" :min="1" :precision="0" placeholder="例如 1" />
        </a-form-item>
        <a-button html-type="submit" type="primary" :loading="submitting">提交</a-button>
      </a-form>
    </a-card>

    <a-card title="异步任务">
      <a-space style="margin-bottom: 16px">
        <a-select v-model="query.status" allow-clear placeholder="全部状态" style="width: 180px" @change="changeStatus">
          <a-option value="queued">queued</a-option>
          <a-option value="running">running</a-option>
          <a-option value="succeeded">succeeded</a-option>
          <a-option value="failed">failed</a-option>
        </a-select>
        <a-button :loading="loading" @click="load">刷新</a-button>
      </a-space>

      <a-table :data="items" :loading="loading" :pagination="false" row-key="id">
        <a-table-column title="ID" data-index="id" :width="90" />
        <a-table-column title="类型" data-index="kind" />
        <a-table-column title="节点" data-index="node_id" :width="100" />
        <a-table-column title="环境" data-index="environment" :width="120" />
        <a-table-column title="状态" :width="130">
          <template #cell="{ record }"><a-tag :color="statusColor(record.status)">{{ record.status }}</a-tag></template>
        </a-table-column>
        <a-table-column title="尝试" data-index="attempt" :width="90" />
        <a-table-column title="操作" :width="100">
          <template #cell="{ record }">
            <a-button type="text" @click="router.push({ name: 'job-detail', params: { id: record.id } })">详情</a-button>
          </template>
        </a-table-column>
      </a-table>
      <a-pagination
        style="margin-top: 16px"
        :current="query.page"
        :page-size="query.page_size"
        :total="total"
        @change="changePage"
      />
    </a-card>
  </a-space>
</template>

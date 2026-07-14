<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  Alert as AAlert,
  Button as AButton,
  Card as ACard,
  Descriptions as ADescriptions,
  DescriptionsItem as ADescriptionsItem,
  Empty as AEmpty,
  Space as ASpace,
  Spin as ASpin,
  Tag as ATag,
} from '@arco-design/web-vue'

import { getJob } from '../../services/jobService.js'
import { getErrorInfo } from '../../services/http.js'
import { createJobPoller } from './jobPolling.js'

const route = useRoute()
const router = useRouter()
const job = ref(null)
const loading = ref(false)
const errorInfo = reactive({ message: '', requestID: '' })
const jobID = computed(() => Number(route.params.id))
const poller = createJobPoller({ fetchJob: getJob })
const resultText = computed(() => {
  if (job.value?.result === undefined || job.value?.result === null) return '-'
  return typeof job.value.result === 'string' ? job.value.result : JSON.stringify(job.value.result, null, 2)
})

function statusColor(status) {
  return { queued: 'gray', running: 'blue', succeeded: 'green', failed: 'red' }[status] || 'gray'
}

async function load() {
  loading.value = !job.value
  errorInfo.message = ''
  errorInfo.requestID = ''
  await poller.load(jobID.value, {
    onData: (item) => {
      job.value = item
      loading.value = false
    },
    onError: (error) => {
      const info = getErrorInfo(error)
      errorInfo.message = info.message
      errorInfo.requestID = info.requestID
      loading.value = false
    },
  })
}

onMounted(load)
onBeforeUnmount(() => poller.stop())
</script>

<template>
  <a-card :title="`任务 #${jobID}`">
    <a-space style="margin-bottom: 16px">
      <a-button @click="router.push({ name: 'jobs' })">返回列表</a-button>
      <a-button :loading="loading" @click="load">刷新</a-button>
    </a-space>

    <a-alert v-if="errorInfo.message" type="error" style="margin-bottom: 16px">
      {{ errorInfo.message }}
      <span v-if="errorInfo.requestID">（request_id: {{ errorInfo.requestID }}）</span>
    </a-alert>

    <a-spin :loading="loading" style="width: 100%">
      <a-descriptions v-if="job" :column="2" bordered>
        <a-descriptions-item label="状态"><a-tag :color="statusColor(job.status)">{{ job.status }}</a-tag></a-descriptions-item>
        <a-descriptions-item label="类型">{{ job.kind }}</a-descriptions-item>
        <a-descriptions-item label="节点 ID">{{ job.node_id }}</a-descriptions-item>
        <a-descriptions-item label="环境">{{ job.environment }}</a-descriptions-item>
        <a-descriptions-item label="尝试次数">{{ job.attempt }}</a-descriptions-item>
        <a-descriptions-item label="request_id">{{ job.request_id }}</a-descriptions-item>
		<a-descriptions-item label="错误码">{{ job.error_code || '-' }}</a-descriptions-item>
		<a-descriptions-item label="安全错误信息">{{ job.error || '-' }}</a-descriptions-item>
        <a-descriptions-item label="结果" :span="2"><pre style="white-space: pre-wrap">{{ resultText }}</pre></a-descriptions-item>
      </a-descriptions>
      <a-empty v-else-if="!loading && !errorInfo.message" description="任务不存在或暂无数据" />
    </a-spin>
  </a-card>
</template>

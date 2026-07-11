<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import {
  Alert as AAlert,
  Button as AButton,
  Card as ACard,
  Descriptions as ADescriptions,
  DescriptionsItem as ADescriptionsItem,
  Empty as AEmpty,
  Message,
  Space as ASpace,
  Spin as ASpin,
  Timeline as ATimeline,
  TimelineItem as ATimelineItem,
} from '@arco-design/web-vue'
import { cancelRun, getRun, getRunLogs } from '../../services/jobService.js'

const route = useRoute()
const run = ref(null)
const logs = ref([])
const loading = ref(false)
const canceling = ref(false)
const errorMessage = ref('')
let timer
let controller

const runID = computed(() => Number(route.params.id))
const terminal = computed(() => ['success', 'failed', 'canceled', 'timeout'].includes(run.value?.status))
const canCancel = computed(() => ['pending', 'running'].includes(run.value?.status))

async function load() {
  window.clearTimeout(timer)
  controller?.abort()
  controller = new AbortController()
  loading.value = !run.value
  errorMessage.value = ''
  try {
    const afterSeq = logs.value.at(-1)?.seq || 0
    const [nextRun, nextLogs] = await Promise.all([
      getRun(runID.value, controller.signal),
      getRunLogs(runID.value, afterSeq, controller.signal),
    ])
    run.value = nextRun
    logs.value.push(...(nextLogs || []))
  } catch (error) {
    if (error?.name !== 'CanceledError' && error?.code !== 'ERR_CANCELED') {
      errorMessage.value = error?.message || '加载任务失败'
    }
  } finally {
    loading.value = false
  }

  // 使用递归 setTimeout，上一轮结束后才安排下一轮；终态后停止轮询。
  if (!terminal.value && !errorMessage.value) timer = window.setTimeout(load, 2000)
}

async function requestCancel() {
  canceling.value = true
  try {
    await cancelRun(runID.value)
    Message.success('已提交取消请求')
    await load()
  } catch (error) {
    Message.error(error?.message || '取消任务失败')
  } finally {
    canceling.value = false
  }
}

onMounted(load)
onBeforeUnmount(() => {
  window.clearTimeout(timer)
  controller?.abort()
})
</script>

<template>
  <a-card :title="`任务运行 #${runID}`">
    <a-space style="margin-bottom: 16px">
      <a-button :loading="loading" @click="load">刷新</a-button>
      <a-button v-if="canCancel" status="danger" :loading="canceling" @click="requestCancel">取消任务</a-button>
    </a-space>
    <a-alert v-if="errorMessage" type="error" :content="errorMessage" />
    <a-spin :loading="loading" style="width: 100%">
      <a-descriptions v-if="run" :column="2" bordered>
        <a-descriptions-item label="状态">{{ run.status }}</a-descriptions-item>
        <a-descriptions-item label="执行器">{{ run.executor || '-' }}</a-descriptions-item>
        <a-descriptions-item label="尝试次数">{{ run.attempt }}</a-descriptions-item>
        <a-descriptions-item label="错误">{{ run.error || '-' }}</a-descriptions-item>
      </a-descriptions>
      <a-empty v-else-if="!loading && !errorMessage" description="任务不存在或暂无数据" />
    </a-spin>

    <h3>运行日志</h3>
    <a-timeline v-if="logs.length">
      <a-timeline-item v-for="entry in logs" :key="entry.seq" :label="`#${entry.seq}`">
        [{{ entry.level }}] {{ entry.message }}
      </a-timeline-item>
    </a-timeline>
    <a-empty v-else description="暂无日志" />
  </a-card>
</template>

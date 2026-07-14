<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import {
  Alert as AAlert,
  Button as AButton,
  Card as ACard,
  Grid as AGrid,
  GridItem as AGridItem,
  Space as ASpace,
  Spin as ASpin,
  Statistic as AStatistic,
  Tag as ATag,
} from '@arco-design/web-vue'
import {
  formatPanelValue,
  getHealth,
  getOverview,
  getReadiness,
  readPanel,
} from '../services/observabilityService.js'

const definitions = [
  { name: 'vblog_http_error_ratio', title: 'Vblog 5xx 比例' },
  { name: 'vblog_http_p95_seconds', title: 'Vblog HTTP P95' },
  { name: 'vblog_release_pending', title: '待审批发布' },
  { name: 'pipeline_http_error_ratio', title: 'Pipeline 5xx 比例' },
  { name: 'pipeline_http_p95_seconds', title: 'Pipeline HTTP P95' },
  { name: 'pipeline_run_failure_rate', title: 'Pipeline 失败速率' },
]

const loading = ref(false)
const health = ref({ state: 'empty' })
const readiness = ref({ state: 'empty' })
const overview = ref({ partial: false, panels: {} })
const overviewError = ref('')
const lastUpdatedAt = ref('')

let activeController
let generation = 0

const cards = computed(() =>
  definitions.map((definition) => ({
    ...definition,
    ...readPanel(overview.value.panels?.[definition.name]),
  })),
)

function rejectedState(result) {
  return {
    state: 'error',
    error: result.reason?.name === 'AbortError' ? 'canceled' : result.reason?.message || 'unavailable',
  }
}

async function load() {
  const current = ++generation
  activeController?.abort()
  const controller = new AbortController()
  activeController = controller
  const timeoutID = window.setTimeout(() => controller.abort(), 10_000)
  loading.value = true
  overviewError.value = ''

  try {
    const results = await Promise.allSettled([
      getHealth(controller.signal),
      getReadiness(controller.signal),
      getOverview(controller.signal),
    ])
    if (current !== generation) return

    health.value =
      results[0].status === 'fulfilled'
        ? { state: 'ready', value: results[0].value.status }
        : rejectedState(results[0])
    readiness.value =
      results[1].status === 'fulfilled'
        ? { state: 'ready', value: results[1].value.status }
        : rejectedState(results[1])

    if (results[2].status === 'fulfilled') {
      overview.value = results[2].value
      lastUpdatedAt.value = results[2].value.generated_at || new Date().toISOString()
    } else if (results[2].reason?.name !== 'AbortError') {
      // Preserve the last successful cards, but mark the refresh as failed.
      overviewError.value = results[2].reason?.message || '加载 Prometheus 概览失败'
    }
  } finally {
    window.clearTimeout(timeoutID)
    // An aborted older request also runs finally. Only the current generation
    // is allowed to end the current loading indicator.
    if (current === generation) loading.value = false
  }
}

onMounted(load)
onBeforeUnmount(() => {
  generation += 1
  activeController?.abort()
})
</script>

<template>
  <a-space direction="vertical" fill :size="16">
    <a-card title="运行概览">
      <template #extra>
        <a-button :loading="loading" @click="load">刷新</a-button>
      </template>
      <a-space wrap>
        <a-tag :color="health.state === 'ready' ? 'green' : 'red'">
          Health: {{ health.value || health.error || '-' }}
        </a-tag>
        <a-tag :color="readiness.state === 'ready' ? 'green' : 'red'">
          Readiness: {{ readiness.value || readiness.error || '-' }}
        </a-tag>
        <span>数据时间：{{ lastUpdatedAt || '-' }}</span>
      </a-space>
    </a-card>

    <a-alert
      v-if="overview.partial"
      type="warning"
      content="Prometheus 部分查询失败；成功面板仍保留，失败面板显示独立原因。"
    />
    <a-alert v-if="overviewError" type="error" :content="overviewError" />

    <a-spin :loading="loading" style="width: 100%">
      <a-grid :cols="{ xs: 1, sm: 2, lg: 3 }" :col-gap="16" :row-gap="16">
        <a-grid-item v-for="card in cards" :key="card.name">
          <a-card :title="card.title">
            <a-statistic
              v-if="card.state === 'ready'"
              :value="formatPanelValue(card.name, card.value)"
            />
            <a-alert
              v-else-if="card.state === 'stale'"
              type="warning"
              :content="`样本已陈旧；最后值 ${formatPanelValue(card.name, card.value)}`"
            />
            <a-alert
              v-else-if="card.state === 'error'"
              type="error"
              :content="`查询失败：${card.error}`"
            />
            <a-alert v-else type="info" content="查询成功，但当前没有匹配时间序列。" />
          </a-card>
        </a-grid-item>
      </a-grid>
    </a-spin>
  </a-space>
</template>

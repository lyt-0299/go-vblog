<script setup>
import { onBeforeUnmount, onMounted, ref } from 'vue'
import {
  Alert as AAlert,
  Button as AButton,
  Card as ACard,
  Descriptions as ADescriptions,
  DescriptionsItem as ADescriptionsItem,
  Grid as AGrid,
  GridItem as AGridItem,
  Spin as ASpin,
} from '@arco-design/web-vue'
import { getHealth, getMetricsSummary, getReadiness } from '../services/observabilityService.js'

const health = ref(null)
const readiness = ref(null)
const metrics = ref(null)
const loading = ref(false)
const errorMessage = ref('')
let controller

async function load() {
  controller?.abort()
  controller = new AbortController()
  loading.value = true
  errorMessage.value = ''
  try {
    // 三个只读端点并行请求；任一失败都保留为本次概览失败证据。
    const [nextHealth, nextReadiness, nextMetrics] = await Promise.all([
      getHealth(controller.signal),
      getReadiness(controller.signal),
      getMetricsSummary(controller.signal),
    ])
    health.value = nextHealth
    readiness.value = nextReadiness
    metrics.value = nextMetrics
  } catch (error) {
    if (error?.name !== 'AbortError') errorMessage.value = error?.message || '加载运行概览失败'
  } finally {
    loading.value = false
  }
}

onMounted(load)
onBeforeUnmount(() => controller?.abort())
</script>

<template>
  <a-card title="运行概览">
    <a-button :loading="loading" style="margin-bottom: 16px" @click="load">刷新</a-button>
    <a-alert v-if="errorMessage" type="error" :content="errorMessage" />
    <a-spin :loading="loading" style="width: 100%">
      <a-grid :cols="3" :col-gap="16" :row-gap="16">
        <a-grid-item>
          <a-card title="Health">
            <a-descriptions :column="1">
              <a-descriptions-item label="状态">{{ health?.status || '-' }}</a-descriptions-item>
              <a-descriptions-item label="应用">{{ health?.app || '-' }}</a-descriptions-item>
              <a-descriptions-item label="环境">{{ health?.env || '-' }}</a-descriptions-item>
            </a-descriptions>
          </a-card>
        </a-grid-item>
        <a-grid-item>
          <a-card title="Readiness">{{ readiness?.status || '-' }}</a-card>
        </a-grid-item>
        <a-grid-item>
          <a-card title="Metrics">当前暴露 {{ metrics?.sample_count ?? '-' }} 条样本</a-card>
        </a-grid-item>
      </a-grid>
    </a-spin>
  </a-card>
</template>

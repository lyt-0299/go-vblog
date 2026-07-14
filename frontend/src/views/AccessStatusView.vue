<script setup>
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Alert as AAlert, Button as AButton, Card as ACard } from '@arco-design/web-vue'
import { accessState, loadAccess } from '../stores/access.js'

const route = useRoute()
const router = useRouter()
const dependencyFailed = computed(() => route.name === 'access-error')
const title = computed(() => (dependencyFailed.value ? '权限信息加载失败' : '没有访问权限'))
const message = computed(() => {
  if (!dependencyFailed.value) return '当前账号没有进入此页面所需的权限。'
  const requestID = accessState.requestID ? `（request_id=${accessState.requestID}）` : ''
  return `${accessState.error || '暂时无法取得权限信息'}${requestID}`
})

function safeRedirect() {
  const redirect = route.query.redirect
  return typeof redirect === 'string' && redirect.startsWith('/') && !redirect.startsWith('//')
    ? redirect
    : '/admin/blogs'
}

async function retry() {
  // force 发起新一代请求；旧响应无法覆盖这次结果。
  await loadAccess({ force: true })
  if (accessState.status === 'ready') await router.replace(safeRedirect())
}
</script>

<template>
  <a-card :title="title">
    <a-alert :type="dependencyFailed ? 'error' : 'warning'" :content="message" />
    <a-button
      v-if="dependencyFailed"
      type="primary"
      style="margin-top: 16px"
      :loading="accessState.status === 'loading'"
      @click="retry"
    >
      重试权限加载
    </a-button>
  </a-card>
</template>

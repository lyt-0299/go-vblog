<script setup>
import { ref } from 'vue'
import BlogFilter from './components/BlogFilter.vue'
import BlogTable from './components/BlogTable.vue'
import LoginPanel from './components/LoginPanel.vue'
import { useBlogList } from './composables/useBlogList.js'
import { login } from './services/authService.js'
import { getAccessToken } from './services/http.js'

const authenticated = ref(Boolean(getAccessToken()))
const loginLoading = ref(false)
const loginMessage = ref('')
const currentFilter = ref({ page: 1, pageSize: 20 })
const blogs = useBlogList()

async function handleLogin(payload) {
  loginLoading.value = true
  loginMessage.value = ''
  try {
    await login(payload)
    authenticated.value = true
    loginMessage.value = '登录成功，开始加载列表。'
    await blogs.load(currentFilter.value)
  } catch (error) {
    loginMessage.value = error.message
  } finally {
    loginLoading.value = false
  }
}

function search(filter) {
  currentFilter.value = filter
  blogs.load(filter)
}

if (authenticated.value) blogs.load(currentFilter.value)
</script>

<template>
  <main class="page-shell">
    <header class="page-header">
      <div><p class="eyebrow">STAGE 08 · VUE3 FOUNDATION</p><h1>Vblog 内容控制台</h1><p class="subtitle">用响应式状态、组件和组合式函数组织页面</p></div>
      <span class="session-state" :class="{ active: authenticated }">{{ authenticated ? '已登录' : '未登录' }}</span>
    </header>

    <LoginPanel :loading="loginLoading" :message="loginMessage" @submit="handleLogin" />

    <section class="panel">
      <div class="section-heading"><div><p class="step">STEP 2</p><h2>查询博客列表</h2></div><button :disabled="!authenticated || blogs.refreshing.value" @click="blogs.load(currentFilter)">刷新</button></div>
      <BlogFilter :disabled="!authenticated || blogs.loading.value" @search="search" />
      <p v-if="!authenticated" class="message">登录后可以查询。</p>
      <p v-else-if="blogs.loading.value" class="message">首次加载中...</p>
      <p v-else-if="blogs.errorMessage.value" class="message error">{{ blogs.errorMessage.value }} {{ blogs.requestID.value ? 'request_id=' + blogs.requestID.value : '' }}</p>
      <p v-else-if="blogs.empty.value" class="message">请求成功，但没有匹配数据。</p>
      <p v-else class="message">共 {{ blogs.total.value }} 条 {{ blogs.refreshing.value ? '，正在后台刷新...' : '' }}</p>
      <BlogTable v-if="blogs.items.value.length" :items="blogs.items.value" />
    </section>
  </main>
</template>

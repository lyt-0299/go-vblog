<script setup>
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Alert as AAlert, Button as AButton, Message } from '@arco-design/web-vue'
import BlogFilter from '../components/BlogFilter.vue'
import BlogTable from '../components/BlogTable.vue'
import { useBlogList } from '../composables/useBlogList.js'
import { getProfile, logout } from '../services/authService.js'
import { getErrorInfo } from '../services/http.js'

const router = useRouter()
const profile = ref(null)
const profileError = ref(null)
const currentFilter = ref({ page: 1, pageSize: 20 })
const blogs = useBlogList()

async function loadProfile() {
  try {
    profile.value = await getProfile()
  } catch (error) {
    profileError.value = getErrorInfo(error)
  }
}

function search(filter) {
  currentFilter.value = filter
  blogs.load(filter)
}

async function handleLogout() {
  await logout()
  Message.success('已退出登录')
  await router.replace('/login')
}

onMounted(() => {
  loadProfile()
  blogs.load(currentFilter.value)
})
</script>

<template>
  <main class="page-shell">
    <header class="page-header">
      <div><p class="eyebrow">V BLOG · OPS CONSOLE</p><h1>内容管理后台</h1><p class="subtitle">当前操作人：{{ profile?.username || '正在确认身份...' }}</p></div>
      <a-button @click="handleLogout">退出登录</a-button>
    </header>
    <a-alert v-if="profileError" type="error">{{ profileError.message }} <small v-if="profileError.requestID">request_id: {{ profileError.requestID }}</small></a-alert>
    <section class="panel">
      <div class="section-heading"><div><p class="step">PROTECTED API</p><h2>博客列表</h2></div><a-button :loading="blogs.refreshing.value" @click="blogs.load(currentFilter)">刷新</a-button></div>
      <BlogFilter :disabled="blogs.loading.value" @search="search" />
      <p v-if="blogs.loading.value" class="message">首次加载中...</p>
      <p v-else-if="blogs.errorMessage.value" class="message error">{{ blogs.errorMessage.value }} {{ blogs.requestID.value ? 'request_id=' + blogs.requestID.value : '' }}</p>
      <p v-else-if="blogs.empty.value" class="message">请求成功，但没有匹配数据。</p>
      <p v-else class="message">共 {{ blogs.total.value }} 条 {{ blogs.refreshing.value ? '，正在后台刷新...' : '' }}</p>
      <BlogTable v-if="blogs.items.value.length" :items="blogs.items.value" />
    </section>
  </main>
</template>

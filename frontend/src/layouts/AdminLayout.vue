<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  Breadcrumb as ABreadcrumb,
  BreadcrumbItem as ABreadcrumbItem,
  Button as AButton,
  Layout as ALayout,
  LayoutContent as ALayoutContent,
  LayoutHeader as ALayoutHeader,
  LayoutSider as ALayoutSider,
  Menu as AMenu,
  MenuItem as AMenuItem,
  Message,
  Space as ASpace,
} from '@arco-design/web-vue'
import { getProfile, logout } from '../services/authService.js'
import { can, resetAccess } from '../stores/access.js'
import { useUIStore } from '../stores/ui'

const route = useRoute()
const router = useRouter()
const ui = useUIStore()
const profile = ref(null)
const loggingOut = ref(false)
const selectedKeys = computed(() => {
  if (String(route.name).startsWith('blog-')) return ['blogs']
  if (route.name === 'job-detail') return ['jobs']
  return [route.name]
})
const pageTitle = computed(() => route.meta.title || '后台管理')
const displayName = computed(() => profile.value?.display_name || profile.value?.username || '当前用户')

function selectMenu(key) {
  router.push({ name: key })
}

async function handleLogout() {
  loggingOut.value = true
  try {
    await logout()
    Message.success('已退出登录')
  } catch {
    Message.warning('服务端退出失败，本地会话已清理')
  } finally {
    // Token 与权限事实必须一起清理，避免同一标签切换账号时短暂沿用旧权限。
    resetAccess()
    loggingOut.value = false
    await router.replace('/login')
  }
}

onMounted(async () => {
  try {
    profile.value = await getProfile()
  } catch {
    profile.value = null
  }
})
</script>

<template>
  <a-layout class="admin-layout">
    <a-layout-sider class="admin-sider" :width="220" :collapsed="ui.siderCollapsed">
      <div class="admin-logo">Vblog Admin</div>
      <a-menu :selected-keys="selectedKeys" @menu-item-click="selectMenu">
        <a-menu-item v-if="can('observability:read')" key="overview">运行概览</a-menu-item>
        <a-menu-item key="blogs">文章管理</a-menu-item>
        <a-menu-item key="users">用户管理</a-menu-item>
        <a-menu-item v-if="can('cmdb:host:list')" key="cmdb-hosts">CMDB 主机</a-menu-item>
        <a-menu-item v-if="can('rbac:role:list')" key="roles">角色管理</a-menu-item>
        <a-menu-item v-if="can('audit:event:list')" key="audit-events">审计中心</a-menu-item>
        <a-menu-item v-if="can('job:read')" key="jobs">任务中心</a-menu-item>
        <a-menu-item v-if="can('release:read')" key="releases">发布中心</a-menu-item>
        <a-menu-item v-if="can('k8s:deployment:list')" key="kubernetes-deployments">Kubernetes</a-menu-item>
      </a-menu>
    </a-layout-sider>
    <a-layout>
      <a-layout-header class="admin-header">
        <strong>运维开发后台</strong>
        <a-space>
          <a-button type="text" @click="ui.toggleSider">切换侧栏</a-button>
          <span class="user-name">{{ displayName }}</span>
          <a-button type="text" :loading="loggingOut" @click="handleLogout">退出</a-button>
        </a-space>
      </a-layout-header>
      <a-layout-content class="admin-content">
        <a-breadcrumb class="admin-breadcrumb">
          <a-breadcrumb-item>后台</a-breadcrumb-item>
          <a-breadcrumb-item>{{ pageTitle }}</a-breadcrumb-item>
        </a-breadcrumb>
        <router-view />
      </a-layout-content>
    </a-layout>
  </a-layout>
</template>

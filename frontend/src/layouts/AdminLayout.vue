<script setup>
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  Breadcrumb as ABreadcrumb,
  BreadcrumbItem as ABreadcrumbItem,
  Layout as ALayout,
  LayoutContent as ALayoutContent,
  LayoutHeader as ALayoutHeader,
  LayoutSider as ALayoutSider,
  Menu as AMenu,
  MenuItem as AMenuItem,
} from '@arco-design/web-vue'
import { clearAccessToken } from '../services/http.js'
import { useUIStore } from '../stores/ui'

const route = useRoute()
const router = useRouter()
const ui = useUIStore()
const selectedKeys = computed(() => [route.name])
const pageTitle = computed(() => route.meta.title || '后台管理')

function selectMenu(key) {
  router.push({ name: key })
}

function logout() {
  clearAccessToken()
  router.replace('/login')
}
</script>

<template>
  <a-layout class="admin-layout">
    <a-layout-sider class="admin-sider" :collapsed="ui.siderCollapsed">
      <div class="admin-logo">Vblog Admin</div>
      <a-menu :selected-keys="selectedKeys" @menu-item-click="selectMenu">
        <a-menu-item key="blogs">文章管理</a-menu-item>
        <a-menu-item key="users">用户管理</a-menu-item>
      </a-menu>
    </a-layout-sider>
    <a-layout>
      <a-layout-header class="admin-header">
        <strong>运维开发后台</strong>
        <button type="button" class="link-button" @click="ui.toggleSider">切换侧栏</button>
        <button type="button" class="link-button" @click="logout">退出</button>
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

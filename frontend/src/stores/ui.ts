import { ref, watch } from 'vue'
import { defineStore } from 'pinia'

const storageKey = 'vblog.ui.sider-collapsed'

export const useUIStore = defineStore('ui', () => {
  // 侧栏偏好可以持久化；身份、权限和 Token 不能照搬这种明文存储方式。
  const siderCollapsed = ref(localStorage.getItem(storageKey) === 'true')

  function toggleSider() {
    siderCollapsed.value = !siderCollapsed.value
  }

  watch(siderCollapsed, (value) => localStorage.setItem(storageKey, String(value)))
  return { siderCollapsed, toggleSider }
})

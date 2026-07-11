import { ref, watch } from 'vue'
import { defineStore } from 'pinia'

const storageKey = 'vblog.ui.sider-collapsed'

export const useUIStore = defineStore('ui', () => {
  // UI preference is safe to persist; identity, permissions and tokens must be reloaded or protected separately.
  const siderCollapsed = ref(localStorage.getItem(storageKey) === 'true')

  function toggleSider() {
    siderCollapsed.value = !siderCollapsed.value
  }

  watch(siderCollapsed, (value) => localStorage.setItem(storageKey, String(value)))
  return { siderCollapsed, toggleSider }
})

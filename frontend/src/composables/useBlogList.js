import { computed, onBeforeUnmount, ref } from 'vue'
import { listBlogs } from '../services/blogService.js'

export function useBlogList() {
  const items = ref([])
  const total = ref(0)
  const loading = ref(false)
  const refreshing = ref(false)
  const errorMessage = ref('')
  const requestID = ref('')
  let activeController = null

  const empty = computed(() => !loading.value && !errorMessage.value && items.value.length === 0)

  async function load(filter = {}) {
    activeController?.abort()
    activeController = new AbortController()
    const hasOldData = items.value.length > 0
    loading.value = !hasOldData
    refreshing.value = hasOldData
    errorMessage.value = ''
    requestID.value = ''

    try {
      const result = await listBlogs(filter, activeController)
      items.value = result.items || []
      total.value = result.total || 0
    } catch (error) {
      errorMessage.value = error.message
      requestID.value = error.requestID || ''
    } finally {
      loading.value = false
      refreshing.value = false
    }
  }

  onBeforeUnmount(() => activeController?.abort())

  return { items, total, loading, refreshing, empty, errorMessage, requestID, load }
}

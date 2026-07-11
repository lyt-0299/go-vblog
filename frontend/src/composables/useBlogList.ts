import { computed, onBeforeUnmount, ref } from 'vue'
import { listBlogs } from '../services/blogService.js'
import { getErrorInfo } from '../services/http.js'
import type { BlogFilter, BlogPage, BlogSummary } from '../types/blog'

export function useBlogList() {
  const items = ref<BlogSummary[]>([])
  const total = ref(0)
  const loading = ref(false)
  const refreshing = ref(false)
  const errorMessage = ref('')
  const requestID = ref('')
  let activeController: AbortController | null = null

  const empty = computed(() => !loading.value && !errorMessage.value && items.value.length === 0)

  async function load(filter: BlogFilter = {}) {
    activeController?.abort()
    activeController = new AbortController()
    const hasOldData = items.value.length > 0
    loading.value = !hasOldData
    refreshing.value = hasOldData
    errorMessage.value = ''
    requestID.value = ''

    try {
      // stage09 的 Axios Service 接收 AbortSignal，旧请求会在新查询开始前被取消。
      const result = (await listBlogs(filter, activeController.signal)) as BlogPage
      items.value = result.items ?? []
      total.value = result.total ?? 0
    } catch (error: unknown) {
      const requestError = error as { code?: string }
      if (requestError.code !== 'ERR_CANCELED') {
        const info = getErrorInfo(error)
        errorMessage.value = info.message
        requestID.value = info.requestID
      }
    } finally {
      loading.value = false
      refreshing.value = false
    }
  }

  onBeforeUnmount(() => activeController?.abort())
  return { items, total, loading, refreshing, empty, errorMessage, requestID, load }
}

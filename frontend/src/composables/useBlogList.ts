import { computed, onBeforeUnmount, ref } from 'vue'
import { listBlogs } from '../services/blogService.js'
import type { BlogFilter, BlogPage, BlogSummary, RequestError } from '../types/blog'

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
      // listBlogs is the existing JavaScript service; this boundary states the response contract during migration.
      const result = (await listBlogs(filter, activeController)) as BlogPage
      items.value = result.items ?? []
      total.value = result.total ?? 0
    } catch (error: unknown) {
      const requestError = error as RequestError
      errorMessage.value = requestError.message || '加载文章失败'
      requestID.value = requestError.requestID || ''
    } finally {
      loading.value = false
      refreshing.value = false
    }
  }

  onBeforeUnmount(() => activeController?.abort())
  return { items, total, loading, refreshing, empty, errorMessage, requestID, load }
}

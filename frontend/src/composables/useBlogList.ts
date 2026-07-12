import { computed, onBeforeUnmount, ref } from 'vue'
import { listBlogs } from '../services/blogService.js'
import type { BlogFilter, BlogPage, BlogSummary, RequestError } from '../types/blog'

export function useBlogList() {
  // BlogSummary[] 约束模板能访问的字段，避免把 detail 等不存在的字段当真。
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
      // Service 暂时还是 JavaScript；在迁移边界明确告诉 TypeScript 预期返回 BlogPage。
      const result = (await listBlogs(filter, activeController)) as BlogPage
      items.value = result.items ?? []
      total.value = result.total ?? 0
    } catch (error: unknown) {
      // catch 在 strict 模式下是 unknown；先收窄成项目错误合同再读取字段。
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

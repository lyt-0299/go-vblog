import { http, unwrap } from './http.js'

export function buildBlogQuery(filter = {}) {
  const params = new URLSearchParams({
    page: String(filter.page || 1),
    page_size: String(filter.pageSize || 20),
  })
  if (filter.keyword?.trim()) params.set('keyword', filter.keyword.trim())
  if (filter.status) params.set('status', filter.status)
  return params.toString()
}

export async function listBlogs(filter, signal) {
  const response = await http.get('/blogs?' + buildBlogQuery(filter), { signal })
  return unwrap(response)
}

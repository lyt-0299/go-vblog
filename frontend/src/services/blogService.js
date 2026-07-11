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

export async function getBlog(id) {
  return unwrap(await http.get('/blogs/' + id))
}

export async function createBlog(payload) {
  return unwrap(await http.post('/blogs', payload))
}

export async function updateBlog(id, payload) {
  return unwrap(await http.put('/blogs/' + id, payload))
}

export async function deleteBlog(id) {
  return unwrap(await http.delete('/blogs/' + id))
}

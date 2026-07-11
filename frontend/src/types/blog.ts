export interface BlogFilter {
  page?: number
  pageSize?: number
  keyword?: string
  status?: 'draft' | 'published' | ''
}

export interface BlogSummary {
  id: number
  title: string
  status: 'draft' | 'published'
  created_at: string
}

export interface BlogPage {
  items: BlogSummary[]
  total: number
}

export interface RequestError extends Error {
  requestID?: string
}

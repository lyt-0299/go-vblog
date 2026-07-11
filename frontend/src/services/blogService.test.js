import test from 'node:test'
import assert from 'node:assert/strict'
import { buildBlogQuery } from './blogService.js'

test('buildBlogQuery trims keyword and keeps pagination', () => {
  const query = new URLSearchParams(buildBlogQuery({ keyword: '  go  ', status: 'draft', page: 2, pageSize: 10 }))
  assert.equal(query.get('keyword'), 'go')
  assert.equal(query.get('status'), 'draft')
  assert.equal(query.get('page'), '2')
  assert.equal(query.get('page_size'), '10')
})

test('buildBlogQuery omits empty optional filters', () => {
  const query = new URLSearchParams(buildBlogQuery({ keyword: ' ', status: '' }))
  assert.equal(query.has('keyword'), false)
  assert.equal(query.has('status'), false)
})

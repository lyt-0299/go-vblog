import test from 'node:test'
import assert from 'node:assert/strict'
import { buildBlogQuery } from './api.js'

test('buildBlogQuery keeps backend parameter names', () => {
  const query = new URLSearchParams(buildBlogQuery({ keyword: 'go', status: 'draft' }))
  assert.equal(query.get('page'), '1')
  assert.equal(query.get('page_size'), '20')
  assert.equal(query.get('keyword'), 'go')
  assert.equal(query.get('status'), 'draft')
})

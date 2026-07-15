import assert from 'node:assert/strict'
import test from 'node:test'

import config from './vite.config.js'

test('development proxies follow the backend listen address', () => {
  // configs/config.json 是后端监听地址的事实来源；逐项锁定 API 与观测端点，
  // 防止业务页面可用而 health/readiness/metrics 仍代理到错误端口。
  for (const path of ['/api', '/healthz', '/readyz', '/metrics']) {
    assert.equal(config.server.proxy[path].target, 'http://127.0.0.1:8081')
  }
})

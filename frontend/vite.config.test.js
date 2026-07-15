import assert from 'node:assert/strict'
import test from 'node:test'

import config from './vite.config.js'

test('development API proxy follows the backend listen address', () => {
  // configs/config.json 是后端监听地址的事实来源；这个测试阻止前端代理
  // 再次漂移到其他端口，导致浏览器只看到 Vite 的 502 代理错误。
  assert.equal(config.server.proxy['/api'].target, 'http://127.0.0.1:8081')
})

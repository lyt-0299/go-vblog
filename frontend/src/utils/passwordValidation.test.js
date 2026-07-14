import assert from 'node:assert/strict'
import test from 'node:test'

import { passwordByteLimitRule, passwordUTF8Bytes } from './passwordValidation.js'

test('passwordUTF8Bytes counts UTF-8 bytes instead of JavaScript characters', () => {
  assert.equal(passwordUTF8Bytes('a'.repeat(72)), 72)
  assert.equal(passwordUTF8Bytes('中'.repeat(24)), 72)
  assert.equal(passwordUTF8Bytes('中'.repeat(25)), 75)
})

test('passwordByteLimitRule rejects values over bcrypt byte limit', () => {
  let message
  passwordByteLimitRule('中'.repeat(25), (error) => {
    message = error
  })
  assert.match(message, /72 字节/)

  passwordByteLimitRule('中'.repeat(24), (error) => {
    message = error
  })
  assert.equal(message, undefined)
})

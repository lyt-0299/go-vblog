const encoder = new TextEncoder()

export function passwordUTF8Bytes(value) {
  return encoder.encode(value ?? '').length
}

// Arco 自定义 validator 通过 callback 返回错误；bcrypt 上限按 UTF-8 字节而不是字符计算。
export function passwordByteLimitRule(value, callback) {
  if (passwordUTF8Bytes(value) > 72) {
    callback('密码 UTF-8 编码后不能超过 72 字节')
    return
  }
  callback()
}

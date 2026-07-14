import { ref, watchEffect } from 'vue'

import { can } from '../stores/access.js'

const permissionEffectKey = Symbol('permission-effect')

export function createPermissionDirective(canPermission = can) {
  return {
    mounted(element, binding) {
      // binding 本身不是一个可以长期追踪的 ref；单独保存 code，updated 时再修改它。
      const code = ref(binding.value)
      const stop = watchEffect(() => {
        // watchEffect 会同时订阅 code 和 canPermission 内读取的响应式权限状态。
        // 指令只控制入口显示；后端 RBAC 中间件仍是最终安全边界。
        element.hidden = !canPermission(code.value)
      })
      element[permissionEffectKey] = { code, stop }
    },
    updated(element, binding) {
      const effect = element[permissionEffectKey]
      if (effect) effect.code.value = binding.value
    },
    unmounted(element) {
      // DOM 销毁后停止响应式副作用，避免闭包继续持有 element。
      element[permissionEffectKey]?.stop()
      delete element[permissionEffectKey]
    },
  }
}

export const permission = createPermissionDirective()

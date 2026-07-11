import { can } from '../stores/access.js'

export const permission = {
  mounted(element, binding) {
    // 指令只控制入口显示；后端 RBAC 中间件仍是最终安全边界。
    element.hidden = !can(binding.value)
  },
  updated(element, binding) {
    element.hidden = !can(binding.value)
  },
}

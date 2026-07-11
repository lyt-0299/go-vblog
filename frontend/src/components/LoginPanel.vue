<script setup>
import { reactive } from 'vue'

defineProps({ loading: { type: Boolean, default: false }, message: { type: String, default: '' } })
const emit = defineEmits(['submit'])
const form = reactive({ username: '', password: '' })

function submit() {
  emit('submit', { username: form.username.trim(), password: form.password })
}
</script>

<template>
  <section class="panel">
    <p class="step">STEP 1</p>
    <h2>登录获取访问凭证</h2>
    <form class="form-grid" @submit.prevent="submit">
      <label>用户名<input v-model.trim="form.username" required minlength="3" maxlength="64" autocomplete="username" /></label>
      <label>密码<input v-model="form.password" type="password" required minlength="6" maxlength="72" autocomplete="current-password" /></label>
      <button type="submit" :disabled="loading">{{ loading ? '登录中...' : '登录' }}</button>
    </form>
    <p class="message" role="status">{{ message }}</p>
  </section>
</template>

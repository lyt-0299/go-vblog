<script setup>
import { reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  Alert as AAlert,
  Button as AButton,
  Form as AForm,
  FormItem as AFormItem,
  Input as AInput,
  InputPassword as AInputPassword,
} from '@arco-design/web-vue'
import { login } from '../services/authService.js'

const route = useRoute()
const router = useRouter()
const loading = ref(false)
const errorMessage = ref('')
const form = reactive({ username: '', password: '' })
const rules = {
  username: [{ required: true, message: '请输入用户名' }],
  password: [{ required: true, minLength: 6, message: '密码至少 6 位' }],
}

async function submit({ values, errors }) {
  if (errors) return
  loading.value = true
  errorMessage.value = ''
  try {
    await login({ username: values.username.trim(), password: values.password })
    const target = typeof route.query.redirect === 'string' ? route.query.redirect : '/admin/blogs'
    await router.replace(target)
  } catch (error) {
    errorMessage.value = error.message
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <main class="login-page">
    <section class="login-card">
      <p class="eyebrow">STAGE 08 · VUE ADMIN</p>
      <h1>登录后台</h1>
      <a-alert v-if="errorMessage" type="error">{{ errorMessage }}</a-alert>
      <a-form :model="form" :rules="rules" layout="vertical" @submit="submit">
        <a-form-item field="username" label="用户名"><a-input v-model="form.username" /></a-form-item>
        <a-form-item field="password" label="密码"><a-input-password v-model="form.password" /></a-form-item>
        <a-button type="primary" html-type="submit" long :loading="loading">登录</a-button>
      </a-form>
    </section>
  </main>
</template>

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
  Message,
} from '@arco-design/web-vue'
import { login } from '../services/authService.js'
import { getErrorInfo } from '../services/http.js'
import { passwordByteLimitRule } from '../utils/passwordValidation.js'

const router = useRouter()
// route 提供登录前保存的 redirect Query；router 负责成功后的页面跳转。
const route = useRoute()
// loading/errorInfo/form 分别保存提交状态、可展示错误和表单输入。
const loading = ref(false)
const errorInfo = ref(null)
const form = reactive({ username: '', password: '' })
const rules = {
  username: [
    { required: true, message: '请输入用户名' },
    { minLength: 3, maxLength: 64, message: '用户名长度应为 3 到 64 个字符' },
  ],
  password: [
    { required: true, message: '请输入密码' },
    { minLength: 6, message: '密码至少需要 6 个字符' },
    { validator: passwordByteLimitRule },
  ],
}

async function handleSubmit({ values, errors }) {
  if (errors) return
  loading.value = true
  errorInfo.value = null
  try {
    await login({ username: values.username.trim(), password: values.password })
    Message.success('登录成功')
    const target = typeof route.query.redirect === 'string' ? route.query.redirect : '/admin/blogs'
    await router.replace(target)
  } catch (error) {
    errorInfo.value = getErrorInfo(error)
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <main class="login-page">
    <section class="login-card">
      <p class="eyebrow">STAGE 09 · AUTH CONSOLE</p>
      <h1>登录 Vblog 控制台</h1>
      <p class="subtitle">登录后，受保护请求会自动携带 Bearer Token。</p>
      <a-alert v-if="errorInfo" type="error" class="login-alert">
        <p>{{ errorInfo.message }}</p>
        <small v-if="errorInfo.requestID">request_id: {{ errorInfo.requestID }}</small>
      </a-alert>
      <a-form :model="form" :rules="rules" layout="vertical" @submit="handleSubmit">
        <a-form-item field="username" label="用户名">
          <a-input v-model="form.username" allow-clear autocomplete="username" placeholder="请输入用户名" />
        </a-form-item>
        <a-form-item field="password" label="密码">
          <a-input-password v-model="form.password" allow-clear autocomplete="current-password" placeholder="请输入密码" />
        </a-form-item>
        <a-button type="primary" html-type="submit" long :loading="loading">登录</a-button>
      </a-form>
    </section>
  </main>
</template>

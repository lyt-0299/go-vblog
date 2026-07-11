<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  Alert as AAlert,
  Button as AButton,
  Card as ACard,
  Form as AForm,
  FormItem as AFormItem,
  Input as AInput,
  Message,
  Option as AOption,
  Select as ASelect,
  Space as ASpace,
  Spin as ASpin,
  Textarea as ATextarea,
} from '@arco-design/web-vue'
import { MdEditor } from 'md-editor-v3'
import 'md-editor-v3/lib/style.css'
import { createBlog, getBlog, updateBlog } from '../services/blogService.js'
import { getErrorInfo } from '../services/http.js'

const route = useRoute()
const router = useRouter()
const loading = ref(false)
const saving = ref(false)
const errorInfo = ref(null)
const isEdit = computed(() => route.name === 'blog-edit')
const blogID = computed(() => String(route.params.id || ''))
const form = reactive({ title: '', summary: '', status: 'draft', content: '' })
const rules = {
  title: [{ required: true, maxLength: 128, message: '请输入不超过 128 个字符的标题' }],
  content: [{ required: true, message: '请输入文章正文' }],
  summary: [{ maxLength: 512, message: '摘要不能超过 512 个字符' }],
}

async function loadDetail() {
  if (!isEdit.value) return
  loading.value = true
  errorInfo.value = null
  try {
    Object.assign(form, await getBlog(blogID.value))
  } catch (error) {
    errorInfo.value = getErrorInfo(error)
  } finally {
    loading.value = false
  }
}

async function submit({ errors }) {
  if (errors) return
  saving.value = true
  errorInfo.value = null
  const payload = {
    title: form.title.trim(),
    summary: form.summary.trim(),
    status: form.status,
    content: form.content,
  }
  try {
    if (isEdit.value) await updateBlog(blogID.value, payload)
    else await createBlog(payload)
    Message.success(isEdit.value ? '文章已保存' : '文章已创建')
    await router.push({ name: 'blogs' })
  } catch (error) {
    errorInfo.value = getErrorInfo(error)
  } finally {
    saving.value = false
  }
}

onMounted(loadDetail)
</script>

<template>
  <a-card :title="isEdit ? '编辑文章' : '新建文章'">
    <a-spin :loading="loading" class="editor-spin">
      <a-alert v-if="errorInfo" type="error" class="editor-alert">
        {{ errorInfo.message }}
        <small v-if="errorInfo.requestID">request_id: {{ errorInfo.requestID }}</small>
      </a-alert>
      <a-form :model="form" :rules="rules" layout="vertical" @submit="submit">
        <a-form-item field="title" label="标题"><a-input v-model="form.title" :max-length="128" show-word-limit /></a-form-item>
        <a-form-item field="summary" label="摘要"><a-textarea v-model="form.summary" :max-length="512" show-word-limit /></a-form-item>
        <a-form-item field="status" label="状态">
          <a-select v-model="form.status" style="width: 220px">
            <a-option value="draft">草稿</a-option>
            <a-option value="published">已发布</a-option>
            <a-option value="archived">已归档</a-option>
          </a-select>
        </a-form-item>
        <a-form-item field="content" label="正文（Markdown）"><MdEditor v-model="form.content" language="zh-CN" /></a-form-item>
        <a-space>
          <a-button type="primary" html-type="submit" :loading="saving">保存</a-button>
          <a-button @click="router.back()">取消</a-button>
        </a-space>
      </a-form>
    </a-spin>
  </a-card>
</template>

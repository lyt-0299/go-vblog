<script setup>
import { reactive } from 'vue'
import {
  Button as AButton,
  Form as AForm,
  FormItem as AFormItem,
  Input as AInput,
  Select as ASelect,
  Option as AOption,
} from '@arco-design/web-vue'

defineProps({ disabled: { type: Boolean, default: false } })
const emit = defineEmits(['search'])
const filter = reactive({ keyword: '', status: '' })

function submit() {
  emit('search', {
    keyword: filter.keyword.trim(),
    status: filter.status,
    page: 1,
    pageSize: 10,
  })
}
</script>

<template>
  <a-form :model="filter" layout="inline" @submit="submit">
    <a-form-item field="keyword" label="关键字">
      <a-input v-model="filter.keyword" allow-clear placeholder="标题或摘要" />
    </a-form-item>
    <a-form-item field="status" label="状态">
      <a-select v-model="filter.status" allow-clear placeholder="全部状态" style="width: 160px">
        <a-option value="draft">草稿</a-option>
        <a-option value="published">已发布</a-option>
        <a-option value="archived">已归档</a-option>
      </a-select>
    </a-form-item>
    <a-button type="primary" html-type="submit" :disabled="disabled">查询</a-button>
  </a-form>
</template>

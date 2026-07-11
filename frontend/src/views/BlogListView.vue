<script setup>
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Alert as AAlert, Button as AButton, Card as ACard, Message, Pagination as APagination } from '@arco-design/web-vue'
import BlogFilter from '../components/BlogFilter.vue'
import BlogTable from '../components/BlogTable.vue'
import { useBlogList } from '../composables/useBlogList.js'
import { deleteBlog } from '../services/blogService.js'
import { getErrorInfo } from '../services/http.js'

const router = useRouter()
const filter = ref({ page: 1, pageSize: 10, keyword: '', status: '' })
const deleting = ref(false)
const blogs = useBlogList()

function search(nextFilter) {
  filter.value = nextFilter
  blogs.load(nextFilter)
}

function changePage(page) {
  filter.value = { ...filter.value, page }
  blogs.load(filter.value)
}

function editBlog(record) {
  router.push({ name: 'blog-edit', params: { id: record.id } })
}

async function removeBlog(record) {
  if (deleting.value) return
  deleting.value = true
  try {
    await deleteBlog(record.id)
    Message.success('文章已删除')
    if (blogs.items.value.length === 1 && filter.value.page > 1) filter.value.page -= 1
    await blogs.load(filter.value)
  } catch (error) {
    Message.error(getErrorInfo(error).message)
  } finally {
    deleting.value = false
  }
}

onMounted(() => blogs.load(filter.value))
</script>

<template>
  <a-card title="文章管理">
    <template #extra><a-button type="primary" @click="router.push({ name: 'blog-create' })">新建文章</a-button></template>
    <BlogFilter :disabled="blogs.loading.value" @search="search" />
    <a-alert v-if="blogs.errorMessage.value" type="error" class="block-gap">
      {{ blogs.errorMessage.value }}
      <small v-if="blogs.requestID.value">request_id: {{ blogs.requestID.value }}</small>
    </a-alert>
    <BlogTable
      class="block-gap"
      :items="blogs.items.value"
      :loading="blogs.loading.value || deleting"
      @edit="editBlog"
      @delete="removeBlog"
    />
    <a-pagination
      class="block-gap pagination-right"
      :current="filter.page"
      :page-size="filter.pageSize"
      :total="blogs.total.value"
      show-total
      @change="changePage"
    />
  </a-card>
</template>

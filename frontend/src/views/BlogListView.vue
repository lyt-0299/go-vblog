<script setup>
import { onMounted, ref } from 'vue'
import { Alert as AAlert, Card as ACard, Pagination as APagination } from '@arco-design/web-vue'
import BlogFilter from '../components/BlogFilter.vue'
import BlogTable from '../components/BlogTable.vue'
import { useBlogList } from '../composables/useBlogList.js'

const filter = ref({ page: 1, pageSize: 10 })
const blogs = useBlogList()

function search(nextFilter) {
  filter.value = nextFilter
  blogs.load(nextFilter)
}

function changePage(page) {
  filter.value = { ...filter.value, page }
  blogs.load(filter.value)
}

onMounted(() => blogs.load(filter.value))
</script>

<template>
  <a-card title="文章管理">
    <BlogFilter :disabled="blogs.loading.value" @search="search" />
    <a-alert v-if="blogs.errorMessage.value" type="error" class="block-gap">
      {{ blogs.errorMessage.value }}
      <small v-if="blogs.requestID.value">request_id: {{ blogs.requestID.value }}</small>
    </a-alert>
    <BlogTable :items="blogs.items.value" :loading="blogs.loading.value" class="block-gap" />
    <a-pagination
      class="block-gap pagination-right"
      :current="filter.page"
      :page-size="filter.pageSize"
      :total="blogs.total.value"
      @change="changePage"
    />
  </a-card>
</template>

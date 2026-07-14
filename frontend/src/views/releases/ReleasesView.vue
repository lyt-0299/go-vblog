<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import {
  Alert as AAlert,
  Button as AButton,
  Card as ACard,
  Descriptions as ADescriptions,
  DescriptionsItem as ADescriptionsItem,
  Form as AForm,
  FormItem as AFormItem,
  Input as AInput,
  InputNumber as AInputNumber,
  Message,
  Option as AOption,
  Pagination as APagination,
  Select as ASelect,
  Space as ASpace,
  Table as ATable,
  TableColumn as ATableColumn,
  Tag as ATag,
} from '@arco-design/web-vue'

import {
  cancelReleaseList,
  createRelease,
  decideRelease,
  getRelease,
  listReleases,
} from '../../services/releaseService.js'
import { getProfile } from '../../services/authService.js'
import { getErrorInfo } from '../../services/http.js'
import { can } from '../../stores/access.js'
import { createReleasePoller } from './releasePolling.js'

const loading = ref(false)
const submitting = ref(false)
const deciding = ref(false)
const items = ref([])
const total = ref(0)
const selectedID = ref(0)
const detail = ref(null)
const lastUpdatedAt = ref('')
const currentUserID = ref(0)
const decisionComment = ref('')
const errorInfo = reactive({ message: '', requestID: '' })
const query = reactive({ status: '', page: 1, page_size: 20 })
const form = reactive({
  application_id: undefined,
  environment: 'test',
  namespace: 'vblog',
  deployment: 'vblog-api',
  container: 'app',
  git_commit: '',
  image: '',
})
const canApply = computed(() => can('release:apply'))
const canApprove = computed(() => can('release:approve'))
const ownRelease = computed(() => currentUserID.value > 0 && detail.value?.release?.applicant_id === currentUserID.value)
const canDecide = computed(() => canApprove.value && !ownRelease.value && ['pending_approval', 'approved'].includes(detail.value?.release?.status))
let loadGeneration = 0

function rememberError(error) {
  const info = getErrorInfo(error)
  errorInfo.message = info.message
  errorInfo.requestID = info.requestID
}

function clearError() {
  errorInfo.message = ''
  errorInfo.requestID = ''
}

async function loadList() {
  const current = ++loadGeneration
  loading.value = true
  clearError()
  try {
    const page = await listReleases({
      status: query.status || undefined,
      page: query.page,
      page_size: query.page_size,
    })
    if (current !== loadGeneration) return
    items.value = page.items || []
    total.value = page.total || 0
  } catch (error) {
    if (current === loadGeneration && error?.code !== 'ERR_CANCELED') rememberError(error)
  } finally {
    if (current === loadGeneration) loading.value = false
  }
}

const poller = createReleasePoller({ fetchDetail: getRelease })

async function loadDetail(id) {
  selectedID.value = Number(id)
  await poller.load(selectedID.value, {
    onData: (value) => {
      detail.value = value
      lastUpdatedAt.value = new Date().toLocaleString()
      clearError()
    },
    onError: rememberError,
  })
}

async function submitRelease() {
  if (!form.application_id || !form.git_commit.trim() || !form.image.trim()) {
    Message.warning('请完整填写应用 ID、提交哈希和不可变镜像 digest')
    return
  }
  submitting.value = true
  clearError()
  try {
    const item = await createRelease({ ...form, application_id: Number(form.application_id) })
    Message.success(`发布申请 #${item.id} 已提交审批`)
    await loadList()
    await loadDetail(item.id)
  } catch (error) {
    rememberError(error)
  } finally {
    submitting.value = false
  }
}

async function decide(decision) {
  if (!selectedID.value) return
  deciding.value = true
  clearError()
  try {
    const value = await decideRelease(selectedID.value, {
      decision,
      comment: decisionComment.value.trim(),
    })
    detail.value = value
    decisionComment.value = ''
    Message.success(decision === 'approve' ? '审批已保存，流水线已受理' : '发布申请已拒绝')
    await loadList()
    await loadDetail(selectedID.value)
  } catch (error) {
    // 504 表示结果未知；页面保留 approved，操作者可用同一发布记录重试派发。
    const decisionError = getErrorInfo(error)
    await loadList()
    await loadDetail(selectedID.value)
    errorInfo.message = decisionError.message
    errorInfo.requestID = decisionError.requestID
  } finally {
    deciding.value = false
  }
}

function changeStatus() {
  query.page = 1
  loadList()
}

function changePage(page) {
  query.page = page
  loadList()
}

function statusColor(status) {
  return {
    pending_approval: 'orange', approved: 'blue', submitted: 'arcoblue', rejected: 'red',
    queued: 'gray', running: 'blue', succeeded: 'green', failed: 'red', canceled: 'gray',
  }[status] || 'gray'
}

onMounted(() => {
  loadList()
  getProfile().then((profile) => { currentUserID.value = Number(profile?.id) || 0 }).catch(() => {})
})
onBeforeUnmount(() => {
  loadGeneration += 1
  cancelReleaseList()
  poller.stop()
})
</script>

<template>
  <a-space direction="vertical" fill :size="16">
    <a-alert v-if="errorInfo.message" type="error">
      {{ errorInfo.message }}
      <span v-if="errorInfo.requestID">（request_id: {{ errorInfo.requestID }}）</span>
    </a-alert>

    <a-card v-if="canApply" title="申请发布">
      <a-alert type="info" style="margin-bottom: 16px">
        镜像必须使用 registry/repository@sha256:...；tag 会随时间漂移，不能作为审批快照。
      </a-alert>
      <a-form :model="form" layout="vertical" @submit-success="submitRelease">
        <div class="release-form-grid">
          <a-form-item field="application_id" label="应用 ID" required>
            <a-input-number v-model="form.application_id" :min="1" :precision="0" />
          </a-form-item>
          <a-form-item field="environment" label="环境" required><a-input v-model="form.environment" /></a-form-item>
          <a-form-item field="namespace" label="Namespace" required><a-input v-model="form.namespace" /></a-form-item>
          <a-form-item field="deployment" label="Deployment" required><a-input v-model="form.deployment" /></a-form-item>
          <a-form-item field="container" label="Container" required><a-input v-model="form.container" /></a-form-item>
          <a-form-item field="git_commit" label="Git Commit" required><a-input v-model="form.git_commit" /></a-form-item>
          <a-form-item class="release-form-wide" field="image" label="不可变镜像" required>
            <a-input v-model="form.image" placeholder="registry.example.com/vblog@sha256:..." />
          </a-form-item>
        </div>
        <a-button html-type="submit" type="primary" :loading="submitting">提交审批</a-button>
      </a-form>
    </a-card>

    <a-card title="发布申请">
      <a-space style="margin-bottom: 16px">
        <a-select v-model="query.status" allow-clear placeholder="全部状态" style="width: 190px" @change="changeStatus">
          <a-option value="pending_approval">pending_approval</a-option>
          <a-option value="approved">approved</a-option>
          <a-option value="submitted">submitted</a-option>
          <a-option value="rejected">rejected</a-option>
        </a-select>
        <a-button :loading="loading" @click="loadList">刷新</a-button>
      </a-space>
      <a-table :data="items" :loading="loading" :pagination="false" row-key="id">
        <a-table-column title="ID" data-index="id" :width="80" />
        <a-table-column title="环境" data-index="environment" :width="110" />
        <a-table-column title="Deployment" data-index="deployment" />
        <a-table-column title="提交" data-index="git_commit" :width="130" />
        <a-table-column title="状态" :width="150">
          <template #cell="{ record }"><a-tag :color="statusColor(record.status)">{{ record.status }}</a-tag></template>
        </a-table-column>
        <a-table-column title="Run" :width="90">
          <template #cell="{ record }">{{ record.pipeline_run_id || '-' }}</template>
        </a-table-column>
        <a-table-column title="操作" :width="100">
          <template #cell="{ record }"><a-button type="text" @click="loadDetail(record.id)">详情</a-button></template>
        </a-table-column>
      </a-table>
      <a-pagination
        style="margin-top: 16px"
        :current="query.page"
        :page-size="query.page_size"
        :total="total"
        @change="changePage"
      />
    </a-card>

    <a-card v-if="detail" :title="`发布 #${detail.release.id}`">
      <a-descriptions :column="2" bordered>
        <a-descriptions-item label="审批状态"><a-tag :color="statusColor(detail.release.status)">{{ detail.release.status }}</a-tag></a-descriptions-item>
        <a-descriptions-item label="申请人">{{ detail.release.applicant_id }}</a-descriptions-item>
        <a-descriptions-item label="目标">{{ detail.release.environment }}/{{ detail.release.namespace }}/{{ detail.release.deployment }}</a-descriptions-item>
        <a-descriptions-item label="容器">{{ detail.release.container }}</a-descriptions-item>
        <a-descriptions-item label="Git Commit">{{ detail.release.git_commit }}</a-descriptions-item>
        <a-descriptions-item label="Pipeline Run">{{ detail.release.pipeline_run_id || '-' }}</a-descriptions-item>
        <a-descriptions-item label="最后刷新">{{ lastUpdatedAt || '-' }}</a-descriptions-item>
        <a-descriptions-item label="镜像" :span="2"><code class="break-text">{{ detail.release.image }}</code></a-descriptions-item>
      </a-descriptions>

      <a-descriptions v-if="detail.approval" :column="2" bordered style="margin-top: 16px">
        <a-descriptions-item label="审批人">{{ detail.approval.approver_id }}</a-descriptions-item>
        <a-descriptions-item label="决定">{{ detail.approval.decision }}</a-descriptions-item>
        <a-descriptions-item label="审批意见" :span="2">{{ detail.approval.comment || '-' }}</a-descriptions-item>
      </a-descriptions>

      <a-space v-if="canDecide" style="margin-top: 16px">
        <a-input v-model="decisionComment" :max-length="512" placeholder="审批意见（可选）" style="width: 360px" />
        <a-button type="primary" :loading="deciding" @click="decide('approve')">
          {{ detail.release.status === 'approved' ? '重试派发' : '批准并派发' }}
        </a-button>
        <a-button v-if="detail.release.status === 'pending_approval'" status="danger" :loading="deciding" @click="decide('reject')">拒绝</a-button>
      </a-space>
      <a-alert v-else-if="ownRelease && canApprove" type="warning" style="margin-top: 16px">
        申请人不能审批自己的发布，请由另一位审批人处理。
      </a-alert>

      <template v-if="detail.run">
        <a-descriptions :column="2" bordered style="margin-top: 16px">
          <a-descriptions-item label="执行状态"><a-tag :color="statusColor(detail.run.status)">{{ detail.run.status }}</a-tag></a-descriptions-item>
          <a-descriptions-item label="进度">{{ detail.run.current_step }}/{{ detail.run.total_steps }}</a-descriptions-item>
          <a-descriptions-item label="request_id">{{ detail.run.request_id || '-' }}</a-descriptions-item>
          <a-descriptions-item label="错误">{{ detail.run.error || '-' }}</a-descriptions-item>
        </a-descriptions>
        <a-table :data="detail.run.steps || []" :pagination="false" row-key="id" style="margin-top: 16px">
          <a-table-column title="顺序" data-index="position" :width="80" />
          <a-table-column title="步骤" data-index="name" />
          <a-table-column title="类型" data-index="kind" />
          <a-table-column title="状态" :width="120">
            <template #cell="{ record }"><a-tag :color="statusColor(record.status)">{{ record.status }}</a-tag></template>
          </a-table-column>
          <a-table-column title="错误" data-index="error" />
        </a-table>
      </template>
    </a-card>
  </a-space>
</template>

<style scoped>
.release-form-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
  gap: 0 16px;
}

.release-form-wide {
  grid-column: 1 / -1;
}

.break-text {
  overflow-wrap: anywhere;
}
</style>

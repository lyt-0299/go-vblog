<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import {
  Alert as AAlert,
  Button as AButton,
  Card as ACard,
  Form as AForm,
  FormItem as AFormItem,
  Input as AInput,
  InputNumber as AInputNumber,
  Space as ASpace,
  Table as ATable,
  TableColumn as ATableColumn,
  Tag as ATag,
} from '@arco-design/web-vue'

import {
  cancelDeploymentList,
  listDeployments,
  updateDeploymentImage,
} from '../../services/kubeService.js'
import { getErrorInfo } from '../../services/http.js'
import { can } from '../../stores/access.js'

const loading = ref(false)
const loadingMore = ref(false)
const updating = ref(false)
const items = ref([])
const continueToken = ref('')
const resourceVersion = ref('')
const errorInfo = reactive({ message: '', requestID: '' })
const filters = reactive({ namespace: 'default', label_selector: '', limit: 100 })
const activeQuery = reactive({ namespace: 'default', label_selector: '', limit: 100 })
const edit = reactive({ namespace: '', name: '', container: '', image: '' })
const updateResult = ref(null)
const canPatch = computed(() => can('k8s:deployment:patch'))
let loadGeneration = 0

function rememberError(error) {
  const info = getErrorInfo(error)
  errorInfo.message = info.message
  errorInfo.requestID = info.requestID
}

async function load({ append = false } = {}) {
  const current = ++loadGeneration
  if (append) loadingMore.value = true
  else loading.value = true
  errorInfo.message = ''
  errorInfo.requestID = ''
  try {
    const data = await listDeployments(activeQuery.namespace, {
      label_selector: activeQuery.label_selector || undefined,
      limit: Number(activeQuery.limit),
      continue: append ? continueToken.value : undefined,
    })
    if (current !== loadGeneration) return
    const nextItems = data.items || []
    items.value = append ? [...items.value, ...nextItems] : nextItems
    continueToken.value = data.continue || ''
    resourceVersion.value = data.resource_version || ''
  } catch (error) {
    if (current === loadGeneration && error?.code !== 'ERR_CANCELED') rememberError(error)
  } finally {
    if (current === loadGeneration) {
      loading.value = false
      loadingMore.value = false
    }
  }
}

function search() {
  const namespace = filters.namespace.trim()
  if (!namespace) {
    errorInfo.message = 'Namespace 不能为空'
    return
  }
  activeQuery.namespace = namespace
  activeQuery.label_selector = filters.label_selector.trim()
  activeQuery.limit = Number(filters.limit || 100)
  items.value = []
  continueToken.value = ''
  resourceVersion.value = ''
  load()
}

function prepareUpdate(deployment, container) {
  edit.namespace = deployment.namespace
  edit.name = deployment.name
  edit.container = container.name
  edit.image = container.image
  updateResult.value = null
}

async function submitUpdate() {
  if (!edit.name || !edit.container || !edit.image.trim()) return
  updating.value = true
  errorInfo.message = ''
  errorInfo.requestID = ''
  try {
    const result = await updateDeploymentImage(edit.namespace, edit.name, {
      container: edit.container,
      image: edit.image.trim(),
    })
    updateResult.value = result
    const deployment = items.value.find(
      (item) => item.namespace === result.namespace && item.name === result.name,
    )
    const container = deployment?.containers?.find((item) => item.name === result.container)
    if (container) container.image = result.image
  } catch (error) {
    rememberError(error)
  } finally {
    updating.value = false
  }
}

onMounted(search)
onBeforeUnmount(() => {
  loadGeneration += 1
  cancelDeploymentList()
})
</script>

<template>
  <a-space direction="vertical" fill :size="16">
    <a-alert v-if="errorInfo.message" type="error">
      {{ errorInfo.message }}
      <span v-if="errorInfo.requestID">（request_id: {{ errorInfo.requestID }}）</span>
    </a-alert>

    <a-card title="Deployment 查询">
      <a-form :model="filters" layout="inline" @submit-success="search">
        <a-form-item field="namespace" label="Namespace" required>
          <a-input v-model="filters.namespace" placeholder="default" style="width: 180px" />
        </a-form-item>
        <a-form-item field="label_selector" label="Label selector">
          <a-input v-model="filters.label_selector" placeholder="app=api" style="width: 220px" />
        </a-form-item>
        <a-form-item field="limit" label="每批数量">
          <a-input-number v-model="filters.limit" :min="1" :max="200" :precision="0" style="width: 120px" />
        </a-form-item>
        <a-button html-type="submit" type="primary" :loading="loading">查询</a-button>
      </a-form>
    </a-card>

    <a-card title="Deployment">
      <a-space direction="vertical" fill>
        <span v-if="resourceVersion">列表 resourceVersion：{{ resourceVersion }}</span>
        <a-table :data="items" :loading="loading" :pagination="false" row-key="uid">
          <a-table-column title="名称" data-index="name" />
          <a-table-column title="副本" :width="150">
            <template #cell="{ record }">
              {{ record.ready_replicas }}/{{ record.desired_replicas }} ready
            </template>
          </a-table-column>
          <a-table-column title="容器镜像">
            <template #cell="{ record }">
              <a-space direction="vertical" align="start">
                <a-space v-for="container in record.containers || []" :key="container.name">
                  <a-tag>{{ container.name }}</a-tag>
                  <span>{{ container.image }}</span>
                  <a-button v-if="canPatch" size="mini" @click="prepareUpdate(record, container)">修改</a-button>
                </a-space>
              </a-space>
            </template>
          </a-table-column>
          <a-table-column title="Generation" data-index="generation" :width="120" />
          <a-table-column title="resourceVersion" data-index="resource_version" :width="160" />
        </a-table>
        <a-button v-if="continueToken" :loading="loadingMore" @click="load({ append: true })">
          加载下一批
        </a-button>
      </a-space>
    </a-card>

    <a-card v-if="canPatch && edit.name" title="更新单个容器镜像">
      <a-form :model="edit" layout="vertical" @submit-success="submitUpdate">
        <a-form-item label="目标">
          <span>{{ edit.namespace }}/{{ edit.name }} · {{ edit.container }}</span>
        </a-form-item>
        <a-form-item field="image" label="新镜像" required>
          <a-input v-model="edit.image" :max-length="512" />
        </a-form-item>
        <a-button html-type="submit" type="primary" :loading="updating">提交更新</a-button>
      </a-form>
    </a-card>

    <a-alert v-if="updateResult" type="warning">
      API Server 已接受镜像变更：{{ updateResult.previous_image }} → {{ updateResult.image }}；
      changed={{ updateResult.changed }}，generation={{ updateResult.generation }}，
      resourceVersion={{ updateResult.resource_version }}。这不代表 rollout 已完成，请继续观察副本状态。
    </a-alert>
  </a-space>
</template>

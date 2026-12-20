
<template>
  <div class="models-page">
    <el-card shadow="never">
      <template #header>
        <div class="header">
          <div>
            <h2>模型管理</h2>
            <span class="description">管理 Chat、Embedding 和 Rerank 模型</span>
          </div>
          <div class="actions">
            <el-button @click="goProviders">供应商管理</el-button>
            <el-button :icon="Refresh" @click="loadModels">刷新</el-button>
            <el-button
              v-if="canCreate"
              type="primary"
              :icon="Plus"
              @click="openCreate"
            >
              新增模型
            </el-button>
          </div>
        </div>
      </template>

      <div class="toolbar">
        <el-radio-group v-model="filterType" @change="loadModels">
          <el-radio-button value="">全部</el-radio-button>
          <el-radio-button value="chat">Chat</el-radio-button>
          <el-radio-button value="embedding">Embedding</el-radio-button>
          <el-radio-button value="rerank">Rerank</el-radio-button>
        </el-radio-group>
      </div>

      <el-table
        v-loading="loading"
        :data="models"
        row-key="id"
        border
        stripe
      >
        <el-table-column prop="id" label="ID" width="75" />

        <el-table-column
          prop="model_name"
          label="模型名称"
          min-width="150"
        />

        <el-table-column
          prop="model_code"
          label="模型编码"
          min-width="160"
        />

        <el-table-column label="模型类型" width="125">
          <template #default="{ row }">
            <el-tag :type="typeTag(row.model_type)">
              {{ typeLabel(row.model_type) }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column
          prop="provider_id"
          label="供应商 ID"
          width="105"
        />

        <el-table-column
          prop="context_window"
          label="上下文长度"
          width="115"
        />

        <el-table-column
          prop="max_output_tokens"
          label="最大输出"
          width="105"
        />

        <el-table-column label="流式输出" width="95">
          <template #default="{ row }">
            <el-tag :type="row.supports_stream ? 'success' : 'info'">
              {{ row.supports_stream ? '支持' : '不支持' }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="默认模型" width="105">
          <template #default="{ row }">
            <el-tag v-if="row.is_default" type="success">默认</el-tag>
            <span v-else class="muted">—</span>
          </template>
        </el-table-column>

        <el-table-column label="状态" width="95">
          <template #default="{ row }">
            <el-tag :type="row.status === 1 ? 'success' : 'danger'">
              {{ row.status === 1 ? '启用' : '禁用' }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="操作" fixed="right" width="330">
          <template #default="{ row }">
          <el-button
            v-if="canInvoke && row.model_type !== 'rerank'"
            link
            type="primary"
            :loading="testingModelId === row.id"
            :disabled="row.status !== 1"
            @click="testModel(row)"
          >
            测试连接
          </el-button>
            <el-button
              v-if="canUpdate"
              link
              type="primary"
              @click="openEdit(row)"
            >
              编辑
            </el-button>

            <el-button
              v-if="canUpdate && row.status === 1 && !row.is_default"
              link
              type="success"
              @click="setDefault(row)"
            >
              设为默认
            </el-button>

            <el-button
              v-if="canUpdate"
              link
              :type="row.status === 1 ? 'warning' : 'success'"
              @click="toggleStatus(row)"
            >
              {{ row.status === 1 ? '禁用' : '启用' }}
            </el-button>

            <el-button
              v-if="canDelete"
              link
              type="danger"
              @click="removeModel(row)"
            >
              删除
            </el-button>
          </template>
        </el-table-column>

        <template #empty>
          <el-empty description="暂无模型数据" />
        </template>
      </el-table>
    </el-card>

    <el-dialog
      v-model="dialogVisible"
      :title="isEdit ? '编辑模型' : '新增模型'"
      width="650px"
      destroy-on-close
      @closed="resetForm"
    >
      <el-form
        ref="formRef"
        :model="form"
        :rules="rules"
        label-width="125px"
      >
        <el-form-item label="供应商" prop="provider_id">
          <el-select
            v-model="form.provider_id"
            placeholder="请选择供应商"
            style="width: 100%"
          >
            <el-option
              v-for="item in enabledProviders"
              :key="item.id"
              :label="`${item.name} (${item.provider_code})`"
              :value="item.id"
            />
          </el-select>
        </el-form-item>

        <el-form-item label="模型编码" prop="model_code">
          <el-input
            v-model="form.model_code"
            :disabled="isEdit"
            placeholder="例如：deepseek-chat"
          />
          <div v-if="isEdit" class="form-tip">
            模型编码创建后不可修改。
          </div>
        </el-form-item>

        <el-form-item label="模型名称" prop="model_name">
          <el-input
            v-model="form.model_name"
            placeholder="请输入模型名称"
          />
        </el-form-item>

        <el-form-item label="模型类型" prop="model_type">
          <el-select
            v-model="form.model_type"
            style="width: 100%"
            :disabled="isEdit"
          >
            <el-option label="Chat 对话模型" value="chat" />
            <el-option label="Embedding 向量模型" value="embedding" />
            <el-option label="Rerank 重排模型" value="rerank" />
          </el-select>
          <div v-if="isEdit" class="form-tip">
            编辑时暂不允许修改模型类型。
          </div>
        </el-form-item>

        <el-form-item label="上下文长度">
          <el-input-number
            v-model="form.context_window"
            :min="0"
            :max="10000000"
            style="width: 100%"
          />
        </el-form-item>

        <el-form-item label="最大输出 Token">
          <el-input-number
            v-model="form.max_output_tokens"
            :min="0"
            :max="10000000"
            style="width: 100%"
          />
        </el-form-item>

        <el-form-item label="支持流式输出">
          <el-switch v-model="form.supports_stream" />
        </el-form-item>

        <el-form-item label="设为默认模型">
          <el-switch v-model="form.is_default" />
        </el-form-item>

        <el-form-item label="模型参数">
          <el-input
            v-model="form.parameters"
            type="textarea"
            :rows="5"
            placeholder='请输入 JSON，例如：{"temperature":0.7}'
          />
          <div class="form-tip">
            必须是合法 JSON；不需要额外参数时可以留空。
          </div>
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button
          type="primary"
          :loading="submitting"
          @click="submitForm"
        >
          保存
        </el-button>
      </template>
    </el-dialog>
    <el-dialog
      v-model="testDialogVisible"
      title="模型连接测试结果"
      width="600px"
    >
      <template v-if="testResult">
        <el-result
          :icon="testResult.success ? 'success' : 'error'"
          :title="testResult.success ? '连接成功' : '连接失败'"
          :sub-title="testResult.message"
        />

        <el-descriptions
          :column="2"
          border
          style="margin-top: 16px"
        >
          <el-descriptions-item label="模型名称">
            {{ testResult.modelName }}
          </el-descriptions-item>

          <el-descriptions-item label="模型类型">
            {{ testResult.modelType }}
          </el-descriptions-item>

          <el-descriptions-item label="请求耗时">
            {{ testResult.duration }} ms
          </el-descriptions-item>

          <template v-if="testResult.success && testResult.modelType === 'Chat'">
            <el-descriptions-item label="Prompt Tokens">
              {{ testResult.promptTokens }}
            </el-descriptions-item>

            <el-descriptions-item label="Completion Tokens">
              {{ testResult.completionTokens }}
            </el-descriptions-item>

            <el-descriptions-item label="Total Tokens">
              {{ testResult.totalTokens }}
            </el-descriptions-item>
          </template>

          <template v-if="testResult.success && testResult.modelType === 'Embedding'">
            <el-descriptions-item label="向量维度">
              {{ testResult.dimension }}
            </el-descriptions-item>

            <el-descriptions-item label="向量数量">
              {{ testResult.vectorCount }}
            </el-descriptions-item>
          </template>
        </el-descriptions>

        <div
          v-if="testResult.success && testResult.content"
          class="test-output"
        >
          <div class="test-output-title">模型返回内容</div>
          <div>{{ testResult.content }}</div>
        </div>

        <div
          v-if="testResult.success && testResult.vectorPreview"
          class="test-output"
        >
          <div class="test-output-title">向量预览（前 8 维）</div>
          <div class="vector-preview">
            {{ JSON.stringify(testResult.vectorPreview) }}
          </div>
        </div>
      </template>

      <template #footer>
        <el-button @click="testDialogVisible = false">
          关闭
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Refresh } from '@element-plus/icons-vue'

import {
  getModelListApi,
  createModelApi,
  updateModelApi,
  deleteModelApi,
  getProviderListApi,
  testChatModelApi,
  testEmbeddingModelApi,
} from '@/api/modelcenter'


import type {
  ModelItem,
  ModelType,
  CreateModelRequest,
  UpdateModelRequest,
  ProviderItem,
} from '@/types/modelcenter'

import { useUserStore } from '@/stores/user'

const router = useRouter()
const userStore = useUserStore()
const canInvoke = userStore.hasPermission('model:invoke')

// 当前正在测试的模型 ID
const testingModelId = ref<number | null>(null)

// 测试结果弹窗
const testDialogVisible = ref(false)

// 测试结果
const testResult = ref<{
  success: boolean
  modelName: string
  modelType: string
  duration: number
  message: string
  content?: string
  dimension?: number
  vectorCount?: number
  vectorPreview?: number[]
  promptTokens?: number
  completionTokens?: number
  totalTokens?: number
}>()


const loading = ref(false)
const submitting = ref(false)
const dialogVisible = ref(false)
const isEdit = ref(false)

const models = ref<ModelItem[]>([])
const providers = ref<ProviderItem[]>([])
const filterType = ref<ModelType | ''>('')
const enabledProviders = computed(() =>
  providers.value.filter(item => item.status === 1),
)

const formRef = ref()

const emptyForm = () => ({
  id: 0,
  provider_id: 0,
  model_code: '',
  model_name: '',
  model_type: 'chat' as ModelType,
  context_window: 0,
  max_output_tokens: 0,
  supports_stream: true,
  is_default: false,
  parameters: '',
})

const form = reactive(emptyForm())

const canCreate = userStore.hasPermission('model:create')
const canUpdate = userStore.hasPermission('model:update')
const canDelete = userStore.hasPermission('model:delete')

const rules = {
  provider_id: [
    { required: true, message: '请选择供应商', trigger: 'change' },
  ],
  model_code: [
    { required: true, message: '请输入模型编码', trigger: 'blur' },
  ],
  model_name: [
    { required: true, message: '请输入模型名称', trigger: 'blur' },
  ],
  model_type: [
    { required: true, message: '请选择模型类型', trigger: 'change' },
  ],
}

function typeLabel(type: string) {
  const labels: Record<string, string> = {
    chat: 'Chat',
    embedding: 'Embedding',
    rerank: 'Rerank',
  }
  return labels[type] || type
}

function typeTag(type: string) {
  const tags: Record<string, string> = {
    chat: 'primary',
    embedding: 'success',
    rerank: 'warning',
  }
  return tags[type] || 'info'
}

/**
 * Go []byte 在 JSON 中会编码成 Base64。
 * 将接口返回的参数解码为可编辑的 JSON 文本。
 */
function decodeParameters(value: string | null): string {
  if (!value) return ''

  try {
    const binary = atob(value)
    const bytes = Uint8Array.from(binary, char => char.charCodeAt(0))
    const decoded = new TextDecoder().decode(bytes)

    // 兼容后端返回的非 JSON 空值
    JSON.parse(decoded)
    return JSON.stringify(JSON.parse(decoded), null, 2)
  } catch {
    return ''
  }
}

function parseParameters(): Record<string, unknown> | undefined {
  const value = form.parameters.trim()
  if (!value) return undefined

  const parsed: unknown = JSON.parse(value)

  if (
    parsed === null ||
    Array.isArray(parsed) ||
    typeof parsed !== 'object'
  ) {
    throw new Error('模型参数必须是 JSON 对象')
  }

  return parsed as Record<string, unknown>
}

async function loadModels() {
  loading.value = true

  try {
    models.value = await getModelListApi(
      filterType.value || undefined,
    )
  } catch (error) {
    ElMessage.error(
      error instanceof Error ? error.message : '获取模型列表失败',
    )
  } finally {
    loading.value = false
  }
}

async function loadProviders() {
  try {
    providers.value = await getProviderListApi()
  } catch (error) {
    ElMessage.error(
      error instanceof Error ? error.message : '获取供应商列表失败',
    )
  }
}

function goProviders() {
  router.push('/model-center')
}

function openCreate() {
  if (providers.value.length === 0) {
    ElMessage.warning('请先创建并启用一个模型供应商')
    return
  }

  isEdit.value = false
  Object.assign(form, emptyForm())
  dialogVisible.value = true
}

function openEdit(row: ModelItem) {
  isEdit.value = true

  Object.assign(form, {
    id: row.id,
    provider_id: row.provider_id,
    model_code: row.model_code,
    model_name: row.model_name,
    model_type: row.model_type,
    context_window: row.context_window,
    max_output_tokens: row.max_output_tokens,
    supports_stream: row.supports_stream,
    is_default: row.is_default,
    parameters: decodeParameters(row.parameters),
  })

  dialogVisible.value = true
}

function resetForm() {
  Object.assign(form, emptyForm())
  formRef.value?.clearValidate()
}

async function submitForm() {
  if (!formRef.value) return

  try {
    await formRef.value.validate()

    const parameters = parseParameters()
    submitting.value = true

    if (isEdit.value) {
      const payload: UpdateModelRequest = {
        provider_id: form.provider_id,
        model_name: form.model_name.trim(),
        context_window: form.context_window,
        max_output_tokens: form.max_output_tokens,
        supports_stream: form.supports_stream,
        is_default: form.is_default,
      }

      if (parameters !== undefined) {
        payload.parameters = parameters
      }

      await updateModelApi(form.id, payload)
      ElMessage.success('模型修改成功')
    } else {
      const payload: CreateModelRequest = {
        provider_id: form.provider_id,
        model_code: form.model_code.trim(),
        model_name: form.model_name.trim(),
        model_type: form.model_type,
        context_window: form.context_window,
        max_output_tokens: form.max_output_tokens,
        supports_stream: form.supports_stream,
        is_default: form.is_default,
      }

      if (parameters !== undefined) {
        payload.parameters = parameters
      }

      await createModelApi(payload)
      ElMessage.success('模型创建成功')
    }

    dialogVisible.value = false
    await loadModels()
  } catch (error) {
    if (error instanceof Error) {
      ElMessage.error(error.message)
    }
  } finally {
    submitting.value = false
  }
}

async function setDefault(row: ModelItem) {
  try {
    await ElMessageBox.confirm(
      `确定将「${row.model_name}」设为默认 ${typeLabel(row.model_type)} 模型吗？`,
      '设置默认模型',
      { type: 'warning' },
    )

    await updateModelApi(row.id, { is_default: true })
    ElMessage.success('默认模型设置成功')
    await loadModels()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error(
        error instanceof Error ? error.message : '设置默认模型失败',
      )
    }
  }
}

async function toggleStatus(row: ModelItem) {
  const nextStatus = row.status === 1 ? 0 : 1

  try {
    await updateModelApi(row.id, {
      status: nextStatus as 0 | 1,
    })

    ElMessage.success(nextStatus === 1 ? '模型已启用' : '模型已禁用')
    await loadModels()
  } catch (error) {
    ElMessage.error(
      error instanceof Error ? error.message : '修改模型状态失败',
    )
  }
}

async function testModel(row: ModelItem) {
  if (testingModelId.value !== null) return

  testingModelId.value = row.id

  const startTime = performance.now()

  try {
    if (row.model_type === 'chat') {
      const result = await testChatModelApi(row.id)
      const duration = Math.round(performance.now() - startTime)

      testResult.value = {
        success: true,
        modelName: row.model_name,
        modelType: 'Chat',
        duration,
        message: '模型连接成功',
        content: result.content,
        promptTokens: result.prompt_tokens,
        completionTokens: result.completion_tokens,
        totalTokens: result.total_tokens,
      }
    } else if (row.model_type === 'embedding') {
      const result = await testEmbeddingModelApi(row.id)
      const duration = Math.round(performance.now() - startTime)

      const firstVector = result.vectors?.[0] || []

      testResult.value = {
        success: true,
        modelName: row.model_name,
        modelType: 'Embedding',
        duration,
        message: 'Embedding 模型连接成功',
        dimension: result.dimension,
        vectorCount: result.vectors?.length || 0,
        vectorPreview: firstVector.slice(0, 8),
      }
    } else {
      ElMessage.warning('当前暂不支持该类型模型的连接测试')
      return
    }
  } catch (error) {
    const duration = Math.round(performance.now() - startTime)

    testResult.value = {
      success: false,
      modelName: row.model_name,
      modelType: typeLabel(row.model_type),
      duration,
      message: error instanceof Error
        ? error.message
        : '模型连接失败',
    }
  } finally {
    testingModelId.value = null
  }

  testDialogVisible.value = true
}

async function removeModel(row: ModelItem) {
  try {
    await ElMessageBox.confirm(
      `确定删除模型「${row.model_name}」吗？`,
      '删除确认',
      { type: 'warning' },
    )

    await deleteModelApi(row.id)
    ElMessage.success('模型删除成功')
    await loadModels()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error(
        error instanceof Error ? error.message : '删除模型失败',
      )
    }
  }
}

onMounted(async () => {
  await Promise.all([loadProviders(), loadModels()])
})
</script>

<style scoped>
.models-page {
  padding: 20px;
}

.header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 16px;
}

.header h2 {
  margin: 0 0 8px;
  font-size: 20px;
}

.description,
.form-tip,
.muted {
  color: #909399;
  font-size: 12px;
}

.actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.toolbar {
  margin-bottom: 18px;
}

.form-tip {
  margin-top: 5px;
  line-height: 1.5;
}

.test-output {
  margin-top: 20px;
  padding: 14px;
  background: #f5f7fa;
  border-radius: 6px;
  line-height: 1.7;
  word-break: break-all;
}

.test-output-title {
  margin-bottom: 8px;
  font-weight: 600;
  color: #303133;
}

.vector-preview {
  font-family: Consolas, monospace;
  font-size: 12px;
  color: #606266;
}
</style>

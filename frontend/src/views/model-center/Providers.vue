
<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  getProviderListApi,
  createProviderApi,
  updateProviderApi,
  deleteProviderApi,
} from '@/api/modelcenter'
import type {
  ProviderItem,
  CreateProviderRequest,
} from '@/types/modelcenter'
import { useUserStore } from '@/stores/user'
import { useRouter } from 'vue-router'

const userStore = useUserStore()
const router = useRouter()

function goModels() {
  router.push('/model-center/models')
}
const loading = ref(false)
const saving = ref(false)
const actionLoadingId = ref<number | null>(null)

const providers = ref<ProviderItem[]>([])
const keyword = ref('')

const dialogVisible = ref(false)
const editingProvider = ref<ProviderItem | null>(null)

const form = reactive<CreateProviderRequest>({
  name: '',
  provider_code: 'deepseek',
  base_url: '',
  api_key: '',
})

const filteredProviders = computed(() => {
  const value = keyword.value.trim().toLowerCase()

  if (!value) return providers.value

  return providers.value.filter((item) =>
    [
      item.name,
      item.provider_code,
      item.base_url,
    ].some((field) => field.toLowerCase().includes(value)),
  )
})

function resetForm() {
  form.name = ''
  form.provider_code = 'deepseek'
  form.base_url = ''
  form.api_key = ''
  editingProvider.value = null
}

function openCreateDialog() {
  resetForm()
  dialogVisible.value = true
}

function openEditDialog(row: ProviderItem) {
  resetForm()
  editingProvider.value = row
  form.name = row.name
  form.provider_code = row.provider_code
  form.base_url = row.base_url
  dialogVisible.value = true
}

async function loadProviders() {
  loading.value = true

  try {
    providers.value = await getProviderListApi()
  } catch (error) {
    ElMessage.error(
      error instanceof Error ? error.message : '获取供应商列表失败',
    )
  } finally {
    loading.value = false
  }
}

async function handleSave() {
  const name = form.name.trim()
  const baseURL = form.base_url.trim()
  const apiKey = form.api_key.trim()

  if (!name || !baseURL) {
    ElMessage.warning('请填写供应商名称和 API 地址')
    return
  }

  if (name.length > 100 || baseURL.length > 500) {
    ElMessage.warning('供应商名称或 API 地址超出长度限制')
    return
  }

  if (!editingProvider.value && !apiKey) {
    ElMessage.warning('请输入 API Key')
    return
  }

  if (editingProvider.value && apiKey && apiKey.length === 0) {
    ElMessage.warning('API Key 不能为空')
    return
  }

  saving.value = true

  try {
    if (editingProvider.value) {
      const data: {
        name?: string
        base_url?: string
        api_key?: string
      } = {
        name,
        base_url: baseURL,
      }

      // 只有用户填写了新密钥，才提交 API Key
      if (apiKey) {
        data.api_key = apiKey
      }

      await updateProviderApi(editingProvider.value.id, data)

      ElMessage.success('供应商修改成功')
    } else {
      await createProviderApi({
        name,
        provider_code: form.provider_code,
        base_url: baseURL,
        api_key: apiKey,
      })

      ElMessage.success('供应商创建成功')
    }

    dialogVisible.value = false
    await loadProviders()
  } catch (error) {
    ElMessage.error(
      error instanceof Error ? error.message : '保存供应商失败',
    )
  } finally {
    saving.value = false
  }
}

async function handleToggleStatus(row: ProviderItem) {
  const nextStatus = row.status === 1 ? 0 : 1
  const action = nextStatus === 1 ? '启用' : '禁用'

  try {
    await ElMessageBox.confirm(
      `确定要${action}供应商「${row.name}」吗？`,
      `${action}供应商`,
      {
        type: 'warning',
        confirmButtonText: '确定',
        cancelButtonText: '取消',
      },
    )

    actionLoadingId.value = row.id

    await updateProviderApi(row.id, {
      status: nextStatus,
    })

    ElMessage.success(`${action}成功`)
    await loadProviders()
  } catch (error) {
    if (error !== 'cancel' && error !== 'close') {
      ElMessage.error(
        error instanceof Error ? error.message : `${action}失败`,
      )
    }
  } finally {
    actionLoadingId.value = null
  }
}

async function handleDelete(row: ProviderItem) {
  try {
    await ElMessageBox.confirm(
      `确定删除供应商「${row.name}」吗？如果该供应商仍关联模型，后端会拒绝删除。`,
      '删除供应商',
      {
        type: 'warning',
        confirmButtonText: '确认删除',
        cancelButtonText: '取消',
        confirmButtonClass: 'el-button--danger',
      },
    )

    actionLoadingId.value = row.id

    await deleteProviderApi(row.id)

    ElMessage.success('供应商删除成功')
    await loadProviders()
  } catch (error) {
    if (error !== 'cancel' && error !== 'close') {
      ElMessage.error(
        error instanceof Error ? error.message : '删除供应商失败',
      )
    }
  } finally {
    actionLoadingId.value = null
  }
}

function providerLabel(code: string) {
  const labels: Record<string, string> = {
    deepseek: 'DeepSeek',
    openai: 'OpenAI',
    compatible: 'OpenAI 兼容接口',
  }

  return labels[code] || code
}

function statusLabel(status: number) {
  return status === 1 ? '启用' : '禁用'
}

function statusType(status: number) {
  return status === 1 ? 'success' : 'info'
}

function formatDate(value?: string) {
  if (!value) return '-'

  const date = new Date(value)

  return Number.isNaN(date.getTime())
    ? value
    : date.toLocaleString()
}

onMounted(loadProviders)
</script>

<template>
  <div class="providers-page">
    <div class="page-header">
      <div>
        <h2>模型供应商</h2>
        <p>管理当前企业的 LLM 服务供应商和 API 配置</p>
      </div>

      <div class="header-actions">
        <el-button @click="goModels">
          模型管理
        </el-button>

        <el-button :loading="loading" @click="loadProviders">
          <el-icon><Refresh /></el-icon>
          刷新
        </el-button>

        <el-button
          v-if="userStore.hasPermission('model:provider:create')"
          type="primary"
          @click="openCreateDialog"
        >
          <el-icon><Plus /></el-icon>
          新增供应商
        </el-button>
      </div>
    </div>

    <el-card shadow="never">
      <div class="toolbar">
        <el-input
          v-model="keyword"
          placeholder="搜索供应商名称、类型或 API 地址"
          clearable
          class="search-input"
        >
          <template #prefix>
            <el-icon><Search /></el-icon>
          </template>
        </el-input>
      </div>

      <el-table
        v-loading="loading"
        :data="filteredProviders"
        row-key="id"
        stripe
        style="width: 100%"
        empty-text="暂无供应商数据"
      >
        <el-table-column prop="id" label="ID" width="85" />

        <el-table-column
          prop="name"
          label="供应商名称"
          min-width="150"
        />

        <el-table-column label="供应商类型" min-width="160">
          <template #default="{ row }">
            {{ providerLabel(row.provider_code) }}
          </template>
        </el-table-column>

        <el-table-column
          prop="base_url"
          label="API 地址"
          min-width="260"
          show-overflow-tooltip
        />

        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="statusType(row.status)">
              {{ statusLabel(row.status) }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="创建时间" min-width="180">
          <template #default="{ row }">
            {{ formatDate(row.created_at) }}
          </template>
        </el-table-column>

        <el-table-column
          label="操作"
          fixed="right"
          width="230"
        >
          <template #default="{ row }">
            <el-button
              v-if="userStore.hasPermission('model:provider:update')"
              link
              type="primary"
              @click="openEditDialog(row)"
            >
              编辑
            </el-button>

            <el-button
              v-if="userStore.hasPermission('model:provider:update')"
              link
              :type="row.status === 1 ? 'warning' : 'success'"
              :loading="actionLoadingId === row.id"
              @click="handleToggleStatus(row)"
            >
              {{ row.status === 1 ? '禁用' : '启用' }}
            </el-button>

            <el-button
              v-if="userStore.hasPermission('model:provider:delete')"
              link
              type="danger"
              :loading="actionLoadingId === row.id"
              @click="handleDelete(row)"
            >
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog
      v-model="dialogVisible"
      :title="editingProvider ? '编辑供应商' : '新增供应商'"
      width="560px"
      destroy-on-close
    >
      <el-form label-width="110px">
        <el-form-item label="供应商名称" required>
          <el-input
            v-model="form.name"
            maxlength="100"
            placeholder="例如：DeepSeek 官方"
          />
        </el-form-item>

        <el-form-item label="供应商类型" required>
          <el-select
            v-model="form.provider_code"
            :disabled="!!editingProvider"
            style="width: 100%"
          >
            <el-option label="DeepSeek" value="deepseek" />
            <el-option label="OpenAI" value="openai" />
            <el-option
              label="OpenAI 兼容接口"
              value="compatible"
            />
          </el-select>
        </el-form-item>

        <el-form-item label="API 地址" required>
          <el-input
            v-model="form.base_url"
            maxlength="500"
            placeholder="例如：https://api.deepseek.com"
          />
        </el-form-item>

        <el-form-item label="API Key" :required="!editingProvider">
          <el-input
            v-model="form.api_key"
            type="password"
            show-password
            autocomplete="new-password"
            placeholder="请输入 API Key"
          />
          <div class="form-tip">
            {{ editingProvider
              ? '留空表示不修改原有 API Key。'
              : 'API Key 将由后端加密保存，不会明文返回。'
            }}
          </div>
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button @click="dialogVisible = false">
          取消
        </el-button>

        <el-button
          type="primary"
          :loading="saving"
          @click="handleSave"
        >
          保存
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.providers-page {
  padding: 4px;
}

.page-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 20px;
}

.page-header h2 {
  margin: 0 0 8px;
  font-size: 22px;
  font-weight: 600;
}

.page-header p {
  margin: 0;
  color: var(--el-text-color-secondary);
  font-size: 13px;
}

.header-actions {
  display: flex;
  gap: 10px;
}

.toolbar {
  display: flex;
  gap: 12px;
  margin-bottom: 18px;
}

.search-input {
  width: 340px;
}

.form-tip {
  margin-top: 5px;
  color: var(--el-text-color-secondary);
  font-size: 12px;
  line-height: 1.5;
}

@media (max-width: 768px) {
  .page-header {
    align-items: flex-start;
    flex-direction: column;
    gap: 14px;
  }

  .header-actions,
  .search-input {
    width: 100%;
  }
}
</style>

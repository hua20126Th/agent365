<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import { useUserStore } from '@/stores/user'
import {
  createMCPServerApi,
  getMCPServerListApi,
  connectMCPServerApi,
} from '@/api/mcp'
import {
  MCP_SERVER_STATUS,
  MCP_CONNECTION_STATUS,
} from '@/types/mcp'
import type {
  MCPServer,
  CreateMCPServerRequest,
} from '@/types/mcp'

import { useRouter } from 'vue-router'

const userStore = useUserStore()
const router = useRouter()

const loading = ref(false)
const creating = ref(false)
const connectingServerId = ref<number | null>(null)
const servers = ref<MCPServer[]>([])
const keyword = ref('')

const canCreate = computed(() =>
  userStore.hasPermission('mcp:server:create'),
)

const canReadTools = computed(() =>
  userStore.hasPermission('mcp:tool:read'),
)

const createDialogVisible = ref(false)
const createFormRef = ref<FormInstance>()

const createForm = reactive<CreateMCPServerRequest>({
  name: '',
  description: '',
  transport_type: 'streamable_http',
  endpoint: '',
  auth_type: 'none',
  credentials: '',
})

const validateCredentials = (
  _rule: unknown,
  value: string | undefined,
  callback: (error?: Error) => void,
) => {
  if (
    createForm.auth_type !== 'none' &&
    !value?.trim()
  ) {
    callback(new Error('请填写认证凭证'))
    return
  }

  callback()
}

const createRules: FormRules = {
  name: [
    { required: true, message: '请输入 Server 名称', trigger: 'blur' },
    { max: 100, message: '名称不能超过 100 个字符', trigger: 'blur' },
  ],
  description: [
    { max: 500, message: '描述不能超过 500 个字符', trigger: 'blur' },
  ],
  endpoint: [
    { required: true, message: '请输入 MCP Endpoint', trigger: 'blur' },
    { type: 'url', message: '请输入有效的 URL', trigger: 'blur' },
  ],
  auth_type: [
    { required: true, message: '请选择认证方式', trigger: 'change' },
  ],
  credentials: [
    { validator: validateCredentials, trigger: 'blur' },
  ],
}

const filteredServers = computed(() => {
  const value = keyword.value.trim().toLowerCase()

  if (!value) return servers.value

  return servers.value.filter((item) =>
    [
      item.name,
      item.description,
      item.endpoint,
      item.transport_type,
      item.auth_type,
    ].some((field) => field?.toLowerCase().includes(value)),
  )
})

async function loadServers() {
  loading.value = true

  try {
    const result = await getMCPServerListApi({
      offset: 0,
      limit: 100,
    })

    servers.value = result.items || []
  } catch (error) {
    ElMessage.error(
      error instanceof Error ? error.message : '获取 MCP Server 列表失败',
    )
  } finally {
    loading.value = false
  }
}

function openCreateDialog() {
  resetCreateForm()
  createDialogVisible.value = true
}

function resetCreateForm() {
  createForm.name = ''
  createForm.description = ''
  createForm.transport_type = 'streamable_http'
  createForm.endpoint = ''
  createForm.auth_type = 'none'
  createForm.credentials = ''

  createFormRef.value?.clearValidate()
}

function handleAuthTypeChange(value: string) {
  if (value === 'none') {
    createForm.credentials = ''
  }

  createFormRef.value?.clearValidate('credentials')
}

async function submitCreateServer() {
  if (!createFormRef.value) return

  try {
    await createFormRef.value.validate()
  } catch {
    return
  }

  creating.value = true

  try {
    const payload: CreateMCPServerRequest = {
      name: createForm.name.trim(),
      description: createForm.description?.trim() || '',
      transport_type: 'streamable_http',
      endpoint: createForm.endpoint.trim(),
      auth_type: createForm.auth_type,
    }

    if (createForm.auth_type !== 'none') {
      payload.credentials = createForm.credentials?.trim()
    }

    await createMCPServerApi(payload)

    ElMessage.success('MCP Server 创建成功')
    createDialogVisible.value = false

    await loadServers()
  } catch (error) {
    ElMessage.error(
      error instanceof Error ? error.message : '创建 MCP Server 失败',
    )
  } finally {
    creating.value = false
  }
}

async function handleConnectServer(server: MCPServer) {
  connectingServerId.value = server.id

  try {
    const result = await connectMCPServerApi(server.id)
    const sync = result.sync

    ElMessage({
      message: `连接成功！新增 ${sync.created} 个工具，更新 ${sync.updated} 个，未变化 ${sync.unchanged} 个，移除 ${sync.removed} 个`,
      type: 'success',
      duration: 6000,
    })

    await loadServers()
  } catch (error) {
    console.error('[MCP] Connect server failed:', error)

    ElMessage({
      message: error instanceof Error
        ? error.message
        : '连接 MCP Server 失败',
      type: 'error',
      duration: 5000,
    })

    await loadServers()
  } finally {
    connectingServerId.value = null
  }
}

function handleManageTools(server: MCPServer) {
  router.push({
    name: 'MCPTools',
    params: {
      serverId: server.id,
    },
  })
}

function serverStatusLabel(status: number) {
  return status === MCP_SERVER_STATUS.ENABLED ? '启用' : '禁用'
}

function serverStatusType(status: number) {
  return status === MCP_SERVER_STATUS.ENABLED ? 'success' : 'info'
}

function connectionStatusLabel(status: number) {
  const labels: Record<number, string> = {
    [MCP_CONNECTION_STATUS.UNTESTED]: '未连接',
    [MCP_CONNECTION_STATUS.CONNECTED]: '已连接',
    [MCP_CONNECTION_STATUS.ERROR]: '连接异常',
  }

  return labels[status] || '未知状态'
}

function connectionStatusType(status: number) {
  const types: Record<number, 'info' | 'success' | 'danger' | 'warning'> = {
    [MCP_CONNECTION_STATUS.UNTESTED]: 'info',
    [MCP_CONNECTION_STATUS.CONNECTED]: 'success',
    [MCP_CONNECTION_STATUS.ERROR]: 'danger',
  }

  return types[status] || 'warning'
}

function transportLabel(value: string) {
  const labels: Record<string, string> = {
    streamable_http: 'Streamable HTTP',
  }

  return labels[value] || value || '-'
}

function authTypeLabel(value: string) {
  const labels: Record<string, string> = {
    none: '无认证',
    bearer: 'Bearer Token',
    api_key: 'API Key',
  }

  return labels[value] || value || '-'
}

function formatDate(value?: string | null) {
  if (!value) return '-'

  const date = new Date(value)

  return Number.isNaN(date.getTime())
    ? value
    : date.toLocaleString()
}

onMounted(loadServers)
</script>

<template>
  <div class="mcp-servers-page">
    <div class="page-header">
      <div>
        <h2>MCP Server</h2>
        <p>管理企业 MCP 服务连接，发现和管理远端工具</p>
      </div>

      <div class="header-actions">
        <el-button
          v-if="canCreate"
          type="primary"
          @click="openCreateDialog"
        >
          <el-icon><Plus /></el-icon>
          新增 MCP Server
        </el-button>

        <el-button :loading="loading" @click="loadServers">
          <el-icon><Refresh /></el-icon>
          刷新
        </el-button>
      </div>
    </div>

    <el-card shadow="never">
      <div class="toolbar">
        <el-input
          v-model="keyword"
          placeholder="搜索 Server 名称、Endpoint 或认证方式"
          clearable
          class="search-input"
        >
          <template #prefix>
            <el-icon><Search /></el-icon>
          </template>
        </el-input>

        <div class="list-summary">
          当前显示 {{ filteredServers.length }} 个 Server
        </div>
      </div>

      <el-table
        v-loading="loading"
        :data="filteredServers"
        row-key="id"
        stripe
        style="width: 100%"
        empty-text="暂无 MCP Server 数据"
      >
        <el-table-column
          prop="id"
          label="ID"
          width="80"
        />

        <el-table-column
          prop="name"
          label="Server 名称"
          min-width="150"
          show-overflow-tooltip
        />

        <el-table-column
          prop="endpoint"
          label="Endpoint"
          min-width="260"
          show-overflow-tooltip
        />

        <el-table-column
          label="传输协议"
          min-width="145"
        >
          <template #default="{ row }">
            {{ transportLabel(row.transport_type) }}
          </template>
        </el-table-column>

        <el-table-column
          label="认证方式"
          width="130"
        >
          <template #default="{ row }">
            {{ authTypeLabel(row.auth_type) }}
          </template>
        </el-table-column>

        <el-table-column
          label="启用状态"
          width="100"
        >
          <template #default="{ row }">
            <el-tag :type="serverStatusType(row.status)">
              {{ serverStatusLabel(row.status) }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column
          label="连接状态"
          width="110"
        >
          <template #default="{ row }">
            <el-tag :type="connectionStatusType(row.connection_status)">
              {{ connectionStatusLabel(row.connection_status) }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column
          label="最近连接时间"
          min-width="180"
        >
          <template #default="{ row }">
            {{ formatDate(row.last_connected_at) }}
          </template>
        </el-table-column>

        <el-table-column
          label="连接错误"
          min-width="180"
          show-overflow-tooltip
        >
          <template #default="{ row }">
            <span
              v-if="row.last_error"
              class="error-text"
            >
              {{ row.last_error }}
            </span>
            <span v-else class="muted-text">-</span>
          </template>
        </el-table-column>

        <el-table-column
          label="创建时间"
          min-width="180"
        >
          <template #default="{ row }">
            {{ formatDate(row.created_at) }}
          </template>
        </el-table-column>

        <el-table-column
          label="操作"
          width="220"
          fixed="right"
        >
          <template #default="{ row }">
          <el-button
            v-if="canReadTools"
            type="success"
            link
            @click="handleManageTools(row)"
          >
            管理工具
          </el-button>
            <el-button
              type="primary"
              link
              :loading="connectingServerId === row.id"
              :disabled="connectingServerId !== null"
              @click="handleConnectServer(row)"
            >
              连接并同步
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 新增 MCP Server -->
    <el-dialog
      v-model="createDialogVisible"
      title="新增 MCP Server"
      width="560px"
      destroy-on-close
      :close-on-click-modal="false"
    >
      <el-form
        ref="createFormRef"
        :model="createForm"
        :rules="createRules"
        label-width="110px"
      >
        <el-form-item label="Server 名称" prop="name">
          <el-input
            v-model="createForm.name"
            maxlength="100"
            show-word-limit
            placeholder="例如：项目知识 MCP 服务"
          />
        </el-form-item>

        <el-form-item label="服务描述" prop="description">
          <el-input
            v-model="createForm.description"
            type="textarea"
            :rows="3"
            maxlength="500"
            show-word-limit
            placeholder="简单描述 MCP 服务的用途"
          />
        </el-form-item>

        <el-form-item label="传输协议">
          <el-input
            model-value="Streamable HTTP"
            disabled
          />
        </el-form-item>

        <el-form-item label="Endpoint" prop="endpoint">
          <el-input
            v-model="createForm.endpoint"
            placeholder="http://127.0.0.1:9000/mcp"
          />
          <div class="form-tip">
            填写 MCP 服务提供的 HTTP Endpoint。
          </div>
        </el-form-item>

        <el-form-item label="认证方式" prop="auth_type">
          <el-select
            v-model="createForm.auth_type"
            style="width: 100%"
            @change="handleAuthTypeChange"
          >
            <el-option label="无认证" value="none" />
            <el-option label="Bearer Token" value="bearer" />
            <el-option label="API Key" value="api_key" />
          </el-select>
        </el-form-item>

        <el-form-item
          v-if="createForm.auth_type !== 'none'"
          label="认证凭证"
          prop="credentials"
        >
          <el-input
            v-model="createForm.credentials"
            type="password"
            show-password
            autocomplete="new-password"
            placeholder="请输入认证凭证"
          />
          <div class="form-tip">
            凭证仅用于创建请求，后端负责加密保存，页面不会回显。
          </div>
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button
          :disabled="creating"
          @click="createDialogVisible = false"
        >
          取消
        </el-button>

        <el-button
          type="primary"
          :loading="creating"
          @click="submitCreateServer"
        >
          创建
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.mcp-servers-page {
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
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 18px;
}

.search-input {
  width: 340px;
}

.list-summary {
  color: var(--el-text-color-secondary);
  font-size: 13px;
  white-space: nowrap;
}

.error-text {
  color: var(--el-color-danger);
}

.muted-text {
  color: var(--el-text-color-secondary);
}

.form-tip {
  width: 100%;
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

  .toolbar {
    align-items: flex-start;
    flex-direction: column;
  }
}
</style>
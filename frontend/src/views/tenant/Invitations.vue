
<script setup lang="ts">
import type {
  InvitationListItem,
  RoleOption,
  CreateInvitationResponse,
  InvitationListParams,
} from '@/types/invitation'

import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  getInvitationListApi,
  createInvitationApi,
  cancelInvitationApi,
} from '@/api/invitation'
import { getRoleListApi } from '@/api/rbac'
import { useUserStore } from '@/stores/user'

const router = useRouter()

const userStore = useUserStore()
const loading = ref(false)
const dialogVisible = ref(false)
const tokenDialogVisible = ref(false)
const submitting = ref(false)

const list = ref<InvitationListItem[]>([])
const roles = ref<RoleOption[]>([])
const createdInvitation = ref<CreateInvitationResponse | null>(null)

const pagination = reactive({
  page: 1,
  page_size: 10,
  total: 0,
})

const searchForm = reactive({
  keyword: '',
  status: undefined as number | undefined,
})

const form = reactive({
  email: '',
  role_ids: [] as number[],
})

function statusText(status: number) {
  const map: Record<number, string> = {
    1: '待接受',
    2: '已接受',
    3: '已取消',
    4: '已过期',
  }
  return map[status] || '未知'
}

function statusType(status: number) {
  const map: Record<number, string> = {
    1: 'warning',
    2: 'success',
    3: 'info',
    4: 'danger',
  }
  return map[status] || 'info'
}

function formatTime(value?: string) {
  if (!value) return '-'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

async function loadList() {
  loading.value = true
  try {
   const params: InvitationListParams = {
      page: pagination.page,
      page_size: pagination.page_size,
    }

    if (searchForm.keyword.trim()) {
      params.keyword = searchForm.keyword.trim()
    }

    if (searchForm.status !== undefined) {
      params.status = searchForm.status
    }

    const data = await getInvitationListApi(params)
    list.value = data.list || []
    pagination.total = data.total || 0
  } catch (error) {
    console.error(error)
  } finally {
    loading.value = false
  }
}

async function loadRoles() {
  try {
    const data = await getRoleListApi()
    roles.value = (data || []).filter(role => role.status === 1)
  } catch (error) {
    console.error(error)
    ElMessage.error('获取角色列表失败，请检查角色读取权限')
  }
}

function handleSearch() {
  pagination.page = 1
  loadList()
}

function resetSearch() {
  searchForm.keyword = ''
  searchForm.status = undefined
  pagination.page = 1
  loadList()
}

function openCreateDialog() {
  form.email = ''
  form.role_ids = []
  dialogVisible.value = true
}

async function handleCreate() {
  const email = form.email.trim()

  if (!email) {
    ElMessage.warning('请输入邀请邮箱')
    return
  }

  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
    ElMessage.warning('请输入正确的邮箱地址')
    return
  }

  if (form.role_ids.length === 0) {
    ElMessage.warning('请至少选择一个角色')
    return
  }

  submitting.value = true
  try {
    const result = await createInvitationApi({
      email,
      role_ids: form.role_ids,
    })

    createdInvitation.value = result
    dialogVisible.value = false
    tokenDialogVisible.value = true

    ElMessage.success('邀请创建成功')
    await loadList()
  } catch (error) {
    console.error(error)
  } finally {
    submitting.value = false
  }
}

async function handleCancel(row: InvitationListItem) {
  if (row.status !== 1) {
    ElMessage.warning('只有待接受的邀请可以取消')
    return
  }

  try {
    await ElMessageBox.confirm(
      `确定取消发往 ${row.email} 的邀请吗？`,
      '取消邀请',
      {
        type: 'warning',
        confirmButtonText: '确定取消',
        cancelButtonText: '暂不取消',
      },
    )

    await cancelInvitationApi(row.id)
    ElMessage.success('邀请已取消')
    await loadList()
  } catch (error) {
    if (error !== 'cancel' && error !== 'close') {
      console.error(error)
    }
  }
}

async function copyToken() {
  const token = createdInvitation.value?.token
  if (!token) return

  try {
    await navigator.clipboard.writeText(token)
    ElMessage.success('Token 已复制')
  } catch {
    ElMessage.error('复制失败，请手动复制')
  }
}

function goDetail(id: number) {
  router.push({
    name: 'TenantInvitationDetail',
    params: { id },
  })
}

onMounted(() => {
  loadList()
  loadRoles()
})
</script>

<template>
  <div class="invitation-page">
    <div class="page-header">
      <div>
        <h2>邀请管理</h2>
        <p>管理当前租户的成员邀请</p>
      </div>

      <el-button
        v-if="userStore.hasPermission('invitation:create')"
        type="primary"
        @click="openCreateDialog"
      >
        创建邀请
      </el-button>
    </div>

    <el-card shadow="never">
      <div class="search-bar">
        <el-input
          v-model="searchForm.keyword"
          placeholder="搜索邀请邮箱"
          clearable
          style="width: 240px"
          @keyup.enter="handleSearch"
        />

        <el-select
          v-model="searchForm.status"
          placeholder="全部状态"
          clearable
          style="width: 150px"
        >
          <el-option label="待接受" :value="1" />
          <el-option label="已接受" :value="2" />
          <el-option label="已取消" :value="3" />
          <el-option label="已过期" :value="4" />
        </el-select>

        <el-button type="primary" @click="handleSearch">
          搜索
        </el-button>

        <el-button @click="resetSearch">
          重置
        </el-button>
      </div>

      <el-table
        v-loading="loading"
        :data="list"
        stripe
        style="width: 100%"
      >
        <el-table-column prop="id" label="邀请 ID" width="100" />

        <el-table-column
          prop="email"
          label="邀请邮箱"
          min-width="220"
        />

        <el-table-column label="邀请人 ID" width="110">
          <template #default="{ row }">
            {{ row.inviter_id }}
          </template>
        </el-table-column>

        <el-table-column label="状态" width="120">
          <template #default="{ row }">
            <el-tag :type="statusType(row.status)">
              {{ statusText(row.status) }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="创建时间" min-width="180">
          <template #default="{ row }">
            {{ formatTime(row.created_at) }}
          </template>
        </el-table-column>

        <el-table-column label="过期时间" min-width="180">
          <template #default="{ row }">
            {{ formatTime(row.expires_at) }}
          </template>
        </el-table-column>

        <el-table-column label="操作" width="180" fixed="right">
          <template #default="{ row }">
              <el-button
                v-if="userStore.hasPermission('invitation:read')"
                link
                type="primary"
                @click="goDetail(row.id)"
              >
                详情
              </el-button>

              <el-button
                v-if="
                  row.status === 1 &&
                  userStore.hasPermission('invitation:cancel')
                "
                link
                type="danger"
                @click="handleCancel(row)"
              >
                取消
              </el-button>
            </template>
        </el-table-column>

        <template #empty>
          <el-empty description="暂无邀请记录" />
        </template>
      </el-table>

      <div class="pagination">
        <el-pagination
          v-model:current-page="pagination.page"
          v-model:page-size="pagination.page_size"
          :total="pagination.total"
          :page-sizes="[10, 20, 50, 100]"
          layout="total, sizes, prev, pager, next, jumper"
          @change="loadList"
        />
      </div>
    </el-card>

    <el-dialog
      v-model="dialogVisible"
      title="创建成员邀请"
      width="520px"
      destroy-on-close
    >
      <el-form label-width="90px">
        <el-form-item label="邮箱">
          <el-input
            v-model="form.email"
            placeholder="请输入被邀请人的邮箱"
          />
        </el-form-item>

        <el-form-item label="分配角色">
          <el-select
            v-model="form.role_ids"
            multiple
            clearable
            filterable
            placeholder="请选择角色"
            style="width: 100%"
          >
            <el-option
              v-for="role in roles"
              :key="role.id"
              :label="`${role.name} (${role.code})`"
              :value="role.id"
            />
          </el-select>
        </el-form-item>

        <el-alert
          title="邀请有效期为 7 天，请将创建成功后返回的 Token 安全地发送给受邀用户。"
          type="info"
          :closable="false"
        />
      </el-form>

      <template #footer>
        <el-button @click="dialogVisible = false">
          取消
        </el-button>
        <el-button
          type="primary"
          :loading="submitting"
          @click="handleCreate"
        >
          创建邀请
        </el-button>
      </template>
    </el-dialog>

    <el-dialog
      v-model="tokenDialogVisible"
      title="邀请创建成功"
      width="560px"
    >
      <el-alert
        title="Token 仅在本次创建响应中返回，请立即复制并安全发送给受邀用户。"
        type="warning"
        :closable="false"
        show-icon
      />

      <div v-if="createdInvitation" class="token-content">
        <p>邀请邮箱：{{ createdInvitation.email }}</p>
        <p>邀请 ID：{{ createdInvitation.id }}</p>
        <p>过期时间：{{ formatTime(createdInvitation.expires_at) }}</p>

        <el-input
          :model-value="createdInvitation.token"
          type="textarea"
          :rows="3"
          readonly
        />

        <el-button
          type="primary"
          style="margin-top: 12px"
          @click="copyToken"
        >
          复制 Token
        </el-button>
      </div>

      <template #footer>
        <el-button @click="tokenDialogVisible = false">
          关闭
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.invitation-page {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.page-header h2 {
  margin: 0 0 8px;
  font-size: 22px;
}

.page-header p {
  margin: 0;
  color: #909399;
}

.search-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  margin-bottom: 20px;
}

.pagination {
  display: flex;
  justify-content: flex-end;
  margin-top: 20px;
}

.token-content {
  margin-top: 20px;
}

.token-content p {
  margin: 10px 0;
}
</style>

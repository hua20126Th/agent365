
<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  getMemberListApi,
  updateMemberStatusApi,
  removeMemberApi,
} from '@/api/user'
import type { MemberListItem } from '@/types/user'
import { useUserStore } from '@/stores/user'

const router = useRouter()

const userStore = useUserStore()
const loading = ref(false)
const actionLoadingId = ref<number | null>(null)
const members = ref<MemberListItem[]>([])
const keyword = ref('')

const pagination = reactive({
  page: 1,
  page_size: 10,
  total: 0,
  total_pages: 0,
})

function formatDate(value: string) {
  if (!value) return '-'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

function memberStatusLabel(status: number) {
  return status === 1 ? '启用' : status === 0 ? '禁用' : '未知'
}

function memberStatusType(status: number) {
  return status === 1 ? 'success' : status === 0 ? 'info' : 'warning'
}

function userStatusLabel(status: number) {
  return status === 1 ? '正常' : status === 0 ? '禁用' : `状态 ${status}`
}

async function loadMembers() {
  loading.value = true
  try {
    const result = await getMemberListApi({
      page: pagination.page,
      page_size: pagination.page_size,
      keyword: keyword.value.trim() || undefined,
    })

    members.value = result.list
    pagination.total = result.total
    pagination.total_pages = result.total_pages
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '获取成员列表失败')
  } finally {
    loading.value = false
  }
}

function handleSearch() {
  pagination.page = 1
  loadMembers()
}

function handlePageChange(page: number) {
  pagination.page = page
  loadMembers()
}

function handlePageSizeChange(size: number) {
  pagination.page_size = size
  pagination.page = 1
  loadMembers()
}

function openDetail(row: MemberListItem) {
  router.push({
    name: 'TenantUserDetail',
    params: { id: row.user_id },
  })
}

async function toggleStatus(row: MemberListItem) {
  const nextStatus = row.status === 1 ? 0 : 1
  const action = nextStatus === 1 ? '启用' : '禁用'

  try {
    await ElMessageBox.confirm(
      `确定要${action}成员 ${row.name || row.email} 吗？`,
      `${action}成员`,
      {
        type: 'warning',
        confirmButtonText: '确定',
        cancelButtonText: '取消',
      },
    )

    actionLoadingId.value = row.user_id
    await updateMemberStatusApi(row.user_id, { status: nextStatus })
    ElMessage.success(`${action}成功`)
    await loadMembers()
  } catch (error) {
    if (error !== 'cancel' && error !== 'close') {
      ElMessage.error(error instanceof Error ? error.message : `${action}失败`)
    }
  } finally {
    actionLoadingId.value = null
  }
}

async function handleRemove(row: MemberListItem) {
  try {
    await ElMessageBox.confirm(
      `确定从当前租户移除 ${row.name || row.email} 吗？此操作不会删除该用户的全局账号。`,
      '移除租户成员',
      {
        type: 'warning',
        confirmButtonText: '确认移除',
        cancelButtonText: '取消',
        confirmButtonClass: 'el-button--danger',
      },
    )

    actionLoadingId.value = row.user_id
    await removeMemberApi(row.user_id)
    ElMessage.success('成员已从当前租户移除')

    if (members.value.length === 1 && pagination.page > 1) {
      pagination.page -= 1
    }
    await loadMembers()
  } catch (error) {
    if (error !== 'cancel' && error !== 'close') {
      ElMessage.error(error instanceof Error ? error.message : '移除成员失败')
    }
  } finally {
    actionLoadingId.value = null
  }
}

onMounted(loadMembers)
</script>

<template>
  <div class="users-page">
    <div class="page-header">
      <div>
        <h2>成员管理</h2>
        <p>管理当前租户的成员、状态和角色信息</p>
      </div>
      <el-button :loading="loading" @click="loadMembers">
        <el-icon><Refresh /></el-icon>
        刷新
      </el-button>
    </div>

    <el-card shadow="never">
      <div class="toolbar">
        <el-input
          v-model="keyword"
          placeholder="搜索姓名或邮箱"
          clearable
          class="search-input"
          @keyup.enter="handleSearch"
          @clear="handleSearch"
        >
          <template #prefix>
            <el-icon><Search /></el-icon>
          </template>
        </el-input>
        <el-button type="primary" @click="handleSearch">搜索</el-button>
      </div>

      <el-table
        v-loading="loading"
        :data="members"
        row-key="member_id"
        stripe
        style="width: 100%"
        empty-text="暂无租户成员"
      >
        <el-table-column prop="user_id" label="用户 ID" width="95" />
        <el-table-column label="成员" min-width="190">
          <template #default="{ row }">
            <div class="member-cell">
              <el-avatar :size="34">{{ (row.name || row.email || 'U').slice(0, 1).toUpperCase() }}</el-avatar>
              <div>
                <div class="member-name">{{ row.name || '未设置姓名' }}</div>
                <div class="member-email">{{ row.email }}</div>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="租户角色" width="120">
          <template #default="{ row }">
            <el-tag :type="row.member_role === 'owner' ? 'warning' : 'info'">
              {{ row.member_role }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="成员状态" width="110">
          <template #default="{ row }">
            <el-tag :type="memberStatusType(row.status)">
              {{ memberStatusLabel(row.status) }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="账号状态" width="110">
          <template #default="{ row }">
            <el-tag :type="row.user_status === 1 ? 'success' : 'info'">
              {{ userStatusLabel(row.user_status) }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="加入时间" min-width="175">
          <template #default="{ row }">
            {{ formatDate(row.created_at) }}
          </template>
        </el-table-column>

        <el-table-column label="操作" fixed="right" width="220">
          <template #default="{ row }">

            <el-button
              v-if="userStore.hasPermission('user:read')"
              link
              type="primary"
              @click="openDetail(row)"
            >
              详情
            </el-button>

            <el-button
              v-if="userStore.hasPermission('user:update')"
              link
              :type="row.status === 1 ? 'warning' : 'success'"
              :loading="actionLoadingId === row.user_id"
              @click="toggleStatus(row)"
            >
              {{ row.status === 1 ? '禁用' : '启用' }}
            </el-button>

            <el-button
              v-if="userStore.hasPermission('user:remove')"
              link
              type="danger"
              :loading="actionLoadingId === row.user_id"
              @click="handleRemove(row)"
            >
              移除
            </el-button>

          </template>
        </el-table-column>
      </el-table>

      <div class="pagination">
        <el-pagination
          v-model:current-page="pagination.page"
          v-model:page-size="pagination.page_size"
          :total="pagination.total"
          :page-sizes="[10, 20, 50, 100]"
          layout="total, sizes, prev, pager, next, jumper"
          @current-change="handlePageChange"
          @size-change="handlePageSizeChange"
        />
      </div>
    </el-card>
  </div>
</template>

<style scoped>
.users-page {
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
.toolbar {
  display: flex;
  gap: 12px;
  margin-bottom: 18px;
}
.search-input {
  width: 300px;
}
.member-cell {
  display: flex;
  align-items: center;
  gap: 10px;
}
.member-name {
  font-weight: 500;
}
.member-email {
  margin-top: 4px;
  color: var(--el-text-color-secondary);
  font-size: 12px;
}
.pagination {
  display: flex;
  justify-content: flex-end;
  margin-top: 20px;
}
@media (max-width: 768px) {
  .toolbar {
    flex-wrap: wrap;
  }
  .search-input {
    width: 100%;
  }
  .pagination {
    justify-content: flex-start;
    overflow-x: auto;
  }
}
</style>

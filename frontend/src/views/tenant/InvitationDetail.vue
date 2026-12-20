
<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  getInvitationDetailApi,
  cancelInvitationApi,
} from '@/api/invitation'
import type { InvitationDetail } from '@/types/invitation'

const route = useRoute()
const router = useRouter()

const loading = ref(false)
const detail = ref<InvitationDetail | null>(null)

function statusText(status: number) {
  return ({
    1: '待接受',
    2: '已接受',
    3: '已取消',
    4: '已过期',
  } as Record<number, string>)[status] || '未知'
}

function statusType(status: number) {
  return ({
    1: 'warning',
    2: 'success',
    3: 'info',
    4: 'danger',
  } as Record<number, string>)[status] || 'info'
}

function formatTime(value?: string) {
  if (!value) return '-'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

async function loadDetail() {
  const id = Number(route.params.id)

  if (!Number.isSafeInteger(id) || id <= 0) {
    ElMessage.error('邀请 ID 无效')
    router.push({ name: 'TenantInvitations' })
    return
  }

  loading.value = true
  try {
    detail.value = await getInvitationDetailApi(id)
  } catch (error) {
    console.error(error)
  } finally {
    loading.value = false
  }
}

async function handleCancel() {
  if (!detail.value || detail.value.status !== 1) return

  try {
    await ElMessageBox.confirm(
      `确定取消发往 ${detail.value.email} 的邀请吗？`,
      '取消邀请',
      { type: 'warning' },
    )

    await cancelInvitationApi(detail.value.id)
    ElMessage.success('邀请已取消')
    await loadDetail()
  } catch (error) {
    if (error !== 'cancel' && error !== 'close') {
      console.error(error)
    }
  }
}

onMounted(loadDetail)
</script>

<template>
  <div v-loading="loading" class="detail-page">
    <div class="page-header">
      <div>
        <h2>邀请详情</h2>
        <p>查看邀请信息、角色和接受记录</p>
      </div>

      <div class="actions">
        <el-button @click="router.push({ name: 'TenantInvitations' })">
          返回列表
        </el-button>

        <el-button
          v-if="detail?.status === 1"
          type="danger"
          @click="handleCancel"
        >
          取消邀请
        </el-button>
      </div>
    </div>

    <template v-if="detail">
      <el-card shadow="never">
        <template #header>
          基本信息
        </template>

        <el-descriptions :column="2" border>
          <el-descriptions-item label="邀请 ID">
            {{ detail.id }}
          </el-descriptions-item>

          <el-descriptions-item label="邀请邮箱">
            {{ detail.email }}
          </el-descriptions-item>

          <el-descriptions-item label="邀请人 ID">
            {{ detail.inviter_id }}
          </el-descriptions-item>

          <el-descriptions-item label="邀请状态">
            <el-tag :type="statusType(detail.status)">
              {{ statusText(detail.status) }}
            </el-tag>
          </el-descriptions-item>

          <el-descriptions-item label="创建时间">
            {{ formatTime(detail.created_at) }}
          </el-descriptions-item>

          <el-descriptions-item label="过期时间">
            {{ formatTime(detail.expires_at) }}
          </el-descriptions-item>

          <el-descriptions-item label="接受用户 ID">
            {{ detail.accepted_user_id ?? '-' }}
          </el-descriptions-item>

          <el-descriptions-item label="接受时间">
            {{ formatTime(detail.accepted_at) }}
          </el-descriptions-item>
        </el-descriptions>
      </el-card>

      <el-card shadow="never">
        <template #header>
          分配角色
        </template>

        <el-table :data="detail.roles || []" stripe>
          <el-table-column prop="id" label="角色 ID" width="120" />
          <el-table-column prop="name" label="角色名称" />
          <el-table-column prop="code" label="角色编码" />
          <template #empty>
            <el-empty description="暂无角色信息" />
          </template>
        </el-table>
      </el-card>
    </template>
  </div>
</template>

<style scoped>
.detail-page {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.page-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.page-header h2 {
  margin: 0 0 8px;
  font-size: 22px;
}

.page-header p {
  margin: 0;
  color: #909399;
}

.actions {
  display: flex;
  gap: 10px;
}
</style>

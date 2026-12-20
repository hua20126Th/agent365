
<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { getMemberDetailApi } from '@/api/user'
import type { MemberDetail } from '@/types/user'

const route = useRoute()
const router = useRouter()

const loading = ref(false)
const detail = ref<MemberDetail | null>(null)

function formatDate(value: string) {
  if (!value) return '-'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

async function loadDetail() {
  const id = Number(route.params.id)
  if (!Number.isSafeInteger(id) || id <= 0) {
    ElMessage.error('成员 ID 无效')
    router.replace({ name: 'TenantUsers' })
    return
  }

  loading.value = true
  try {
    detail.value = await getMemberDetailApi(id)
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '获取成员详情失败')
  } finally {
    loading.value = false
  }
}

onMounted(loadDetail)
</script>

<template>
  <div class="detail-page" v-loading="loading">
    <div class="page-header">
      <div>
        <h2>成员详情</h2>
        <p>查看当前租户成员的账号信息和角色</p>
      </div>
      <el-button @click="router.push({ name: 'TenantUsers' })">
        返回成员列表
      </el-button>
    </div>

    <template v-if="detail">
      <el-card shadow="never" class="detail-card">
        <template #header>
          <span>基本信息</span>
        </template>

        <el-descriptions :column="2" border>
          <el-descriptions-item label="用户 ID">
            {{ detail.user_id }}
          </el-descriptions-item>
          <el-descriptions-item label="成员 ID">
            {{ detail.member_id }}
          </el-descriptions-item>
          <el-descriptions-item label="姓名">
            {{ detail.name || '-' }}
          </el-descriptions-item>
          <el-descriptions-item label="邮箱">
            {{ detail.email }}
          </el-descriptions-item>
          <el-descriptions-item label="租户角色">
            <el-tag :type="detail.member_role === 'owner' ? 'warning' : 'info'">
              {{ detail.member_role }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="成员状态">
            <el-tag :type="detail.status === 1 ? 'success' : 'info'">
              {{ detail.status === 1 ? '启用' : '禁用' }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="账号状态">
            <el-tag :type="detail.user_status === 1 ? 'success' : 'info'">
              {{ detail.user_status === 1 ? '正常' : '禁用' }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="加入时间">
            {{ formatDate(detail.created_at) }}
          </el-descriptions-item>
          <el-descriptions-item label="更新时间">
            {{ formatDate(detail.updated_at) }}
          </el-descriptions-item>
        </el-descriptions>
      </el-card>

      <el-card shadow="never" class="detail-card">
        <template #header>
          <span>RBAC 角色</span>
        </template>

        <el-table :data="detail.roles || []" empty-text="该成员暂未分配 RBAC 角色">
          <el-table-column prop="id" label="角色 ID" width="110" />
          <el-table-column prop="name" label="角色名称" />
          <el-table-column prop="code" label="角色编码" />
        </el-table>
      </el-card>
    </template>
  </div>
</template>

<style scoped>
.detail-page {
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
.detail-card {
  margin-bottom: 20px;
}
</style>

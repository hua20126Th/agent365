<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'

import { useUserStore } from '@/stores/user'
import { useTenantStore } from '@/stores/tenant'

const router = useRouter()
const userStore = useUserStore()
const tenantStore = useTenantStore()
const canInvokeModel = computed(() =>
  userStore.hasPermission('model:invoke'),
)

const collapsed = ref(false)

// 菜单权限判断
const canViewModel = computed(() =>
  userStore.hasPermission('model:read'),
)

const canViewKnowledge = computed(() =>
  userStore.hasPermission('knowledge:read'),
)

const canViewMCP = computed(() =>
  userStore.hasPermission('mcp:server:read'),
)

const canViewMCPExecutions = computed(() =>
    userStore.hasPermission('mcp:execution:read'),
)

const canViewAgents = computed(() =>
  userStore.hasPermission('agent:read'),
)

const canViewInvitations = computed(() =>
  userStore.hasPermission('invitation:read'),
)

const canViewUsers = computed(() =>
  userStore.hasPermission('user:read'),
)

const canViewRoles = computed(() =>
  userStore.hasPermission('role:read'),
)

// AI 平台菜单是否至少有一个可访问页面
const showAIPlatformMenu = computed(() =>
  canViewModel.value ||
  canViewKnowledge.value ||
  canViewAgents.value ||
  canViewMCP.value ||
  canViewMCPExecutions.value,
)

// 系统管理菜单是否至少有一个可访问页面
const showSystemMenu = computed(() =>
  canViewInvitations.value ||
  canViewUsers.value ||
  canViewRoles.value,
)

onMounted(async () => {
  try {
    await tenantStore.loadTenants()
  } catch (error) {
    console.error('获取租户列表失败:', error)
    ElMessage.error('获取租户列表失败')
  }
})

// 切换租户
async function handleTenantChange(tenantId: number) {
  if (!tenantId || tenantId === tenantStore.currentTenantId) {
    return
  }

  try {
    await tenantStore.switchTenant(tenantId)

    ElMessage.success('租户切换成功')

    // 重新加载当前页面，确保页面数据使用新租户上下文
    await router.replace({
      path: '/dashboard',
    })
  } catch (error) {
    console.error('切换租户失败:', error)

    ElMessage.error(
      error instanceof Error
        ? error.message
        : '租户切换失败',
    )
  }
}

function handleLogout() {
  userStore.logout()
  router.push('/login')
}
</script>

<template>
  <el-container class="admin-layout">
    <el-aside
      :width="collapsed ? '64px' : '220px'"
      class="sidebar"
    >
      <div class="logo">
        <el-icon :size="26"><Cpu /></el-icon>
        <span v-if="!collapsed">AGENT 365</span>
      </div>


        <el-menu
          router
          :collapse="collapsed"
          :default-active="$route.path"
          background-color="#172033"
          text-color="#cbd5e1"
          active-text-color="#ffffff"
        >
          <!-- 工作台：所有登录用户可见 -->
          <el-menu-item index="/dashboard">
            <el-icon><DataBoard /></el-icon>
            <template #title>工作台</template>
          </el-menu-item>

          <!-- AI 平台 -->
          <el-sub-menu
            v-if="showAIPlatformMenu"
            index="ai"
          >
            <template #title>
              <el-icon><Monitor /></el-icon>
              <span>AI 平台</span>
            </template>

            <el-menu-item
              v-if="canViewModel"
              index="/model-center"
            >
              模型中心
            </el-menu-item>

            <el-menu-item
              v-if="canInvokeModel"
              index="/model-center/playground"
            >
              对话工作台
            </el-menu-item>

            <el-menu-item
              v-if="canViewKnowledge"
              index="/knowledge"
            >
              知识库
            </el-menu-item>

            <el-menu-item
              v-if="canViewMCP"
              index="/mcp/servers"
            >
              MCP 工具中心
            </el-menu-item>
            <el-menu-item
                v-if="canViewMCPExecutions"
                index="/mcp/executions"
            >
                MCP 执行历史
            </el-menu-item>
            <el-menu-item
              v-if="canViewAgents"
              index="/agents"
            >
              Agent 管理
            </el-menu-item>
          </el-sub-menu>

          <!-- 系统管理 -->
          <el-sub-menu
            v-if="showSystemMenu"
            index="system"
          >
            <template #title>
              <el-icon><Setting /></el-icon>
              <span>系统管理</span>
            </template>

            <el-menu-item
              v-if="canViewInvitations"
              index="/tenant/invitations"
            >
              邀请管理
            </el-menu-item>

            <el-menu-item
              v-if="canViewUsers"
              index="/tenant/users"
            >
              成员管理
            </el-menu-item>

            <el-menu-item
              v-if="canViewRoles"
              index="/tenant/roles"
            >
              角色管理
            </el-menu-item>
          </el-sub-menu>
        </el-menu>

    </el-aside>

    <el-container>
      <el-header class="header">
        <div class="header-left">
          <el-button
            text
            @click="collapsed = !collapsed"
          >
            <el-icon :size="20"><Fold /></el-icon>
          </el-button>

          <span class="breadcrumb">
            {{ $route.meta.title || '工作台' }}
          </span>
        </div>

        <div class="header-right">
          <!-- 租户切换器 -->
          <el-select
            :model-value="tenantStore.currentTenantId"
            placeholder="选择工作空间"
            :loading="tenantStore.loading"
            :disabled="tenantStore.switching"
            style="width: 220px"
            @change="handleTenantChange"
          >
            <el-option
              v-for="tenant in tenantStore.tenants"
              :key="tenant.id"
              :label="tenant.name + ' (' + tenant.role + ')'"
              :value="tenant.id"
            />
          </el-select>

          <span class="user-name">
            {{ userStore.userInfo?.name || '管理员' }}
          </span>

          <el-dropdown>
            <el-avatar :size="32">
              {{ (userStore.userInfo?.name || 'A').slice(0, 1) }}
            </el-avatar>

            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item @click="handleLogout">
                  退出登录
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </el-header>

      <el-main class="main-content">
        <router-view :key="userStore.tenantInfo?.id" />
      </el-main>
    </el-container>
  </el-container>
</template>

<style scoped lang="scss">
.admin-layout {
  min-height: 100vh;
}

.sidebar {
  background: #172033;
  transition: width 0.2s;
  overflow-x: hidden;
}

.logo {
  height: 60px;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  color: white;
  font-size: 18px;
  font-weight: 700;
}

.el-menu {
  border-right: none;
}

.header {
  height: 60px;
  display: flex;
  justify-content: space-between;
  align-items: center;
  background: white;
  border-bottom: 1px solid #eee;
}

.header-left,
.header-right {
  display: flex;
  align-items: center;
  gap: 16px;
}

.breadcrumb {
  font-weight: 600;
}

.user-name {
  white-space: nowrap;
}

.main-content {
  background: #f5f7fa;
  min-height: calc(100vh - 60px);
}
</style>
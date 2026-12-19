
<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { useUserStore } from '../stores/user'

const router = useRouter()
const userStore = useUserStore()

const collapsed = ref(false)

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
        <el-menu-item index="/dashboard">
          <el-icon><DataBoard /></el-icon>
          <template #title>工作台</template>
        </el-menu-item>

        <el-sub-menu index="ai">
          <template #title>
            <el-icon><Monitor /></el-icon>
            <span>AI 平台</span>
          </template>

          <el-menu-item index="/model-center">
            模型中心
          </el-menu-item>

          <el-menu-item index="/knowledge">
            知识库
          </el-menu-item>

          <el-menu-item index="/agents">
            Agent 管理
          </el-menu-item>

          <el-menu-item index="/workflow">
            Workflow
          </el-menu-item>
        </el-sub-menu>

        <el-sub-menu index="system">
          <template #title>
            <el-icon><Setting /></el-icon>
            <span>系统管理</span>
          </template>

          <el-menu-item index="/tenant">
            租户管理
          </el-menu-item>

          <el-menu-item index="/system">
            系统设置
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
          <span>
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
        <router-view />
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

.main-content {
  background: #f5f7fa;
  min-height: calc(100vh - 60px);
}
</style>


<script setup lang="ts">
import { ref } from 'vue'

const statistics = ref([
  { title: '模型数量', value: '--', icon: 'Cpu' },
  { title: '知识库数量', value: '--', icon: 'Collection' },
  { title: 'Agent 数量', value: '--', icon: 'Connection' },
  { title: '工作流数量', value: '--', icon: 'Share' },
])
</script>

<template>
  <div class="dashboard">
    <div class="welcome">
      <h2>欢迎使用 Agent 365</h2>
      <p>企业级 AI Agent 管理与编排平台</p>
    </div>

    <el-row :gutter="20">
      <el-col
        v-for="item in statistics"
        :key="item.title"
        :xs="24"
        :sm="12"
        :lg="6"
      >
        <el-card shadow="hover" class="stat-card">
          <div class="stat-content">
            <div>
              <div class="stat-title">{{ item.title }}</div>
              <div class="stat-value">{{ item.value }}</div>
            </div>

            <el-icon :size="32" color="#409eff">
              <component :is="item.icon" />
            </el-icon>
          </div>
        </el-card>
      </el-col>
    </el-row>

    <el-card class="welcome-card">
      <template #header>
        <span>平台建设进度</span>
      </template>

      <el-empty
        description="欢迎进入 Agent 365，更多 AI 能力正在接入"
      />
    </el-card>
  </div>
</template>

<style scoped lang="scss">
.dashboard {
  .welcome {
    margin-bottom: 24px;

    h2 {
      margin: 0 0 8px;
      font-size: 22px;
    }

    p {
      margin: 0;
      color: #909399;
    }
  }

  .stat-card {
    margin-bottom: 20px;
  }

  .stat-content {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }

  .stat-title {
    color: #909399;
    font-size: 14px;
  }

  .stat-value {
    font-size: 28px;
    font-weight: 600;
    margin-top: 12px;
  }

  .welcome-card {
    margin-top: 8px;
  }
}
</style>

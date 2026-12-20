
<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { acceptInvitationApi } from '@/api/invitation'

const route = useRoute()
const router = useRouter()

const token = ref('')
const submitting = ref(false)

onMounted(() => {
  const value = route.query.token
  if (typeof value === 'string') {
    token.value = value
  }
})

async function handleAccept() {
  const value = token.value.trim()

  if (!value) {
    ElMessage.warning('请输入邀请 Token')
    return
  }

  try {
    await ElMessageBox.confirm(
      '确认接受该邀请并加入对应租户吗？',
      '接受邀请',
      { type: 'info' },
    )

    submitting.value = true

    const result = await acceptInvitationApi({
      token: value,
    })

    ElMessage.success(`已成功加入企业，用户 ID：${result.user_id}`)

    router.push('/dashboard')
  } catch (error) {
    if (error !== 'cancel' && error !== 'close') {
      console.error(error)
    }
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="accept-page">
    <el-card class="accept-card" shadow="never">
      <h2>接受企业邀请</h2>
      <p>输入邀请 Token，加入对应企业。</p>

      <el-form label-position="top">
        <el-form-item label="邀请 Token">
          <el-input
            v-model="token"
            type="textarea"
            :rows="4"
            placeholder="请粘贴邀请 Token"
          />
        </el-form-item>

        <el-button
          type="primary"
          :loading="submitting"
          style="width: 100%"
          @click="handleAccept"
        >
          接受邀请
        </el-button>
      </el-form>
    </el-card>
  </div>
</template>

<style scoped>
.accept-page {
  min-height: 60vh;
  display: flex;
  justify-content: center;
  align-items: center;
}

.accept-card {
  width: 480px;
  max-width: 100%;
}

.accept-card h2 {
  margin: 0 0 10px;
}

.accept-card p {
  color: #909399;
  margin-bottom: 24px;
}
</style>

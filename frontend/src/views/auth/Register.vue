<template>
  <div class="register-page">
    <div class="register-card">
      <div class="register-header">
        <h1>创建 Agent 365 账号</h1>
        <p>注册后将自动创建企业租户</p>
      </div>

      <el-form
        ref="formRef"
        :model="form"
        :rules="rules"
        label-position="top"
      >
        <el-form-item label="姓名" prop="name">
          <el-input
            v-model="form.name"
            placeholder="请输入姓名"
          />
        </el-form-item>

        <el-form-item label="邮箱" prop="email">
          <el-input
            v-model="form.email"
            placeholder="请输入邮箱"
          />
        </el-form-item>

        <el-form-item label="企业名称" prop="tenant_name">
          <el-input
            v-model="form.tenant_name"
            placeholder="请输入企业或团队名称"
          />
        </el-form-item>

        <el-form-item label="密码" prop="password">
          <el-input
            v-model="form.password"
            type="password"
            show-password
            placeholder="至少10位，最多72位"
          />
        </el-form-item>

        <el-form-item label="确认密码" prop="confirmPassword">
          <el-input
            v-model="form.confirmPassword"
            type="password"
            show-password
            placeholder="请再次输入密码"
          />
        </el-form-item>

        <el-button
          type="primary"
          class="register-button"
          :loading="loading"
          @click="handleRegister"
        >
          注册并创建企业
        </el-button>
      </el-form>

      <div class="register-footer">
        已有账号？
        <router-link to="/login">
          返回登录
        </router-link>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import type {
  FormInstance,
  FormRules,
} from 'element-plus'

import { useUserStore } from '@/stores/user'

const router = useRouter()
const userStore = useUserStore()

const formRef = ref<FormInstance>()
const loading = ref(false)

const form = reactive({
  name: '',
  email: '',
  tenant_name: '',
  password: '',
  confirmPassword: '',
})

const validateConfirmPassword = (
  _rule: unknown,
  value: string,
  callback: (error?: Error) => void,
) => {
  if (value !== form.password) {
    callback(new Error('两次输入的密码不一致'))
    return
  }

  callback()
}

const rules: FormRules = {
  name: [
    {
      required: true,
      message: '请输入姓名',
      trigger: 'blur',
    },
    {
      min: 1,
      max: 100,
      message: '姓名长度不能超过100个字符',
      trigger: 'blur',
    },
  ],

  email: [
    {
      required: true,
      message: '请输入邮箱',
      trigger: 'blur',
    },
    {
      type: 'email',
      message: '邮箱格式不正确',
      trigger: 'blur',
    },
  ],

  tenant_name: [
    {
      required: true,
      message: '请输入企业名称',
      trigger: 'blur',
    },
    {
      min: 2,
      max: 150,
      message: '企业名称长度为2到150个字符',
      trigger: 'blur',
    },
  ],

  password: [
    {
      required: true,
      message: '请输入密码',
      trigger: 'blur',
    },
    {
      min: 10,
      max: 72,
      message: '密码长度必须为10到72个字符',
      trigger: 'blur',
    },
  ],

  confirmPassword: [
    {
      required: true,
      message: '请再次输入密码',
      trigger: 'blur',
    },
    {
      validator: validateConfirmPassword,
      trigger: 'blur',
    },
  ],
}

async function handleRegister() {
  if (!formRef.value) return

  const valid = await formRef.value.validate().catch(() => false)

  if (!valid) return

  loading.value = true

  try {
    await userStore.register({
      name: form.name.trim(),
      email: form.email.trim(),
      tenant_name: form.tenant_name.trim(),
      password: form.password,
    })

    ElMessage.success('注册成功，已自动登录')

    await router.replace('/dashboard')
  } catch (error) {
    ElMessage.error(
      error instanceof Error
        ? error.message
        : '注册失败',
    )
  } finally {
    loading.value = false
  }
}
</script>

<style scoped lang="scss">
.register-page {
  min-height: 100vh;
  display: flex;
  justify-content: center;
  align-items: center;
  padding: 30px 16px;
  background: #f4f6fa;
}

.register-card {
  width: 440px;
  padding: 36px;
  background: #fff;
  border-radius: 12px;
  box-shadow: 0 8px 30px rgba(0, 0, 0, 0.06);
}

.register-header {
  text-align: center;
  margin-bottom: 26px;

  h1 {
    font-size: 24px;
    color: #303133;
    margin-bottom: 10px;
  }

  p {
    color: #909399;
    font-size: 14px;
  }
}

.register-button {
  width: 100%;
  margin-top: 10px;
}

.register-footer {
  margin-top: 22px;
  text-align: center;
  font-size: 14px;
  color: #909399;

  a {
    color: #409eff;
    text-decoration: none;
  }
}
</style>
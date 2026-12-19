import { ref, computed } from 'vue'
import { defineStore } from 'pinia'

import {
    loginApi,
    registerApi,
    getMeApi,
    getCurrentTenantApi,
} from '@/api/auth'

import type {
    LoginRequest,
    RegisterRequest,
    AuthUser,
    AuthTenant,
    AuthSessionResponse,
} from '@/types/auth'

export const useUserStore = defineStore('user', () => {
    const token = ref(
        localStorage.getItem('access_token') || '',
    )

    const userInfo = ref<AuthUser | null>(null)

    const tenantInfo = ref<AuthTenant | null>(null)

    const initialized = ref(false)

    const isAuthenticated = computed(() => {
        return Boolean(token.value)
    })

    function saveSession(data: AuthSessionResponse) {
        token.value = data.access_token

        userInfo.value = {
            id: data.user.id,
            email: data.user.email,
            name: data.user.name,
            tenant_id: data.tenant.id,
            role: data.tenant.role,
        }

        tenantInfo.value = data.tenant

        localStorage.setItem(
            'access_token',
            data.access_token,
        )

        initialized.value = true
    }

    function clearSession() {
        token.value = ''
        userInfo.value = null
        tenantInfo.value = null

        localStorage.removeItem('access_token')
    }

    async function login(data: LoginRequest) {
        const result = await loginApi(data)

        saveSession(result)

        return result
    }

    async function register(data: RegisterRequest) {
        const result = await registerApi(data)

        saveSession(result)

        return result
    }

    // 页面刷新后恢复用户信息
    async function initialize() {
        if (initialized.value) {
            return
        }

        if (!token.value) {
            initialized.value = true
            return
        }

        try {
            const [user, tenant] = await Promise.all([
                getMeApi(),
                getCurrentTenantApi(),
            ])

            userInfo.value = user
            tenantInfo.value = tenant
        } catch {
            clearSession()
        } finally {
            initialized.value = true
        }
    }

    function logout() {
        clearSession()
        initialized.value = true
    }

    // 处理其他 API 请求返回的 401
    if (typeof window !== 'undefined') {
        window.addEventListener(
            'agent365:unauthorized',
            logout,
        )
    }

    return {
        token,
        userInfo,
        tenantInfo,
        initialized,
        isAuthenticated,
        login,
        register,
        initialize,
        logout,
    }
})
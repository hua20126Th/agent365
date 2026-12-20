import { ref, computed } from 'vue'
import { defineStore } from 'pinia'

import {
    loginApi,
    registerApi,
    getMeApi,
    getCurrentTenantApi,
} from '@/api/auth'

import { getMyPermissionsApi } from '@/api/rbac'

import type {
    LoginRequest,
    RegisterRequest,
    AuthUser,
    AuthTenant,
    AuthSessionResponse,
} from '@/types/auth'

import type { SwitchTenantResponse } from '@/types/tenant'

export const useUserStore = defineStore('user', () => {
    const token = ref(
        localStorage.getItem('access_token') || '',
    )

    const userInfo = ref<AuthUser | null>(null)

    const tenantInfo = ref<AuthTenant | null>(null)

    // 当前租户下的权限编码
    const permissions = ref<string[]>([])

    const initialized = ref(false)

    const isAuthenticated = computed(() => {
        return Boolean(token.value)
    })

    // 判断是否拥有指定权限
    function hasPermission(permission: string): boolean {
        return permissions.value.includes(permission)
    }

    // 判断是否拥有指定权限中的任意一个
    function hasAnyPermission(codes: string[]): boolean {
        return codes.some((code) => hasPermission(code))
    }

    // 判断是否拥有全部指定权限
    function hasAllPermissions(codes: string[]): boolean {
        return codes.every((code) => hasPermission(code))
    }

    // 获取当前用户权限
    async function loadPermissions() {
        // 没有登录时，不加载权限
        if (!token.value) {
            permissions.value = []
            return
        }

        try {
            const result = await getMyPermissionsApi()

            permissions.value = Array.isArray(result.permissions)
                ? result.permissions
                : []
        } catch (error) {
            // 权限加载失败时默认拒绝，不授予任何权限
            permissions.value = []

            console.error('加载用户权限失败:', error)

            throw error
        }
    }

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
        permissions.value = []

        localStorage.setItem(
            'access_token',
            data.access_token,
        )

        initialized.value = false
    }

    function clearSession() {
        token.value = ''
        userInfo.value = null
        tenantInfo.value = null
        permissions.value = []

        localStorage.removeItem('access_token')
    }

    async function login(data: LoginRequest) {
        const result = await loginApi(data)

        saveSession(result)

        try {
            await loadPermissions()
        } catch {
            // 权限加载失败不影响登录，但所有受保护操作默认不可用
        } finally {
            initialized.value = true
        }

        return result
    }

    async function register(data: RegisterRequest) {
        const result = await registerApi(data)

        saveSession(result)

        try {
            await loadPermissions()
        } catch {
            // 权限加载失败时保持默认拒绝
        } finally {
            initialized.value = true
        }

        return result
    }

    // 页面刷新后恢复用户、租户和权限信息
    async function initialize() {
        if (initialized.value) {
            return
        }

        if (!token.value) {
            permissions.value = []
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

            try {
                await loadPermissions()
            } catch {
                // 权限接口异常时保留登录状态，但不授予权限
            }
        } catch {
            clearSession()
        } finally {
            initialized.value = true
        }
    }

    // 应用租户切换结果
    async function applyTenantSwitch(
        result: SwitchTenantResponse,
    ) {
        // 先保存新 Token
        token.value = result.access_token

        localStorage.setItem(
            'access_token',
            result.access_token,
        )

        // 清除旧租户权限，防止权限串用
        permissions.value = []

        // 更新租户信息
        tenantInfo.value = result.tenant

        if (userInfo.value) {
            userInfo.value = {
                ...userInfo.value,
                tenant_id: result.tenant.id,
                role: result.tenant.role,
            }
        }

        initialized.value = false

        try {
            const [user, tenant] = await Promise.all([
                getMeApi(),
                getCurrentTenantApi(),
            ])

            userInfo.value = user
            tenantInfo.value = tenant

            // 使用新租户 Token 重新获取权限
            await loadPermissions()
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
        permissions,
        initialized,
        isAuthenticated,

        hasPermission,
        hasAnyPermission,
        hasAllPermissions,
        loadPermissions,

        login,
        register,
        initialize,
        applyTenantSwitch,
        logout,
    }
})
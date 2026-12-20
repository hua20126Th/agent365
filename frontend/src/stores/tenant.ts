import { ref, computed } from 'vue'
import { defineStore } from 'pinia'

import {
    getTenantListApi,
    switchTenantApi,
} from '@/api/tenant'

import { useUserStore } from '@/stores/user'

import type { AuthTenant } from '@/types/auth'

export const useTenantStore = defineStore('tenant', () => {
    const userStore = useUserStore()

    const tenants = ref<AuthTenant[]>([])

    const total = ref(0)

    const loading = ref(false)

    const switching = ref(false)

    const currentTenantId = computed(() => {
        return userStore.tenantInfo?.id ?? null
    })

    // 获取租户列表
    async function loadTenants() {
        loading.value = true

        try {
            const result = await getTenantListApi()

            tenants.value = result.items || []
            total.value = result.total || 0

            return result
        } finally {
            loading.value = false
        }
    }

    // 切换租户
    async function switchTenant(tenantId: number) {
        if (!tenantId) {
            throw new Error('请选择租户')
        }

        if (tenantId === currentTenantId.value) {
            return
        }

        switching.value = true

        try {
            const result = await switchTenantApi({
                tenant_id: tenantId,
            })

            await userStore.applyTenantSwitch(result)

            // 切换后重新加载租户列表
            await loadTenants()

            return result
        } finally {
            switching.value = false
        }
    }

    return {
        tenants,
        total,
        loading,
        switching,
        currentTenantId,
        loadTenants,
        switchTenant,
    }
})
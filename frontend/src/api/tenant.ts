import request from './request'

import type {
    TenantListResponse,
    SwitchTenantRequest,
    SwitchTenantResponse,
} from '@/types/tenant'

// 获取当前用户加入的租户
export function getTenantListApi() {
    return request.get<TenantListResponse>('/tenants')
}

// 切换当前租户
export function switchTenantApi(data: SwitchTenantRequest) {
    return request.post<SwitchTenantResponse>(
        '/tenants/switch',
        data,
    )
}
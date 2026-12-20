import type { AuthTenant } from './auth'

export interface TenantListResponse {
    items: AuthTenant[]
    total: number
}

export interface SwitchTenantRequest {
    tenant_id: number
}

export interface SwitchTenantResponse {
    access_token: string
    expires_at: string
    token_type: string
    tenant: AuthTenant
}
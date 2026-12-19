export interface LoginRequest {
    email: string
    password: string
}

export interface RegisterRequest {
    email: string
    password: string
    name: string
    tenant_name: string
}

export interface AuthUser {
    id: number
    email: string
    name: string
    status?: number
    tenant_id?: number
    role?: string
}

export interface AuthTenant {
    id: number
    name: string
    slug: string
    role: string
}

export interface AuthSessionResponse {
    user: {
        id: number
        email: string
        name: string
    }
    tenant: AuthTenant
    access_token: string
    token_type: string
    expires_at: string
}

export interface MeResponse {
    id: number
    email: string
    name: string
    status: number
    tenant_id: number
    role: string
}

export interface CurrentTenantResponse {
    id: number
    name: string
    slug: string
    role: string
}
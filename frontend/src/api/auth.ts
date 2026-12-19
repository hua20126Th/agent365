import request from './request'

import type {
    LoginRequest,
    RegisterRequest,
    AuthSessionResponse,
    MeResponse,
    CurrentTenantResponse,
} from '@/types/auth'

// 用户登录
export function loginApi(data: LoginRequest) {
    return request.post<AuthSessionResponse>(
        '/auth/login',
        data,
    )
}

// 用户注册
export function registerApi(data: RegisterRequest) {
    return request.post<AuthSessionResponse>(
        '/auth/register',
        data,
    )
}

// 获取当前登录用户
export function getMeApi() {
    return request.get<MeResponse>('/auth/me')
}

// 获取当前租户
export function getCurrentTenantApi() {
    return request.get<CurrentTenantResponse>(
        '/tenants/current',
    )
}

import request from './request'
import type {
    Role,
    Permission,
    CreateRoleRequest,
    UpdateRoleRequest,
    AssignRolePermissionsRequest,
} from '@/types/rbac'

// 获取当前租户角色列表
export function getRoleListApi() {
    return request.get<Role[]>('/rbac/roles')
}

// 创建角色
export function createRoleApi(data: CreateRoleRequest) {
    return request.post<Role>('/rbac/roles', data)
}

// 修改角色
export function updateRoleApi(
    id: number,
    data: UpdateRoleRequest,
) {
    return request.put<void>(`/rbac/roles/${id}`, data)
}

// 删除角色
export function deleteRoleApi(id: number) {
    return request.delete<void>(`/rbac/roles/${id}`)
}

// 获取系统权限列表
export function getPermissionListApi() {
    return request.get<Permission[]>('/rbac/permissions')
}

// 给角色分配权限
export function assignRolePermissionsApi(
    id: number,
    data: AssignRolePermissionsRequest,
) {
    return request.put<void>(
        `/rbac/roles/${id}/permissions`,
        data,
    )
}

// 查询角色已有权限
// 注意：后端目前尚未实现此 GET 接口，暂不在页面中调用。
export function getRolePermissionsApi(id: number) {
    return request.get<{ permission_ids: number[] }>(
        `/rbac/roles/${id}/permissions`,
    )
}

// 当前登录用户在当前租户下拥有的权限
export function getMyPermissionsApi() {
    return request.get<{ permissions: string[] }>(
        '/rbac/me/permissions',
    )
}
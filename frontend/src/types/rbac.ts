
import type { RoleOption } from './invitation'

export interface Role extends RoleOption {
    created_at?: string
    updated_at?: string
}

export interface Permission {
    id: number
    name: string
    code: string
    resource: string
    action: string
    description: string
}

export interface CreateRoleRequest {
    name: string
    code: string
    description: string
}

export interface UpdateRoleRequest {
    name?: string
    description?: string
    status?: number
}

export interface AssignRolePermissionsRequest {
    permission_ids: number[]
}

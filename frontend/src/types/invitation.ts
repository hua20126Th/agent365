
export interface InvitationRole {
    id: number
    name: string
    code: string
}

export interface InvitationListItem {
    id: number
    email: string
    inviter_id: number
    status: number
    expires_at: string
    created_at: string
}

export interface InvitationDetail extends InvitationListItem {
    accepted_user_id?: number
    accepted_at?: string
    roles: InvitationRole[]
}

export interface InvitationPagination {
    page: number
    page_size: number
    total: number
    total_pages: number
    list: InvitationListItem[]
}

export interface InvitationListParams {
    page?: number
    page_size?: number
    keyword?: string
    status?: number
}

export interface CreateInvitationRequest {
    email: string
    role_ids: number[]
}

export interface CreateInvitationResponse {
    id: number
    email: string
    role_ids: number[]
    status: number
    expires_at: string
    token: string
}

export interface AcceptInvitationRequest {
    token: string
}

export interface AcceptInvitationResponse {
    user_id: number
}

export interface RoleOption {
    id: number
    tenant_id: number
    name: string
    code: string
    description: string
    status: number
}

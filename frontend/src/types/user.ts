export interface MemberListItem {
    user_id: number
    member_id: number
    email: string
    name: string
    user_status: number
    status: number
    member_role: string
    created_at: string
}

export interface RoleSummary {
    id: number
    name: string
    code: string
}

export interface MemberDetail extends MemberListItem {
    updated_at: string
    roles: RoleSummary[]
}

export interface MemberPagination {
    page: number
    page_size: number
    total: number
    total_pages: number
    list: MemberListItem[]
}

export interface MemberListParams {
    page?: number
    page_size?: number
    keyword?: string
}

export interface UpdateMemberStatusRequest {
    status: number
}

export interface UpdateMemberStatusResponse {
    user_id: number
    status: number
}

export interface RemoveMemberResponse {
    user_id: number
}
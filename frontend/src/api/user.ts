import request from './request'
import type {
MemberDetail,
MemberListParams,
MemberPagination,
UpdateMemberStatusRequest,
UpdateMemberStatusResponse,
RemoveMemberResponse,
} from '@/types/user'

// 获取当前租户成员列表
export function getMemberListApi(params: MemberListParams) {
return request.get<MemberPagination>('/tenant/users', { params })
}

// 获取成员详情
export function getMemberDetailApi(id: number) {
return request.get<MemberDetail>(`/tenant/users/${id}`)
}

// 修改成员状态
export function updateMemberStatusApi(
id: number,
data: UpdateMemberStatusRequest,
) {
return request.put<UpdateMemberStatusResponse>(
`/tenant/users/${id}/status`,
data,
)
}

// 移除租户成员
export function removeMemberApi(id: number) {
return request.delete<RemoveMemberResponse>(`/tenant/users/${id}`)
}
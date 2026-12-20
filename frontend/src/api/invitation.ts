
import request from './request'
import type {
    InvitationDetail,
    InvitationListParams,
    InvitationPagination,
    CreateInvitationRequest,
    CreateInvitationResponse,
    AcceptInvitationRequest,
    AcceptInvitationResponse,
} from '@/types/invitation'

export function getInvitationListApi(params: InvitationListParams) {
    return request.get<InvitationPagination>('/tenant/invitations', {
        params,
    })
}

export function getInvitationDetailApi(id: number) {
    return request.get<InvitationDetail>(`/tenant/invitations/${id}`)
}

export function createInvitationApi(data: CreateInvitationRequest) {
    return request.post<CreateInvitationResponse>(
        '/tenant/invitations',
        data,
    )
}

export function cancelInvitationApi(id: number) {
    return request.delete(`/tenant/invitations/${id}`)
}

export function acceptInvitationApi(data: AcceptInvitationRequest) {
    return request.post<AcceptInvitationResponse>(
        '/invitations/accept',
        data,
    )
}

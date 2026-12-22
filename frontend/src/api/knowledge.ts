import request from './request'

import type {
    KnowledgeBaseItem,
    KnowledgeBaseListResponse,
    KnowledgeBaseListParams,
    CreateKnowledgeBaseRequest,
    UpdateKnowledgeBaseRequest,
    UpdateKnowledgeBaseStatusRequest,
    KnowledgeDocument,
    DocumentListResponse,
    DocumentListParams,
    DocumentParseStatus,
    DocumentChunkListResponse,
    VectorizeRequest,
    VectorizeResult,
    DeleteDocumentResult,
} from '@/types/knowledge'

// ==================== 知识库 ====================

export function getKnowledgeBaseListApi(
    params: KnowledgeBaseListParams,
) {
    return request.get<KnowledgeBaseListResponse>(
        '/knowledge-bases',
        { params },
    )
}

export function getKnowledgeBaseApi(id: number) {
    return request.get<KnowledgeBaseItem>(
        `/knowledge-bases/${id}`,
    )
}

export function createKnowledgeBaseApi(
    data: CreateKnowledgeBaseRequest,
) {
    return request.post<KnowledgeBaseItem>(
        '/knowledge-bases',
        data,
    )
}

export function updateKnowledgeBaseApi(
    id: number,
    data: UpdateKnowledgeBaseRequest,
) {
    return request.put<void>(
        `/knowledge-bases/${id}`,
        data,
    )
}

export function updateKnowledgeBaseStatusApi(
    id: number,
    data: UpdateKnowledgeBaseStatusRequest,
) {
    return request.patch<void>(
        `/knowledge-bases/${id}/status`,
        data,
    )
}

export function deleteKnowledgeBaseApi(id: number) {
    return request.delete<void>(
        `/knowledge-bases/${id}`,
    )
}

// ==================== 文档管理 ====================

export function getDocumentListApi(
    knowledgeBaseId: number,
    params: DocumentListParams,
) {
    return request.get<DocumentListResponse>(
        `/knowledge-bases/${knowledgeBaseId}/documents`,
        { params },
    )
}

export function getDocumentApi(
    knowledgeBaseId: number,
    documentId: number,
) {
    return request.get<KnowledgeDocument>(
        `/knowledge-bases/${knowledgeBaseId}/documents/${documentId}`,
    )
}

export function uploadDocumentApi(
    knowledgeBaseId: number,
    file: File,
) {
    const formData = new FormData()
    formData.append('file', file)

    return request.post<KnowledgeDocument>(
        `/knowledge-bases/${knowledgeBaseId}/documents`,
        formData,
        {
            headers: {
                'Content-Type': undefined,
            },
            timeout: 120000,
        },
    )
}

export function deleteDocumentApi(
    knowledgeBaseId: number,
    documentId: number,
) {
    return request.delete<DeleteDocumentResult>(
        `/knowledge-bases/${knowledgeBaseId}/documents/${documentId}`,
    )
}

export function downloadDocumentApi(
    knowledgeBaseId: number,
    documentId: number,
) {
    return request.download(
        `/knowledge-bases/${knowledgeBaseId}/documents/${documentId}/download`,
    )
}

// ==================== 文档解析 ====================

export function parseDocumentApi(
    knowledgeBaseId: number,
    documentId: number,
) {
    return request.post<{
        document_id: number
        status: number
    }>(
        `/knowledge-bases/${knowledgeBaseId}/documents/${documentId}/parse`,
    )
}

export function reparseDocumentApi(
    knowledgeBaseId: number,
    documentId: number,
) {
    return request.post<{
        document_id: number
        status: number
    }>(
        `/knowledge-bases/${knowledgeBaseId}/documents/${documentId}/reparse`,
    )
}

export function getDocumentParseStatusApi(
    knowledgeBaseId: number,
    documentId: number,
) {
    return request.get<DocumentParseStatus>(
        `/knowledge-bases/${knowledgeBaseId}/documents/${documentId}/parse-status`,
    )
}

// ==================== Chunk ====================

export function getDocumentChunksApi(
    knowledgeBaseId: number,
    documentId: number,
    params: DocumentListParams,
) {
    return request.get<DocumentChunkListResponse>(
        `/knowledge-bases/${knowledgeBaseId}/documents/${documentId}/chunks`,
        { params },
    )
}

// ==================== 向量化 ====================

export function vectorizeDocumentApi(
    knowledgeBaseId: number,
    documentId: number,
    data: VectorizeRequest,
) {
    return request.post<VectorizeResult>(
        `/knowledge-bases/${knowledgeBaseId}/documents/${documentId}/vectorize`,
        data,
        {
            timeout: 180000,
        },
    )
}
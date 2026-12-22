export interface KnowledgeBaseItem {
    id: number
    tenant_id: number
    name: string
    description: string
    embedding_model: string
    embedding_model_id: number
    vector_collection: string
    chunk_size: number
    chunk_overlap: number
    status: number
    created_by: number
    created_at: string
    updated_at: string
}

export interface KnowledgeBaseListResponse {
    items: KnowledgeBaseItem[]
    total: number
    page: number
    page_size: number
}

export interface KnowledgeBaseListParams {
    page?: number
    page_size?: number
    keyword?: string
    status?: number
}

export interface CreateKnowledgeBaseRequest {
    name: string
    description: string
    embedding_model_id: number
    vector_collection?: string
    chunk_size: number
    chunk_overlap: number
}

export interface UpdateKnowledgeBaseRequest {
    name: string
    description: string
    chunk_size: number
    chunk_overlap: number
}

export interface UpdateKnowledgeBaseStatusRequest {
    status: 0 | 1
}

export interface KnowledgeDocument {
    id: number
    tenant_id: number
    knowledge_base_id: number
    filename: string
    file_type: string
    file_size: number
    file_url: string
    file_hash: string
    operation_status: number
    operation_lease_until: string | null
    status: number
    deletion_status: number
    error_message: string
    created_at: string
    updated_at: string
}

export interface DocumentListResponse {
    items: KnowledgeDocument[]
    total: number
    page: number
    page_size: number
}

export interface DocumentListParams {
    page?: number
    page_size?: number
}

export interface DocumentParseStatus {
    document_id: number
    status: number
    error_message: string
    updated_at: string
}

export interface DocumentChunk {
    id: number
    tenant_id: number
    knowledge_base_id: number
    document_id: number
    chunk_index: number
    content: string
    char_count: number
    token_count: number
    content_hash: string
    status: number
    created_at: string
    updated_at: string
}

export interface DocumentChunkListResponse {
    items: DocumentChunk[]
    total: number
    page: number
    page_size: number
}

export interface VectorizeRequest {
    batch_size: number
    retry_failed: boolean
}

export interface VectorizeResult {
    document_id: number
    total: number
    completed: number
    failed: number
    retried: number
}

export interface DeleteDocumentResult {
    id: number
    cleanup_task_id: number
    status: string
}
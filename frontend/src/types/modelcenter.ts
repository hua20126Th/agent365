import type { RAGSource } from '@/api/modelcenter'

export interface ProviderItem {
    id: number
    name: string
    provider_code: 'deepseek' | 'openai' | 'compatible'
    base_url: string
    status: number
    created_at: string
    updated_at: string
}

export interface CreateProviderRequest {
    name: string
    provider_code: 'deepseek' | 'openai' | 'compatible'
    base_url: string
    api_key: string
}

export interface UpdateProviderRequest {
    name?: string
    base_url?: string
    api_key?: string
    status?: 0 | 1
}

export type ModelType = 'chat' | 'embedding' | 'rerank'

export interface ModelItem {
    id: number
    tenant_id: number
    provider_id: number
    model_code: string
    model_name: string
    model_type: ModelType
    context_window: number
    max_output_tokens: number
    supports_stream: boolean
    // 后端 []byte 经 JSON 编码后是 Base64 字符串
    parameters: string | null
    is_default: boolean
    status: number
    created_at: string
    updated_at: string
}

export interface CreateModelRequest {
    provider_id: number
    model_code: string
    model_name: string
    model_type: ModelType
    context_window: number
    max_output_tokens: number
    supports_stream: boolean
    parameters?: Record<string, unknown>
    is_default: boolean
}

export interface UpdateModelRequest {
    provider_id?: number
    model_name?: string
    model_type?: ModelType
    context_window?: number
    max_output_tokens?: number
    supports_stream?: boolean
    parameters?: Record<string, unknown>
    is_default?: boolean
    status?: 0 | 1
}

export interface ChatSessionItem {
    id: number
    tenant_id: number
    user_id: number
    title: string
    model_id: number
    model_name: string
    total_prompt_tokens: number
    total_completion_tokens: number
    total_tokens: number
    message_count: number
    last_message_at: string | null
    created_at: string
    updated_at: string
}

export interface ChatMessageRecord {
    id: number
    tenant_id: number
    session_id: number
    sequence_no: number
    role: 'system' | 'user' | 'assistant'
    content: string
    model_id: number
    prompt_tokens: number
    completion_tokens: number
    total_tokens: number
    usage_source: string
    status: number
    sources?: RAGSource[]
    created_at: string
}

export interface ChatSessionDetail {
    session: ChatSessionItem
    messages: ChatMessageRecord[]
}

export interface CreateChatSessionRequest {
    model_id: number
    title?: string
}

export interface SessionChatRequest {
    content: string
    temperature?: number
    max_tokens?: number
}

export interface ChatUsage {
    prompt_tokens: number
    completion_tokens: number
    total_tokens: number
    usage_source: 'provider' | 'unavailable' | string
}
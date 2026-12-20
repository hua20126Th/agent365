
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
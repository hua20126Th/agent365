
import request from './request'
import type {
    ProviderItem,
    CreateProviderRequest,
    UpdateProviderRequest,
    ModelItem,
    ModelType,
    CreateModelRequest,
    UpdateModelRequest,
} from '@/types/modelcenter'

// 供应商列表
export function getProviderListApi() {
    return request.get<ProviderItem[]>('/model-center/providers')
}

// 新增供应商
export function createProviderApi(data: CreateProviderRequest) {
    return request.post<ProviderItem>('/model-center/providers', data)
}

// 修改供应商
export function updateProviderApi(
    id: number,
    data: UpdateProviderRequest,
) {
    return request.put<void>(`/model-center/providers/${id}`, data)
}

// 删除供应商
export function deleteProviderApi(id: number) {
    return request.delete<void>(`/model-center/providers/${id}`)
}

export function getModelListApi(modelType?: ModelType) {
    return request.get<ModelItem[]>('/model-center/models', {
        params: modelType ? { model_type: modelType } : {},
    })
}

export function createModelApi(data: CreateModelRequest) {
    return request.post<ModelItem>('/model-center/models', data)
}

export function updateModelApi(
    id: number,
    data: UpdateModelRequest,
) {
    return request.put<void>(`/model-center/models/${id}`, data)
}

export function deleteModelApi(id: number) {
    return request.delete<void>(`/model-center/models/${id}`)
}

export function getDefaultModelApi(modelType: ModelType) {
    return request.get<ModelItem>('/model-center/models/default', {
        params: { model_type: modelType },
    })
}

// ==================== 模型连接测试 ====================

export interface ChatModelTestResult {
    id: string
    model: string
    content: string
    prompt_tokens: number
    completion_tokens: number
    total_tokens: number
}

export interface EmbeddingModelTestResult {
    model: string
    dimension: number
    vectors: number[][]
    usage: number
}

// Chat 模型连接测试
export function testChatModelApi(id: number) {
    return request.post<ChatModelTestResult>(
        `/model-center/models/${id}/test`,
        {},
        { timeout: 120000 },
    )
}

// Embedding 模型连接测试
export function testEmbeddingModelApi(id: number) {
    return request.post<EmbeddingModelTestResult>(
        '/model-center/embeddings',
        {
            model_id: id,
            input: ['Agent 365 Embedding 模型连接测试'],
        },
        { timeout: 180000 },
    )
}

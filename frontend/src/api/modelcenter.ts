import request from './request'
import type {
    ProviderItem,
    CreateProviderRequest,
    UpdateProviderRequest,
    ModelItem,
    ModelType,
    CreateModelRequest,
    UpdateModelRequest,
    ChatSessionItem,
    ChatSessionDetail,
    CreateChatSessionRequest,
    SessionChatRequest,
    ChatUsage,
} from '@/types/modelcenter'

// ==================== Provider ====================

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

// ==================== Model ====================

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

// ==================== Chat 基础类型 ====================

export interface ChatMessage {
    role: 'system' | 'user' | 'assistant'
    content: string
}

export interface ChatRequest {
    model_id: number
    messages: ChatMessage[]
    temperature?: number
    max_tokens?: number
}

// ==================== Chat 会话管理 ====================

// 创建会话
export function createChatSessionApi(data: CreateChatSessionRequest) {
    return request.post<ChatSessionItem>(
        '/model-center/chat/sessions',
        data,
    )
}

// 获取当前用户的会话列表
export function getChatSessionListApi() {
    return request.get<ChatSessionItem[]>(
        '/model-center/chat/sessions',
    )
}

// 获取会话详情和历史消息
export function getChatSessionDetailApi(id: number) {
    return request.get<ChatSessionDetail>(
        `/model-center/chat/sessions/${id}`,
    )
}

// 删除会话
export function deleteChatSessionApi(id: number) {
    return request.delete<void>(
        `/model-center/chat/sessions/${id}`,
    )
}

// ==================== RAG Chat 类型 ====================

export interface RAGSource {
    chunk_id: number
    document_id: number
    chunk_index: number
    score: number
    content: string
}

export interface RAGSourcesPayload {
    knowledge_base_id: number
    total: number
    items: RAGSource[]
}

export interface RAGChatRequest {
    knowledge_base_id: number
    content: string
    top_k?: number
    score_threshold?: number | null
    temperature?: number
    max_tokens?: number
}

// ==================== SSE 流式请求 ====================

export interface StreamChatCallbacks {
    onContent: (content: string) => void
    onUsage?: (usage: ChatUsage) => void
    onDone?: (usageSource: string) => void
    onSources?: (sources: RAGSourcesPayload) => void
}

/**
 * 通用 SSE 事件解析器
 */
async function consumeSSE(
    response: Response,
    callbacks: StreamChatCallbacks,
): Promise<void> {
    if (!response.body) {
        throw new Error('浏览器不支持流式响应')
    }

    const reader = response.body.getReader()
    const decoder = new TextDecoder('utf-8')

    let buffer = ''

    function processEvent(block: string) {
        let event = 'message'
        const dataLines: string[] = []

        for (const line of block.split('\n')) {
            if (line.startsWith('event:')) {
                event = line.slice(6).trim()
            } else if (line.startsWith('data:')) {
                dataLines.push(line.slice(5).trim())
            }
        }

        if (dataLines.length === 0) return

        const raw = dataLines.join('\n')

        let payload: {
            content?: string
            message?: string
            prompt_tokens?: number
            completion_tokens?: number
            total_tokens?: number
            usage_source?: string
            knowledge_base_id?: number
            total?: number
            items?: RAGSource[]
        }

        try {
            payload = JSON.parse(raw)
        } catch {
            throw new Error('模型流式响应格式错误')
        }

        switch (event) {
            case 'sources':
                callbacks.onSources?.({
                    knowledge_base_id: payload.knowledge_base_id ?? 0,
                    total: payload.total ?? 0,
                    items: payload.items ?? [],
                })
                break
            case 'message':
                if (payload.content) {
                    callbacks.onContent(payload.content)
                }
                break

            case 'usage':
                callbacks.onUsage?.({
                    prompt_tokens: payload.prompt_tokens ?? 0,
                    completion_tokens: payload.completion_tokens ?? 0,
                    total_tokens: payload.total_tokens ?? 0,
                    usage_source: payload.usage_source ?? 'unavailable',
                })
                break

            case 'done':
                callbacks.onDone?.(
                    payload.usage_source ?? 'unavailable',
                )
                break

            case 'error':
                throw new Error(
                    payload.message || '模型调用失败',
                )
        }
    }

    try {
        while (true) {
            const { value, done } = await reader.read()

            if (done) break

            buffer += decoder.decode(value, { stream: true })
            buffer = buffer.replace(/\r\n/g, '\n')

            let boundary = buffer.indexOf('\n\n')

            while (boundary !== -1) {
                const block = buffer.slice(0, boundary)
                buffer = buffer.slice(boundary + 2)

                if (block.trim()) {
                    processEvent(block)
                }

                boundary = buffer.indexOf('\n\n')
            }
        }

        buffer += decoder.decode()
        buffer = buffer.replace(/\r\n/g, '\n')

        if (buffer.trim()) {
            processEvent(buffer)
        }
    } finally {
        reader.releaseLock()
    }
}

/**
 * 处理 HTTP 错误响应
 */
async function throwStreamError(response: Response): Promise<never> {
    let message = `请求失败：HTTP ${response.status}`

    try {
        const result = await response.json()
        message = result.message || message
    } catch {
        // 保留默认错误
    }

    throw new Error(message)
}

/**
 * 会话 SSE 流式请求
 *
 * POST /model-center/chat/sessions/:id/stream
 *
 * 请求只传本轮用户消息。
 * 历史消息由后端从 MySQL 加载。
 */
export async function streamSessionChatApi(
    sessionId: number,
    data: SessionChatRequest,
    callbacks: StreamChatCallbacks,
    signal?: AbortSignal,
): Promise<void> {
    const baseURL = import.meta.env.VITE_API_BASE_URL || '/api/v1'
    const token = localStorage.getItem('access_token')

    const response = await fetch(
        `${baseURL}/model-center/chat/sessions/${sessionId}/stream`,
        {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
                ...(token
                    ? { Authorization: `Bearer ${token}` }
                    : {}),
            },
            body: JSON.stringify(data),
            signal,
        },
    )

    if (!response.ok) {
        await throwStreamError(response)
    }

    await consumeSSE(response, callbacks)
}

/**
 * 旧版 Chat SSE 流式请求
 *
 * 暂时保留，避免影响其他已有调用。
 */
export async function streamChatApi(
    data: ChatRequest,
    onContent: (content: string) => void,
    signal?: AbortSignal,
): Promise<void> {
    const baseURL = import.meta.env.VITE_API_BASE_URL || '/api/v1'
    const token = localStorage.getItem('access_token')

    const response = await fetch(
        `${baseURL}/model-center/chat/stream`,
        {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
                ...(token
                    ? { Authorization: `Bearer ${token}` }
                    : {}),
            },
            body: JSON.stringify(data),
            signal,
        },
    )

    if (!response.ok) {
        await throwStreamError(response)
    }

    await consumeSSE(response, {
        onContent,
    })
}

/**
 * 重新生成当前会话最后一轮 AI 回复
 *
 * POST /model-center/chat/sessions/:id/regenerate
 *
 * 不传用户消息，由后端读取最后一条用户消息。
 */
export interface RegenerateChatRequest {
    temperature?: number
    max_tokens?: number
}

export async function regenerateSessionChatApi(
    sessionId: number,
    data: RegenerateChatRequest,
    callbacks: StreamChatCallbacks,
    signal?: AbortSignal,
): Promise<void> {
    const baseURL = import.meta.env.VITE_API_BASE_URL || '/api/v1'
    const token = localStorage.getItem('access_token')

    const response = await fetch(
        `${baseURL}/model-center/chat/sessions/${sessionId}/regenerate`,
        {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
                ...(token
                    ? { Authorization: `Bearer ${token}` }
                    : {}),
            },
            body: JSON.stringify(data),
            signal,
        },
    )

    if (!response.ok) {
        await throwStreamError(response)
    }

    await consumeSSE(response, callbacks)
}



/**
 * 编辑并重新发送当前会话最后一轮消息
 *
 * POST /model-center/chat/sessions/:id/edit-resend
 *
 * message_id：需要编辑的最后一条用户消息 ID
 * content：编辑后的用户消息内容
 *
 * 后端负责更新原用户消息、重新调用模型并更新 AI 回复及 Token 统计。
 */
export interface EditResendChatRequest {
    message_id: number
    content: string
    temperature?: number
    max_tokens?: number
}

export async function editResendSessionChatApi(
    sessionId: number,
    data: EditResendChatRequest,
    callbacks: StreamChatCallbacks,
    signal?: AbortSignal,
): Promise<void> {
    const baseURL = import.meta.env.VITE_API_BASE_URL || '/api/v1'
    const token = localStorage.getItem('access_token')

    const response = await fetch(
        `${baseURL}/model-center/chat/sessions/${sessionId}/edit-resend`,
        {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
                ...(token
                    ? { Authorization: `Bearer ${token}` }
                    : {}),
            },
            body: JSON.stringify(data),
            signal,
        },
    )

    if (!response.ok) {
        await throwStreamError(response)
    }

    await consumeSSE(response, callbacks)
}

// ==================== RAG Chat SSE ====================

export async function ragStreamSessionChatApi(
    sessionId: number,
    data: RAGChatRequest,
    callbacks: StreamChatCallbacks,
    signal?: AbortSignal,
): Promise<void> {
    const baseURL = import.meta.env.VITE_API_BASE_URL || '/api/v1'
    const token = localStorage.getItem('access_token')

    const response = await fetch(
        `${baseURL}/model-center/chat/sessions/${sessionId}/rag-stream`,
        {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
                ...(token
                    ? { Authorization: `Bearer ${token}` }
                    : {}),
            },
            body: JSON.stringify(data),
            signal,
        },
    )

    if (!response.ok) {
        await throwStreamError(response)
    }

    await consumeSSE(response, callbacks)
}
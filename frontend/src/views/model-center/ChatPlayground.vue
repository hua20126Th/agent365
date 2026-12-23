
<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
    Delete,
    Promotion,
    VideoPause,
    Plus,
    ChatDotRound,
    Refresh,
} from '@element-plus/icons-vue'

import MarkdownMessage from '@/components/MarkdownMessage.vue'
import { getKnowledgeBaseListApi } from '@/api/knowledge'

import {
    getModelListApi,
    createChatSessionApi,
    getChatSessionListApi,
    getChatSessionDetailApi,
    deleteChatSessionApi,
    streamSessionChatApi,
    ragStreamSessionChatApi,
    regenerateSessionChatApi,
    editResendSessionChatApi,
} from '@/api/modelcenter'

import type { StreamChatCallbacks,
RAGSource, } from '@/api/modelcenter'

import type {
    ChatSessionItem,
    ChatMessageRecord,
    ChatUsage,
    ModelItem,
} from '@/types/modelcenter'

import type { KnowledgeBaseItem } from '@/types/knowledge'

import { useUserStore } from '@/stores/user'

interface PlaygroundMessage {
    id: number
    role: 'system' | 'user' | 'assistant'
    content: string
    createdAt: string
    loading?: boolean
    error?: boolean
    sources?: RAGSource[]
}

const userStore = useUserStore()

const canInvoke = computed(() =>
    userStore.hasPermission('model:invoke'),
)

// ==================== 基础状态 ====================

const models = ref<ModelItem[]>([])
const selectedModelId = ref<number | undefined>()

// ==================== RAG 知识库状态 ====================

const knowledgeBases = ref<KnowledgeBaseItem[]>([])
const selectedKnowledgeBaseId = ref<number | undefined>()

// RAG 检索 Top K
const ragTopK = ref(5)

const loadingKnowledgeBases = ref(false)

const sessions = ref<ChatSessionItem[]>([])
const activeSessionId = ref<number | undefined>()

const messages = ref<PlaygroundMessage[]>([])
const inputText = ref('')

// 当前正在编辑的用户消息 ID
const editingMessageId = ref<number | null>(null)

const loadingModels = ref(false)
const loadingSessions = ref(false)
const loadingMessages = ref(false)
const creatingSession = ref(false)
const deletingSessionId = ref<number | undefined>()

const sending = ref(false)

const temperature = ref(0.7)
const maxTokens = ref(2048)

const latestUsage = ref<ChatUsage | null>(null)

const chatContainer = ref<HTMLElement>()
let controller: AbortController | null = null
let temporaryMessageId = 0

// ==================== 计算属性 ====================

const selectedModel = computed(() =>
    models.value.find(item => item.id === selectedModelId.value),
)

const activeSession = computed(() =>
    sessions.value.find(item => item.id === activeSessionId.value),
)

const sessionTotalTokens = computed(() =>
    activeSession.value?.total_tokens ?? 0,
)

const sessionPromptTokens = computed(() =>
    activeSession.value?.total_prompt_tokens ?? 0,
)

const sessionCompletionTokens = computed(() =>
    activeSession.value?.total_completion_tokens ?? 0,
)

// ==================== 模型管理 ====================

async function loadModels() {
    loadingModels.value = true

    try {
        const result = await getModelListApi('chat')

        models.value = result.filter(item => item.status === 1)

        const defaultModel = models.value.find(item => item.is_default)

        selectedModelId.value =
            defaultModel?.id || models.value[0]?.id
    } catch (error) {
        ElMessage.error(
            error instanceof Error ? error.message : '模型列表加载失败',
        )
    } finally {
        loadingModels.value = false
    }
}

// ==================== RAG 知识库管理 ====================

async function loadKnowledgeBases() {
    loadingKnowledgeBases.value = true

    try {
        const result = await getKnowledgeBaseListApi({
            page: 1,
            page_size: 100,
            status: 1,
        })

        knowledgeBases.value = (result.items || []).filter(
            item => item.status === 1,
        )
    } catch (error) {
        ElMessage.error(
            error instanceof Error
                ? error.message
                : '知识库列表加载失败',
        )
    } finally {
        loadingKnowledgeBases.value = false
    }
}

// ==================== 会话管理 ====================

async function loadSessions() {
    loadingSessions.value = true

    try {
        const result = await getChatSessionListApi()

        sessions.value = [...(result || [])].sort(
            (a, b) =>
                new Date(b.updated_at).getTime() -
                new Date(a.updated_at).getTime(),
        )
    } catch (error) {
        ElMessage.error(
            error instanceof Error ? error.message : '会话列表加载失败',
        )
    } finally {
        loadingSessions.value = false
    }
}

/**
 * 新建对话
 *
 * 此处只切换到新建状态，不立即创建数据库记录。
 * 用户第一次发送消息时才真正创建会话。
 */
function newChat() {
    if (sending.value) {
        ElMessage.warning('请先停止当前生成')
        return
    }

    editingMessageId.value = null
    inputText.value = ''

    activeSessionId.value = undefined
    messages.value = []
    latestUsage.value = null

    ElMessage.success('已创建新对话草稿')
}

/**
 * 创建数据库会话
 */
async function createSession(): Promise<ChatSessionItem | null> {
    if (!selectedModelId.value) {
        ElMessage.warning('请先选择一个可用的 Chat 模型')
        return null
    }

    creatingSession.value = true

    try {
        const session = await createChatSessionApi({
            model_id: selectedModelId.value,
            title: '新对话',
        })

        activeSessionId.value = session.id

        selectedModelId.value = session.model_id

        sessions.value.unshift(session)

        return session
    } catch (error) {
        ElMessage.error(
            error instanceof Error ? error.message : '创建会话失败',
        )
        return null
    } finally {
        creatingSession.value = false
    }
}

/**
 * 加载指定会话
 */
async function selectSession(session: ChatSessionItem) {
    if (sending.value) {
        ElMessage.warning('请先停止当前生成，再切换会话')
        return
    }

    if (activeSessionId.value === session.id) {
        return
    }

    loadingMessages.value = true

    try {
        const detail = await getChatSessionDetailApi(session.id)

        applySessionDetail(detail)

        await scrollToBottom()
    } catch (error) {
        ElMessage.error(
            error instanceof Error ? error.message : '会话详情加载失败',
        )
    } finally {
        loadingMessages.value = false
    }
}

/**
 * 将后端会话详情转换为页面消息
 */
function applySessionDetail(detail: {
    session: ChatSessionItem
    messages: ChatMessageRecord[]
}) {
    activeSessionId.value = detail.session.id
    selectedModelId.value = detail.session.model_id

    messages.value = (detail.messages || []).map(item => ({
        id: item.id,
        role: item.role,
        content: item.content,
        createdAt: item.created_at,
        sources: item.sources || [],
    }))

    latestUsage.value = null

    const index = sessions.value.findIndex(
        item => item.id === detail.session.id,
    )

    if (index >= 0) {
        sessions.value[index] = detail.session
    } else {
        sessions.value.unshift(detail.session)
    }
}

/**
 * 刷新当前会话详情
 */
async function refreshActiveSession() {
    if (!activeSessionId.value) return

    const detail = await getChatSessionDetailApi(
        activeSessionId.value,
    )

    applySessionDetail(detail)
}

/**
 * 删除会话
 */
async function removeSession(session: ChatSessionItem) {
    if (sending.value) {
        ElMessage.warning('请先停止当前生成')
        return
    }

    try {
        await ElMessageBox.confirm(
            `确定删除会话「${session.title || '新对话'}」吗？删除后无法恢复。`,
            '删除会话',
            {
                type: 'warning',
                confirmButtonText: '删除',
                cancelButtonText: '取消',
            },
        )

        deletingSessionId.value = session.id

        await deleteChatSessionApi(session.id)

        sessions.value = sessions.value.filter(
            item => item.id !== session.id,
        )

        if (activeSessionId.value === session.id) {
            activeSessionId.value = undefined
            messages.value = []
            latestUsage.value = null

            const nextSession = sessions.value[0]

            if (nextSession) {
                await selectSession(nextSession)
            }
        }

        ElMessage.success('会话已删除')
    } catch (error) {
        if (error !== 'cancel' && error !== 'close') {
            ElMessage.error(
                error instanceof Error ? error.message : '删除会话失败',
            )
        }
    } finally {
        deletingSessionId.value = undefined
    }
}

// ==================== 消息管理 ====================

async function scrollToBottom() {
    await nextTick()

    if (chatContainer.value) {
        chatContainer.value.scrollTop =
            chatContainer.value.scrollHeight
    }
}

function createMessage(
    role: 'user' | 'assistant',
    content: string,
): PlaygroundMessage {
    return {
        id: --temporaryMessageId,
        role,
        content,
        createdAt: new Date().toLocaleTimeString(),
    }
}


/**
 * 编辑最后一轮用户消息
 *
 * 只允许编辑最后一条用户消息，
 * 且该消息必须对应最后一条 AI 回复。
 */
function editMessage(
    message: PlaygroundMessage,
    index: number,
) {
    if (sending.value) {
        ElMessage.warning('请先停止当前生成')
        return
    }

    if (!activeSessionId.value) {
        ElMessage.warning('当前消息尚未保存到数据库')
        return
    }

    if (
        message.role !== 'user' ||
        index !== messages.value.length - 2
    ) {
        ElMessage.warning('只能编辑最后一轮用户消息')
        return
    }

    const assistantMessage = messages.value[index + 1]

    if (
        !assistantMessage ||
        assistantMessage.role !== 'assistant'
    ) {
        ElMessage.warning('找不到对应的 AI 回复')
        return
    }

    if (message.id <= 0) {
        ElMessage.warning('当前消息尚未保存到数据库')
        return
    }

    editingMessageId.value = message.id
    inputText.value = message.content

    ElMessage.info('已进入消息编辑模式')
}

/**
 * 取消编辑
 */
function cancelEdit() {
    editingMessageId.value = null
    inputText.value = ''
}

/**
 * 编辑并重新发送
 */
async function editResendMessage(content: string) {
    const messageId = editingMessageId.value
    const sessionId = activeSessionId.value

    if (!messageId || !sessionId) {
        ElMessage.warning('编辑状态已失效，请重新编辑')
        return
    }

    if (!canInvoke.value) {
        ElMessage.warning('当前账号没有模型调用权限')
        return
    }

    // 找到原用户消息
    const userMessage = messages.value.find(
        item => item.id === messageId,
    )

    if (!userMessage || userMessage.role !== 'user') {
        ElMessage.warning('找不到需要编辑的用户消息')
        cancelEdit()
        return
    }

    const userIndex = messages.value.findIndex(
        item => item.id === messageId,
    )

    // 只允许最后一轮消息
    if (userIndex !== messages.value.length - 2) {
        ElMessage.warning('只能编辑最后一轮用户消息')
        cancelEdit()
        return
    }

    const assistantMessage = messages.value[userIndex + 1]

    if (
        !assistantMessage ||
        assistantMessage.role !== 'assistant'
    ) {
        ElMessage.warning('找不到对应的 AI 回复')
        return
    }

    const oldUserContent = userMessage.content
    const oldAssistantContent = assistantMessage.content
    const oldUsage = latestUsage.value

    let editedUsage: ChatUsage | null = null

    sending.value = true
    latestUsage.value = null

    // 页面先展示编辑后的用户内容
    userMessage.content = content

    // 清空原 AI 回复，等待新内容
    assistantMessage.content = ''
    assistantMessage.loading = true
    assistantMessage.error = false

    editingMessageId.value = null
    inputText.value = ''

    await scrollToBottom()

    controller = new AbortController()

    const callbacks: StreamChatCallbacks = {
        onContent: (chunk) => {
            assistantMessage.content += chunk
            void scrollToBottom()
        },

        onUsage: (usage) => {
            editedUsage = usage
        },

        onDone: () => {
            assistantMessage.loading = false
        },
    }

    try {
        await editResendSessionChatApi(
            sessionId,
            {
                message_id: messageId,
                content,
                temperature: temperature.value,
                max_tokens: maxTokens.value,
            },
            callbacks,
            controller.signal,
        )

        assistantMessage.loading = false

        if (!assistantMessage.content.trim()) {
            assistantMessage.content = '模型没有返回文本内容'
        }

        // 从 MySQL 获取最终消息和 Token 数据
        await refreshActiveSession()
        await loadSessions()

        latestUsage.value = editedUsage

        ElMessage.success('消息已编辑，AI 回复已重新生成')

    } catch (error) {
        // 请求失败，先恢复页面原内容
        userMessage.content = oldUserContent
        assistantMessage.content = oldAssistantContent
        assistantMessage.loading = false
        assistantMessage.error = false

        latestUsage.value = oldUsage

        if (
            error instanceof DOMException &&
            error.name === 'AbortError'
        ) {
            ElMessage.info('编辑重发已停止')
        } else {
            ElMessage.error(
                error instanceof Error
                    ? error.message
                    : '编辑重发失败',
            )
        }

        // 再次从数据库同步，防止前后端状态不一致
        try {
            await refreshActiveSession()
            await loadSessions()
            latestUsage.value = oldUsage
        } catch {
            // 保留当前页面内容
        }

    } finally {
        assistantMessage.loading = false
        sending.value = false
        controller = null
        await scrollToBottom()
    }
}

/**
 * 发送消息
 */
async function sendMessage() {
    const content = inputText.value.trim()

    if (!content || sending.value) return

     // 编辑模式：调用编辑重发接口，不创建新消息
    if (editingMessageId.value !== null) {
        await editResendMessage(content)
        return
    }

    if (!canInvoke.value) {
        ElMessage.warning('当前账号没有模型调用权限')
        return
    }

    if (!selectedModelId.value) {
        ElMessage.warning('请先选择一个可用的 Chat 模型')
        return
    }

    sending.value = true
    latestUsage.value = null

    let sessionId = activeSessionId.value

    try {
        // 没有当前会话时，先创建数据库会话
        if (!sessionId) {
            const session = await createSession()

            if (!session) {
                return
            }

            sessionId = session.id
        }

        const userMessage = createMessage('user', content)
        const assistantMessage = createMessage('assistant', '')

        messages.value.push(userMessage, {
            ...assistantMessage,
            loading: true,
        })

        inputText.value = ''

        await scrollToBottom()

        controller = new AbortController()

        const callbacks: StreamChatCallbacks = {
            onContent: (chunk) => {
                const current = messages.value.find(
                    item => item.id === assistantMessage.id,
                )

                if (current) {
                    current.content += chunk
                    void scrollToBottom()
                }
            },

            onUsage: (usage) => {
                latestUsage.value = usage
            },

            onDone: () => {
                const current = messages.value.find(
                    item => item.id === assistantMessage.id,
                )

                if (current) {
                    current.loading = false

                    if (!current.content) {
                        current.content = '模型没有返回文本内容'
                    }
                }
            },
            onSources: (payload) => {
                const current = messages.value.find(
                    item => item.id === assistantMessage.id,
                )

                if (current) {
                    current.sources = payload.items || []
                }
            },
        }

        // 选择了知识库：走 RAG Chat
        if (selectedKnowledgeBaseId.value) {
            await ragStreamSessionChatApi(
                sessionId,
                {
                    knowledge_base_id: selectedKnowledgeBaseId.value,
                    content,
                    top_k: ragTopK.value,
                    temperature: temperature.value,
                    max_tokens: maxTokens.value,
                },
                callbacks,
                controller.signal,
            )
        } else {
            // 没有选择知识库：保持原普通 Chat 行为
            await streamSessionChatApi(
                sessionId,
                {
                    content,
                    temperature: temperature.value,
                    max_tokens: maxTokens.value,
                },
                callbacks,
                controller.signal,
            )
        }

        const current = messages.value.find(
            item => item.id === assistantMessage.id,
        )

        if (current) {
            current.loading = false

            if (!current.content) {
                current.content = '模型没有返回文本内容'
            }
        }

        // 暂存本轮 RAG 来源
        const ragSources = current?.sources

        // 重新从 MySQL 获取权威聊天记录
        await refreshActiveSession()

        // 恢复本轮 RAG 来源
        if (ragSources !== undefined) {
            const refreshedAssistant = [...messages.value]
                .reverse()
                .find(item => item.role === 'assistant')

            if (refreshedAssistant) {
                refreshedAssistant.sources = ragSources
            }
        }

        await loadSessions()

    } catch (error) {
        const current = messages.value.find(
            item => item.loading,
        )

        if (current) {
            current.loading = false

            if (
                error instanceof DOMException &&
                error.name === 'AbortError'
            ) {
                current.content ||= '生成已停止'
            } else {
                current.error = true
                current.content =
                    error instanceof Error
                        ? error.message
                        : '模型调用失败'
            }
        }

        if (
            !(error instanceof DOMException &&
            error.name === 'AbortError')
        ) {
            ElMessage.error(
                error instanceof Error ? error.message : '模型调用失败',
            )
        }

    } finally {
        sending.value = false
        controller = null
        await scrollToBottom()
    }
}


/**
 * 重新生成最后一条 AI 回复
 *
 * 使用后端独立 regenerate 接口：
 * 1. 不重复发送用户消息
 * 2. 不新增聊天消息
 * 3. 更新原 AI 回复
 * 4. 更新本轮及会话累计 Token
 */
async function regenerateMessage(
    message: PlaygroundMessage,
    index: number,
) {
    if (sending.value) return

    if (!canInvoke.value) {
        ElMessage.warning('当前账号没有模型调用权限')
        return
    }

    if (!activeSessionId.value) {
        ElMessage.warning('当前消息尚未保存到数据库')
        return
    }

    // 只允许重新生成最后一条 AI 回复。
    if (
        message.role !== 'assistant' ||
        index !== messages.value.length - 1
    ) {
        ElMessage.warning('只能重新生成最后一条 AI 回复')
        return
    }

    // 确认前一条消息是用户消息。
    const previousMessage = messages.value[index - 1]

    if (!previousMessage || previousMessage.role !== 'user') {
        ElMessage.warning('找不到对应的用户消息')
        return
    }

    const oldContent = message.content
    const oldUsage = latestUsage.value

    let regeneratedUsage: ChatUsage | null = null

    sending.value = true
    latestUsage.value = null

    message.content = ''
    message.loading = true
    message.error = false

    await scrollToBottom()

    controller = new AbortController()

    const callbacks: StreamChatCallbacks = {
        onContent: (chunk) => {
            message.content += chunk
            void scrollToBottom()
        },

        onUsage: (usage) => {
            regeneratedUsage = usage
        },

        onDone: () => {
            message.loading = false
        },
    }

    try {
        await regenerateSessionChatApi(
            activeSessionId.value,
            {
                temperature: temperature.value,
                max_tokens: maxTokens.value,
            },
            callbacks,
            controller.signal,
        )

        message.loading = false

        if (!message.content.trim()) {
            message.content = '模型没有返回文本内容'
        }

        // 重新从 MySQL 获取权威数据
        await refreshActiveSession()
        await loadSessions()

        // applySessionDetail 会重置 latestUsage，
        // 因此在刷新数据库数据后重新设置本轮用量。
        latestUsage.value = regeneratedUsage

        ElMessage.success('AI 回复已重新生成')

    } catch (error) {
        // 请求失败或用户主动停止时，恢复原 AI 回复。
        message.content = oldContent
        message.loading = false
        message.error = false

        latestUsage.value = oldUsage

        if (
            error instanceof DOMException &&
            error.name === 'AbortError'
        ) {
            ElMessage.info('重新生成已停止，原 AI 回复已保留')
        } else {
            ElMessage.error(
                error instanceof Error
                    ? error.message
                    : '重新生成失败，原 AI 回复已保留',
            )
        }

        // 重新读取数据库，避免页面与后端状态不一致。
        try {
            await refreshActiveSession()
            await loadSessions()
            latestUsage.value = oldUsage
        } catch {
            // 保留页面原有内容，等待用户手动刷新。
        }

    } finally {
        message.loading = false
        sending.value = false
        controller = null
        await scrollToBottom()
    }
}

/**
 * 停止生成
 */
function stopGeneration() {
    controller?.abort()
}

// ==================== 页面辅助 ====================

function handleEnter(event: KeyboardEvent) {
    if (event.shiftKey || event.isComposing) return

    event.preventDefault()
    void sendMessage()
}

function formatSessionTime(value?: string | null) {
    if (!value) return ''

    const date = new Date(value)

    if (Number.isNaN(date.getTime())) return ''

    return date.toLocaleString()
}

function formatUsageSource(source?: string) {
    if (source === 'provider') return '模型供应商返回'
    if (source === 'unavailable') return '供应商未提供用量数据'
    return source || '暂无数据'
}

onMounted(async () => {
    await loadModels()
    await loadSessions()
    await loadKnowledgeBases()
    // 默认加载最近一个会话
    if (sessions.value.length > 0) {
        await selectSession(sessions.value[0])
    }
})
</script>

<template>
    <div class="playground-page">
        <!-- 页面标题 -->
        <div class="page-header">
            <div>
                <h2>Chat Playground</h2>
                <p>企业级 AI 模型对话工作台 · MySQL 持久化会话</p>
            </div>

            <div class="header-actions">
                <el-button
                    :icon="Refresh"
                    :loading="loadingSessions"
                    @click="loadSessions"
                >
                    刷新会话
                </el-button>

                <el-button
                    type="primary"
                    :icon="Plus"
                    :disabled="sending"
                    @click="newChat"
                >
                    新建对话
                </el-button>
            </div>
        </div>

        <!-- 主体 -->
        <div class="playground-layout">
            <!-- 左侧会话列表 -->
            <el-card class="session-card" shadow="never">
                <div class="session-header">
                    <div>
                        <strong>历史会话</strong>
                        <span>{{ sessions.length }} 个</span>
                    </div>

                    <el-button
                        link
                        type="primary"
                        :icon="Plus"
                        :disabled="sending"
                        @click="newChat"
                    />
                </div>

                <div
                    v-loading="loadingSessions"
                    class="session-list"
                >
                    <div
                        v-if="sessions.length === 0"
                        class="session-empty"
                    >
                        <el-icon :size="30">
                            <ChatDotRound />
                        </el-icon>
                        <p>暂无历史会话</p>
                    </div>

                    <div
                        v-for="session in sessions"
                        :key="session.id"
                        class="session-item"
                        :class="{
                            active: activeSessionId === session.id,
                        }"
                        @click="selectSession(session)"
                    >
                        <div class="session-item-main">
                            <div class="session-title">
                                {{ session.title || '新对话' }}
                            </div>

                            <div class="session-model">
                                {{ session.model_name }}
                            </div>

                            <div class="session-time">
                                {{ formatSessionTime(
                                    session.last_message_at || session.updated_at
                                ) }}
                            </div>
                        </div>

                        <el-button
                            class="session-delete"
                            link
                            type="danger"
                            :icon="Delete"
                            :loading="deletingSessionId === session.id"
                            :disabled="sending"
                            @click.stop="removeSession(session)"
                        />
                    </div>
                </div>
            </el-card>

            <!-- 右侧聊天区域 -->
            <div class="chat-main">
                <!-- 模型设置 -->
                <el-card class="settings-card" shadow="never">
                    <div class="settings-row">
                        <div class="setting-item model-setting">
                            <span>对话模型</span>

                            <el-select
                                v-model="selectedModelId"
                                placeholder="选择 Chat 模型"
                                :loading="loadingModels"
                                :disabled="sending || !!activeSessionId"
                                style="width: 260px"
                            >
                                <el-option
                                    v-for="model in models"
                                    :key="model.id"
                                    :label="`${model.model_name} (${model.model_code})`"
                                    :value="model.id"
                                />
                            </el-select>
                        </div>

                        <div class="setting-item">
                            <span>Temperature</span>

                            <el-input-number
                                v-model="temperature"
                                :min="0"
                                :max="2"
                                :step="0.1"
                                :precision="1"
                                :disabled="sending"
                            />
                        </div>

                        <div class="setting-item">
                            <span>Max Tokens</span>

                            <el-input-number
                                v-model="maxTokens"
                                :min="1"
                                :max="selectedModel?.max_output_tokens || 8192"
                                :disabled="sending"
                            />
                        </div>
                    </div>

                    <div class="setting-item">
                        <span>RAG 知识库</span>

                        <el-select
                            v-model="selectedKnowledgeBaseId"
                            placeholder="普通聊天（不使用知识库）"
                            clearable
                            filterable
                            :loading="loadingKnowledgeBases"
                            :disabled="sending"
                            style="width: 260px"
                        >
                            <el-option
                                v-for="kb in knowledgeBases"
                                :key="kb.id"
                                :label="kb.name"
                                :value="kb.id"
                            />
                        </el-select>
                    </div>

                    <div
                        v-if="selectedKnowledgeBaseId"
                        class="setting-item"
                    >
                        <span>检索 Top K</span>

                        <el-input-number
                            v-model="ragTopK"
                            :min="1"
                            :max="20"
                            :step="1"
                            :disabled="sending"
                        />
                    </div>

                    <div class="model-info" v-if="selectedModel">
                        <el-tag type="success">已启用</el-tag>

                        <span>模型：{{ selectedModel.model_name }}</span>

                        <span>
                            上下文：
                            {{ selectedModel.context_window || '未设置' }}
                        </span>

                        <span>
                            支持流式：
                            {{ selectedModel.supports_stream ? '是' : '否' }}
                        </span>

                        <span v-if="activeSession">
                            会话 ID：{{ activeSession.id }}
                        </span>

                        <el-tag
                            v-if="activeSession"
                            type="info"
                            size="small"
                        >
                            数据库会话
                        </el-tag>
                    </div>
                </el-card>

                <!-- Token 统计 -->
                <div class="usage-panel">
                    <div class="usage-item">
                        <span>Prompt Tokens</span>
                        <strong>{{ sessionPromptTokens.toLocaleString() }}</strong>
                    </div>

                    <div class="usage-item">
                        <span>Completion Tokens</span>
                        <strong>{{ sessionCompletionTokens.toLocaleString() }}</strong>
                    </div>

                    <div class="usage-item">
                        <span>Total Tokens</span>
                        <strong>{{ sessionTotalTokens.toLocaleString() }}</strong>
                    </div>

                    <div
                        v-if="latestUsage"
                        class="usage-source"
                    >
                        本轮用量：{{ latestUsage.total_tokens.toLocaleString() }}
                        · {{ formatUsageSource(latestUsage.usage_source) }}
                    </div>
                </div>

                <!-- 聊天窗口 -->
                <el-card class="chat-card" shadow="never">
                    <div
                        ref="chatContainer"
                        v-loading="loadingMessages"
                        class="chat-container"
                    >
                        <div
                            v-if="messages.length === 0"
                            class="empty-state"
                        >
                            <el-icon :size="48">
                                <Promotion />
                            </el-icon>

                            <h3>Agent 365 模型对话工作台</h3>

                            <p>
                                选择一个 Chat 模型，开始你的第一次对话。
                            </p>

                            <p class="empty-tip">
                                对话内容将自动保存到 MySQL。
                            </p>
                        </div>

                        <div
                            v-for="(message, index) in messages"
                            :key="message.id"
                            class="message-row"
                            :class="message.role"
                        >
                            <div class="message-avatar">
                                {{ message.role === 'user' ? '我' : 'AI' }}
                            </div>

                            <div class="message-body">
                                <div class="message-meta">
                                    <strong>
                                        {{ message.role === 'user' ? '用户' : 'AI 助手' }}
                                    </strong>

                                    <span>{{ message.createdAt }}</span>
                                </div>

                                <div
                                    class="message-content"
                                    :class="{
                                        'message-error': message.error,
                                    }">
                                    <MarkdownMessage
                                        v-if="message.role === 'assistant' && !message.error"
                                        :content="message.content"
                                    />

                                    <pre v-else>{{ message.content }}</pre>

                                    <span
                                        v-if="message.loading"
                                        class="typing-indicator"
                                    >
                                        正在生成...
                                    </span>
                                    <div
                                        v-if="
                                            message.role === 'assistant' &&
                                            index === messages.length - 1 &&
                                            activeSessionId &&
                                            !message.loading &&
                                            !message.error &&
                                            !sending
                                        "
                                        class="message-actions"
                                    >
                                        <el-button
                                            link
                                            size="small"
                                            :icon="Refresh"
                                            @click="regenerateMessage(message, index)"
                                        >
                                            重新生成
                                        </el-button>
                                    </div>

                                    <!-- 编辑最后一条用户消息 -->
                                    <div
                                        v-if="
                                            message.role === 'user' &&
                                            index === messages.length - 2 &&
                                            activeSessionId &&
                                            !sending &&
                                            !message.loading
                                        "
                                        class="message-actions"
                                    >
                                        <el-button
                                            link
                                            size="small"
                                            :disabled="!canInvoke"
                                            @click="editMessage(message, index)"
                                        >
                                            编辑
                                        </el-button>
                                    </div>

                                    <!-- RAG 检索来源 -->
                                    <div
                                        v-if="
                                            message.role === 'assistant' &&
                                            message.sources !== undefined
                                        "
                                        class="rag-sources"
                                    >
                                        <div class="rag-sources-header">
                                            <strong>知识库检索来源</strong>
                                            <el-tag size="small" type="success">
                                                {{ message.sources.length }} 个片段
                                            </el-tag>
                                        </div>

                                        <el-empty
                                            v-if="message.sources.length === 0"
                                            description="本次检索没有返回相关片段"
                                            :image-size="50"
                                        />

                                        <div
                                            v-for="source in message.sources"
                                            :key="source.chunk_id"
                                            class="rag-source-item"
                                        >
                                            <div class="rag-source-meta">
                                                <span>文档 ID：{{ source.document_id }}</span>
                                                <span>Chunk：{{ source.chunk_index }}</span>
                                                <el-tag size="small" type="info">
                                                    相似度：{{ Number(source.score).toFixed(4) }}
                                                </el-tag>
                                            </div>

                                            <div class="rag-source-content">
                                                {{ source.content }}
                                            </div>
                                        </div>
                                    </div>
                                </div>
                            </div>
                        </div>
                    </div>

                    <!-- 输入区域 -->
                    <div class="composer">
                        <el-input
                            v-model="inputText"
                            type="textarea"
                            :rows="3"
                            :maxlength="10000"
                            resize="none"
                            :placeholder="
                                editingMessageId !== null
                                    ? '修改原消息内容，点击重新发送'
                                    : '输入消息，Enter 发送，Shift + Enter 换行'
                            "
                            :disabled="!canInvoke || creatingSession || sending"
                            @keydown.enter="handleEnter"
                        />

                        <div class="composer-footer">
                            <span>
                                <template v-if="editingMessageId !== null">
                                    正在编辑最后一轮消息，重新发送将覆盖原 AI 回复
                                </template>

                                <template v-else-if="!canInvoke">
                                    缺少 model:invoke 权限
                                </template>

                                <template v-else-if="activeSession">
                                    当前会话已绑定模型，历史消息由后端自动加载
                                </template>

                                <template v-else>
                                    发送第一条消息时自动创建数据库会话
                                </template>
                            </span>

                            <div class="composer-actions">
                                <el-button
                                    v-if="editingMessageId !== null && !sending"
                                    @click="cancelEdit"
                                >
                                    取消编辑
                                </el-button>

                                <el-button
                                    v-if="sending"
                                    type="danger"
                                    :icon="VideoPause"
                                    @click="stopGeneration"
                                >
                                    停止生成
                                </el-button>

                                <el-button
                                    v-else
                                    type="primary"
                                    :icon="Promotion"
                                    :disabled="
                                        !canInvoke ||
                                        !inputText.trim() ||
                                        !selectedModelId ||
                                        creatingSession
                                    "
                                    @click="sendMessage"
                                >
                                    {{ editingMessageId !== null ? '重新发送' : '发送消息' }}
                                </el-button>
                            </div>
                        </div>
                    </div>
                </el-card>
            </div>
        </div>
    </div>
</template>

<style scoped lang="scss">
.playground-page {
    display: flex;
    flex-direction: column;
    gap: 16px;
    min-height: calc(100vh - 100px);
}

.page-header {
    display: flex;
    justify-content: space-between;
    align-items: center;

    h2 {
        margin: 0 0 6px;
        font-size: 22px;
    }

    p {
        margin: 0;
        color: #909399;
        font-size: 13px;
    }
}

.header-actions {
    display: flex;
    gap: 10px;
}

.playground-layout {
    display: grid;
    grid-template-columns: 260px minmax(0, 1fr);
    gap: 16px;
    flex: 1;
    min-height: 600px;
}

.session-card {
    display: flex;
    flex-direction: column;
    min-height: 600px;
    border-radius: 8px;

    :deep(.el-card__body) {
        display: flex;
        flex-direction: column;
        flex: 1;
        min-height: 0;
        padding: 14px;
    }
}

.session-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding-bottom: 14px;
    border-bottom: 1px solid #ebeef5;

    > div {
        display: flex;
        align-items: center;
        gap: 8px;
    }

    strong {
        font-size: 14px;
    }

    span {
        color: #a8abb2;
        font-size: 12px;
    }
}

.session-list {
    flex: 1;
    min-height: 300px;
    overflow-y: auto;
    padding-top: 10px;
}

.session-empty {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    min-height: 240px;
    color: #c0c4cc;

    p {
        font-size: 13px;
    }
}

.session-item {
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 12px 8px;
    margin-bottom: 5px;
    border-radius: 6px;
    cursor: pointer;
    transition: background 0.2s;

    &:hover {
        background: #f5f7fa;

        .session-delete {
            opacity: 1;
        }
    }

    &.active {
        background: #ecf5ff;

        .session-title {
            color: #409eff;
        }
    }
}

.session-item-main {
    flex: 1;
    min-width: 0;
}

.session-title {
    overflow: hidden;
    color: #303133;
    font-size: 13px;
    font-weight: 600;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.session-model {
    overflow: hidden;
    margin-top: 5px;
    color: #909399;
    font-size: 11px;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.session-time {
    margin-top: 5px;
    color: #c0c4cc;
    font-size: 10px;
}

.session-delete {
    flex-shrink: 0;
    opacity: 0;
}

.chat-main {
    display: flex;
    flex-direction: column;
    gap: 12px;
    min-width: 0;
}

.settings-card {
    border-radius: 8px;
}

.settings-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 20px;
}

.setting-item {
    display: flex;
    align-items: center;
    gap: 10px;

    > span {
        color: #606266;
        font-size: 13px;
    }
}

.model-info {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 14px;
    margin-top: 14px;
    padding-top: 12px;
    border-top: 1px solid #ebeef5;
    color: #909399;
    font-size: 12px;
}

.usage-panel {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 24px;
    padding: 12px 16px;
    border: 1px solid #ebeef5;
    border-radius: 8px;
    background: #fff;
}

.usage-item {
    display: flex;
    flex-direction: column;
    gap: 5px;

    span {
        color: #909399;
        font-size: 11px;
    }

    strong {
        color: #303133;
        font-size: 16px;
        font-variant-numeric: tabular-nums;
    }
}

.usage-source {
    margin-left: auto;
    color: #909399;
    font-size: 11px;
}

.chat-card {
    display: flex;
    flex: 1;
    flex-direction: column;
    min-height: 450px;
    border-radius: 8px;

    :deep(.el-card__body) {
        display: flex;
        flex: 1;
        flex-direction: column;
        min-height: 0;
    }
}

.chat-container {
    flex: 1;
    min-height: 300px;
    max-height: calc(100vh - 470px);
    overflow-y: auto;
    padding: 16px 8px;
}

.empty-state {
    display: flex;
    min-height: 300px;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    color: #a8abb2;

    h3 {
        margin: 16px 0 8px;
        color: #606266;
    }

    p {
        margin: 0;
        font-size: 13px;
    }

    .empty-tip {
        margin-top: 8px;
        color: #c0c4cc;
        font-size: 12px;
    }
}

.message-row {
    display: flex;
    gap: 12px;
    margin-bottom: 24px;

    &.user {
        flex-direction: row-reverse;

        .message-body {
            align-items: flex-end;
        }

        .message-content {
            background: #ecf5ff;
        }
    }
}

.message-avatar {
    display: flex;
    width: 36px;
    height: 36px;
    flex-shrink: 0;
    align-items: center;
    justify-content: center;
    border-radius: 8px;
    background: #409eff;
    color: white;
    font-weight: 600;
}

.message-body {
    display: flex;
    max-width: 80%;
    flex-direction: column;
    gap: 7px;
}

.message-meta {
    display: flex;
    align-items: center;
    gap: 10px;
    font-size: 12px;

    strong {
        color: #606266;
    }

    span {
        color: #a8abb2;
    }
}

.message-content {
    overflow-wrap: anywhere;
    padding: 12px 16px;
    border-radius: 8px;
    background: #f5f7fa;
    line-height: 1.7;

    pre {
        margin: 0;
        white-space: pre-wrap;
        font-family: inherit;
        font-size: 14px;
    }
}

.message-actions {
    display: flex;
    align-items: center;
    margin-top: 8px;
    min-height: 24px;
}

.message-error {
    background: #fef0f0;
    color: #f56c6c;
}

.typing-indicator {
    display: inline-block;
    margin-top: 6px;
    color: #909399;
    font-size: 12px;
}

.composer {
    padding-top: 16px;
    border-top: 1px solid #ebeef5;
}

.composer-footer {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    margin-top: 12px;

    > span {
        color: #a8abb2;
        font-size: 12px;
    }
}

.composer-actions {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-shrink: 0;
}

@media (max-width: 900px) {
    .playground-layout {
        grid-template-columns: 1fr;
    }

    .session-card {
        min-height: 180px;
    }

    .session-list {
        display: flex;
        gap: 8px;
        min-height: auto;
        overflow-x: auto;
    }

    .session-item {
        min-width: 190px;
    }

    .session-delete {
        opacity: 1;
    }
}

.rag-sources {
    margin-top: 14px;
    padding: 12px;
    background: var(--el-fill-color-light);
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 8px;
}

.rag-sources-header {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 12px;
    font-size: 13px;
}

.rag-source-item {
    padding: 10px;
    margin-top: 8px;
    background: var(--el-bg-color);
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 6px;
}

.rag-source-meta {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
    margin-bottom: 8px;
    color: var(--el-text-color-secondary);
    font-size: 12px;
}

.rag-source-content {
    color: var(--el-text-color-regular);
    font-size: 13px;
    line-height: 1.7;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
}
</style>

<template>
    <div class="knowledge-detail">
        <div class="page-header">
            <div>
                <el-button
                    link
                    type="primary"
                    @click="router.push('/knowledge')"
                >
                    返回知识库列表
                </el-button>

                <h2>{{ knowledgeBase?.name || '知识库详情' }}</h2>

                <p class="description">
                    {{ knowledgeBase?.description || '暂无描述' }}
                </p>
            </div>

            <el-button
                :loading="loading"
                @click="loadPage"
            >
                刷新页面
            </el-button>
        </div>

        <el-card
            v-loading="loading"
            class="info-card"
        >
            <template #header>
                <div class="card-header">
                    <span>知识库配置</span>

                    <el-tag
                        :type="knowledgeBase?.status === 1 ? 'success' : 'info'"
                    >
                        {{ knowledgeBase?.status === 1 ? '已启用' : '已禁用' }}
                    </el-tag>
                </div>
            </template>

            <el-descriptions
                v-if="knowledgeBase"
                :column="3"
                border
            >
                <el-descriptions-item label="知识库 ID">
                    {{ knowledgeBase.id }}
                </el-descriptions-item>

                <el-descriptions-item label="Embedding 模型">
                    {{ knowledgeBase.embedding_model || '-' }}
                </el-descriptions-item>

                <el-descriptions-item label="Embedding 模型 ID">
                    {{ knowledgeBase.embedding_model_id }}
                </el-descriptions-item>

                <el-descriptions-item label="向量集合">
                    {{ knowledgeBase.vector_collection }}
                </el-descriptions-item>

                <el-descriptions-item label="Chunk Size">
                    {{ knowledgeBase.chunk_size }}
                </el-descriptions-item>

                <el-descriptions-item label="Chunk Overlap">
                    {{ knowledgeBase.chunk_overlap }}
                </el-descriptions-item>
            </el-descriptions>
        </el-card>

        <el-card class="document-card">
            <template #header>
                <div class="card-header">
                    <span>文档管理</span>

                    <div class="toolbar">
                        <input
                            ref="fileInput"
                            type="file"
                            accept=".pdf,.docx,.txt,.md"
                            hidden
                            @change="handleFileChange"
                        />

                        <el-button
                            type="primary"
                            :disabled="knowledgeBase?.status !== 1"
                            :loading="uploading"
                            @click="triggerUpload"
                        >
                            上传文档
                        </el-button>

                        <el-button
                            :loading="documentLoading"
                            @click="loadDocuments"
                        >
                            刷新文档
                        </el-button>
                    </div>
                </div>
            </template>

            <el-alert
                v-if="knowledgeBase?.status !== 1"
                title="当前知识库已禁用，不能上传新文档或执行向量化。"
                type="warning"
                :closable="false"
                show-icon
                class="mb-16"
            />

            <el-table
                v-loading="documentLoading"
                :data="documents"
                row-key="id"
                border
                stripe
            >
                <el-table-column
                    prop="id"
                    label="ID"
                    width="75"
                />

                <el-table-column
                    prop="filename"
                    label="文件名称"
                    min-width="200"
                    show-overflow-tooltip
                />

                <el-table-column
                    label="文件类型"
                    width="90"
                >
                    <template #default="{ row }">
                        {{ row.file_type.toUpperCase() }}
                    </template>
                </el-table-column>

                <el-table-column
                    label="文件大小"
                    width="110"
                >
                    <template #default="{ row }">
                        {{ formatFileSize(row.file_size) }}
                    </template>
                </el-table-column>

                <el-table-column
                    label="解析状态"
                    width="110"
                >
                    <template #default="{ row }">
                        <el-tag :type="documentStatusType(row.status)">
                            {{ documentStatusText(row.status) }}
                        </el-tag>
                    </template>
                </el-table-column>

                <el-table-column
                    label="操作状态"
                    width="110"
                >
                    <template #default="{ row }">
                        <el-tag
                            :type="row.operation_status === 0 ? 'info' : 'warning'"
                        >
                            {{ operationStatusText(row.operation_status) }}
                        </el-tag>
                    </template>
                </el-table-column>

                <el-table-column
                    label="删除状态"
                    width="100"
                >
                    <template #default="{ row }">
                        <el-tag
                            v-if="row.deletion_status !== 0"
                            type="warning"
                        >
                            {{ deletionStatusText(row.deletion_status) }}
                        </el-tag>
                        <span v-else>正常</span>
                    </template>
                </el-table-column>

                <el-table-column
                    prop="created_at"
                    label="上传时间"
                    width="175"
                >
                    <template #default="{ row }">
                        {{ formatDate(row.created_at) }}
                    </template>
                </el-table-column>

                <el-table-column
                    label="操作"
                    fixed="right"
                    width="330"
                >
                    <template #default="{ row }">
                        <div class="action-buttons">
                            <el-button
                                link
                                type="primary"
                                @click="downloadDocument(row)"
                            >
                                下载
                            </el-button>

                            <el-button
                                link
                                type="primary"
                                :disabled="!canParse(row)"
                                :loading="processingId === row.id"
                                @click="parseDocument(row)"
                            >
                                {{ row.status === 2 ? '重新解析' : '解析' }}
                            </el-button>

                            <el-button
                                link
                                type="primary"
                                :disabled="row.status !== 2"
                                @click="openChunks(row)"
                            >
                                Chunk
                            </el-button>

                            <el-button
                                link
                                type="success"
                                :disabled="!canVectorize(row)"
                                :loading="vectorizingId === row.id"
                                @click="vectorizeDocument(row, false)"
                            >
                                向量化
                            </el-button>

                            <el-button
                                link
                                type="warning"
                                :disabled="!canVectorize(row)"
                                :loading="vectorizingId === row.id"
                                @click="vectorizeDocument(row, true)"
                            >
                                重试失败
                            </el-button>

                            <el-button
                                link
                                type="danger"
                                :disabled="row.deletion_status !== 0 || row.operation_status !== 0"
                                @click="deleteDocument(row)"
                            >
                                删除
                            </el-button>
                        </div>
                    </template>
                </el-table-column>
            </el-table>

            <div class="pagination">
                <el-pagination
                    v-model:current-page="documentPage"
                    v-model:page-size="documentPageSize"
                    :total="documentTotal"
                    :page-sizes="[10, 20, 50, 100]"
                    layout="total, sizes, prev, pager, next, jumper"
                    @size-change="loadDocuments"
                    @current-change="loadDocuments"
                />
            </div>
        </el-card>

        <el-dialog
            v-model="chunkDialogVisible"
            title="文档 Chunk"
            width="850px"
            destroy-on-close
        >
            <div
                v-if="selectedDocument"
                class="chunk-summary"
            >
                <div>
                    文档：{{ selectedDocument.filename }}
                </div>
                <div>
                    Chunk 总数：{{ chunkTotal }}
                </div>
            </div>

            <el-table
                v-loading="chunkLoading"
                :data="chunks"
                border
                stripe
                max-height="500"
            >
                <el-table-column
                    prop="chunk_index"
                    label="序号"
                    width="75"
                />

                <el-table-column
                    label="内容"
                    min-width="400"
                >
                    <template #default="{ row }">
                        <div class="chunk-content">
                            {{ row.content }}
                        </div>
                    </template>
                </el-table-column>

                <el-table-column
                    prop="char_count"
                    label="字符数"
                    width="85"
                />

                <el-table-column
                    prop="token_count"
                    label="Token"
                    width="85"
                />

                <el-table-column
                    label="向量化状态"
                    width="110"
                >
                    <template #default="{ row }">
                        <el-tag :type="chunkStatusType(row.status)">
                            {{ chunkStatusText(row.status) }}
                        </el-tag>
                    </template>
                </el-table-column>
            </el-table>

            <div class="pagination">
                <el-pagination
                    v-model:current-page="chunkPage"
                    v-model:page-size="chunkPageSize"
                    :total="chunkTotal"
                    :page-sizes="[10, 20, 50, 100]"
                    layout="total, sizes, prev, pager, next, jumper"
                    @size-change="loadChunks"
                    @current-change="loadChunks"
                />
            </div>
        </el-dialog>
    </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'

import {
    getKnowledgeBaseApi,
    getDocumentListApi,
    uploadDocumentApi,
    deleteDocumentApi,
    downloadDocumentApi,
    parseDocumentApi,
    reparseDocumentApi,
    getDocumentParseStatusApi,
    getDocumentChunksApi,
    vectorizeDocumentApi,
} from '@/api/knowledge'

import type {
    KnowledgeBaseItem,
    KnowledgeDocument,
    DocumentChunk,
} from '@/types/knowledge'

const route = useRoute()
const router = useRouter()

const knowledgeBaseId = Number(route.params.id)

const loading = ref(false)
const documentLoading = ref(false)
const uploading = ref(false)

const knowledgeBase = ref<KnowledgeBaseItem | null>(null)

const documents = ref<KnowledgeDocument[]>([])
const documentPage = ref(1)
const documentPageSize = ref(10)
const documentTotal = ref(0)

const fileInput = ref<HTMLInputElement | null>(null)

const processingId = ref<number | null>(null)
const vectorizingId = ref<number | null>(null)

const chunkDialogVisible = ref(false)
const chunkLoading = ref(false)
const selectedDocument = ref<KnowledgeDocument | null>(null)
const chunks = ref<DocumentChunk[]>([])
const chunkPage = ref(1)
const chunkPageSize = ref(20)
const chunkTotal = ref(0)

onMounted(() => {
    if (!Number.isSafeInteger(knowledgeBaseId) || knowledgeBaseId <= 0) {
        ElMessage.error('知识库 ID 不合法')
        router.replace('/knowledge')
        return
    }

    loadPage()
})

async function loadPage() {
    loading.value = true

    try {
        knowledgeBase.value = await getKnowledgeBaseApi(
            knowledgeBaseId,
        )

        await loadDocuments()
    } catch (error) {
        ElMessage.error(getErrorMessage(error))
    } finally {
        loading.value = false
    }
}

async function loadDocuments() {
    documentLoading.value = true

    try {
        const result = await getDocumentListApi(
            knowledgeBaseId,
            {
                page: documentPage.value,
                page_size: documentPageSize.value,
            },
        )

        documents.value = result.items || []
        documentTotal.value = result.total
    } catch (error) {
        ElMessage.error(getErrorMessage(error))
    } finally {
        documentLoading.value = false
    }
}

function triggerUpload() {
    fileInput.value?.click()
}

async function handleFileChange(event: Event) {
    const input = event.target as HTMLInputElement
    const file = input.files?.[0]

    if (!file) {
        return
    }

    input.value = ''

    const allowedExtensions = ['pdf', 'docx', 'txt', 'md']
    const extension = file.name.split('.').pop()?.toLowerCase()

    if (!extension || !allowedExtensions.includes(extension)) {
        ElMessage.error('只支持 PDF、DOCX、TXT、MD 文件')
        return
    }

    if (file.size > 20 * 1024 * 1024) {
        ElMessage.error('文件大小不能超过 20 MB')
        return
    }

    uploading.value = true

    try {
        await uploadDocumentApi(knowledgeBaseId, file)

        ElMessage.success('文档上传成功，请手动解析')
        documentPage.value = 1
        await loadDocuments()
    } catch (error) {
        ElMessage.error(getErrorMessage(error))
    } finally {
        uploading.value = false
    }
}

function canParse(row: KnowledgeDocument) {
    return (
        row.deletion_status === 0 &&
        row.operation_status === 0 &&
        knowledgeBase.value?.status === 1
    )
}

function canVectorize(row: KnowledgeDocument) {
    return (
        row.status === 2 &&
        row.deletion_status === 0 &&
        row.operation_status === 0 &&
        knowledgeBase.value?.status === 1
    )
}

async function parseDocument(row: KnowledgeDocument) {
    const isReparse = row.status === 2

    try {
        await ElMessageBox.confirm(
            isReparse
                ? '重新解析将重新生成该文档的 Chunk，是否继续？'
                : '确定开始解析该文档吗？',
            isReparse ? '重新解析确认' : '解析确认',
            {
                type: 'warning',
                confirmButtonText: '开始处理',
                cancelButtonText: '取消',
            },
        )
    } catch {
        return
    }

    processingId.value = row.id

    try {
        if (isReparse) {
            await reparseDocumentApi(
                knowledgeBaseId,
                row.id,
            )
        } else {
            await parseDocumentApi(
                knowledgeBaseId,
                row.id,
            )
        }

        ElMessage.success(
            isReparse ? '文档重新解析成功' : '文档解析成功',
        )

        await refreshDocument(row.id)
    } catch (error) {
        ElMessage.error(getErrorMessage(error))
        await refreshDocument(row.id)
    } finally {
        processingId.value = null
    }
}

async function refreshDocument(documentId: number) {
    try {
        const status = await getDocumentParseStatusApi(
            knowledgeBaseId,
            documentId,
        )

        const target = documents.value.find(
            item => item.id === documentId,
        )

        if (target) {
            target.status = status.status
            target.error_message = status.error_message
            target.updated_at = status.updated_at
        }
    } catch {
        await loadDocuments()
    }
}

async function downloadDocument(row: KnowledgeDocument) {
    try {
        const blob = await downloadDocumentApi(
            knowledgeBaseId,
            row.id,
        )

        const url = URL.createObjectURL(blob)
        const link = document.createElement('a')

        link.href = url
        link.download = row.filename
        document.body.appendChild(link)
        link.click()
        link.remove()

        URL.revokeObjectURL(url)
    } catch (error) {
        ElMessage.error(getErrorMessage(error))
    }
}

async function deleteDocument(row: KnowledgeDocument) {
    try {
        await ElMessageBox.confirm(
            `确定删除文档「${row.filename}」吗？删除后将清理文档、Chunk 和向量数据。`,
            '删除文档',
            {
                type: 'warning',
                confirmButtonText: '确认删除',
                cancelButtonText: '取消',
            },
        )
    } catch {
        return
    }

    try {
        const result = await deleteDocumentApi(
            knowledgeBaseId,
            row.id,
        )

        ElMessage.success(
            `文档清理完成，清理任务 ID：${result.cleanup_task_id}`,
        )

        await loadDocuments()
    } catch (error) {
        ElMessage.error(getErrorMessage(error))
        await loadDocuments()
    }
}

async function openChunks(row: KnowledgeDocument) {
    selectedDocument.value = row
    chunkPage.value = 1
    chunkDialogVisible.value = true

    await loadChunks()
}

async function loadChunks() {
    if (!selectedDocument.value) {
        return
    }

    chunkLoading.value = true

    try {
        const result = await getDocumentChunksApi(
            knowledgeBaseId,
            selectedDocument.value.id,
            {
                page: chunkPage.value,
                page_size: chunkPageSize.value,
            },
        )

        chunks.value = result.items || []
        chunkTotal.value = result.total
    } catch (error) {
        ElMessage.error(getErrorMessage(error))
    } finally {
        chunkLoading.value = false
    }
}

async function vectorizeDocument(
    row: KnowledgeDocument,
    retryFailed: boolean,
) {
    try {
        await ElMessageBox.confirm(
            retryFailed
                ? '将重新处理该文档中失败的 Chunk，是否继续？'
                : '确定开始该文档的向量化吗？',
            retryFailed ? '重试失败 Chunk' : '向量化确认',
            {
                type: 'warning',
                confirmButtonText: '开始处理',
                cancelButtonText: '取消',
            },
        )
    } catch {
        return
    }

    vectorizingId.value = row.id

    try {
        const result = await vectorizeDocumentApi(
            knowledgeBaseId,
            row.id,
            {
                batch_size: 32,
                retry_failed: retryFailed,
            },
        )

        ElMessage.success(
            `向量化完成：总计 ${result.total}，成功 ${result.completed}，失败 ${result.failed}，重试 ${result.retried}`,
        )

        if (chunkDialogVisible.value && selectedDocument.value?.id === row.id) {
            await loadChunks()
        }
    } catch (error) {
        ElMessage.error(
            `向量化失败：${getErrorMessage(error)}`,
        )

        if (chunkDialogVisible.value && selectedDocument.value?.id === row.id) {
            await loadChunks()
        }
    } finally {
        vectorizingId.value = null
    }
}

function documentStatusText(status: number) {
    const map: Record<number, string> = {
        0: '待解析',
        1: '解析中',
        2: '解析完成',
        3: '解析失败',
    }

    return map[status] || '未知'
}

function documentStatusType(
    status: number,
): 'info' | 'warning' | 'success' | 'danger' {
    const map: Record<number, 'info' | 'warning' | 'success' | 'danger'> = {
        0: 'info',
        1: 'warning',
        2: 'success',
        3: 'danger',
    }

    return map[status] || 'info'
}

function operationStatusText(status: number) {
    const map: Record<number, string> = {
        0: '空闲',
        1: '解析中',
        2: '向量化中',
    }

    return map[status] || '未知'
}

function deletionStatusText(status: number) {
    const map: Record<number, string> = {
        0: '正常',
        1: '删除中',
        2: '清理失败',
        3: '已删除',
    }

    return map[status] || '未知'
}

function chunkStatusText(status: number) {
    const map: Record<number, string> = {
        0: '待向量化',
        1: '处理中',
        2: '已完成',
        3: '失败',
    }

    return map[status] || '未知'
}

function chunkStatusType(
    status: number,
): 'info' | 'warning' | 'success' | 'danger' {
    const map: Record<number, 'info' | 'warning' | 'success' | 'danger'> = {
        0: 'info',
        1: 'warning',
        2: 'success',
        3: 'danger',
    }

    return map[status] || 'info'
}

function formatFileSize(size: number) {
    if (size < 1024) {
        return `${size} B`
    }

    if (size < 1024 * 1024) {
        return `${(size / 1024).toFixed(2)} KB`
    }

    return `${(size / 1024 / 1024).toFixed(2)} MB`
}

function formatDate(value: string) {
    if (!value) {
        return '-'
    }

    return new Date(value).toLocaleString()
}

function getErrorMessage(error: unknown) {
    if (error instanceof Error) {
        return error.message
    }

    return '操作失败，请查看服务端日志'
}
</script>

<style scoped>
.knowledge-detail {
    padding: 20px;
}

.page-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    margin-bottom: 20px;
}

.page-header h2 {
    margin: 12px 0 8px;
    font-size: 22px;
    color: #303133;
}

.description {
    margin: 0;
    color: #909399;
    font-size: 14px;
}

.info-card,
.document-card {
    margin-bottom: 20px;
}

.card-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
}

.toolbar {
    display: flex;
    align-items: center;
    gap: 8px;
}

.action-buttons {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 8px;
}

.pagination {
    display: flex;
    justify-content: flex-end;
    margin-top: 20px;
}

.chunk-summary {
    display: flex;
    justify-content: space-between;
    margin-bottom: 16px;
    color: #606266;
}

.chunk-content {
    white-space: pre-wrap;
    word-break: break-word;
    line-height: 1.6;
    max-height: 180px;
    overflow-y: auto;
}

.mb-16 {
    margin-bottom: 16px;
}
</style>
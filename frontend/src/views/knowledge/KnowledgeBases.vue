<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'

import {
    getKnowledgeBaseListApi,
    createKnowledgeBaseApi,
    updateKnowledgeBaseStatusApi,
    deleteKnowledgeBaseApi,
} from '@/api/knowledge'

import { getModelListApi } from '@/api/modelcenter'

import type {
    KnowledgeBaseItem,
    CreateKnowledgeBaseRequest,
} from '@/types/knowledge'

import type { ModelItem } from '@/types/modelcenter'

const loading = ref(false)
const submitting = ref(false)

const items = ref<KnowledgeBaseItem[]>([])
const embeddingModels = ref<ModelItem[]>([])

const total = ref(0)
const page = ref(1)
const pageSize = ref(10)

const keyword = ref('')
const statusFilter = ref<number | undefined>()

const dialogVisible = ref(false)

const form = reactive<CreateKnowledgeBaseRequest>({
    name: '',
    description: '',
    embedding_model_id: 0,
    chunk_size: 512,
    chunk_overlap: 50,
})

const rules = {
    name: [
        {
            required: true,
            message: '请输入知识库名称',
            trigger: 'blur',
        },
        {
            max: 128,
            message: '名称不能超过128个字符',
            trigger: 'blur',
        },
    ],
    embedding_model_id: [
        {
            required: true,
            message: '请选择 Embedding 模型',
            trigger: 'change',
        },
    ],
    chunk_size: [
        {
            required: true,
            message: '请输入分块大小',
            trigger: 'blur',
        },
    ],
    chunk_overlap: [
        {
            required: true,
            message: '请输入分块重叠大小',
            trigger: 'blur',
        },
    ],
}

const formRef = ref()

// 获取知识库列表
async function loadList() {
    loading.value = true

    try {
        const result = await getKnowledgeBaseListApi({
            page: page.value,
            page_size: pageSize.value,
            keyword: keyword.value || undefined,
            status: statusFilter.value,
        })

        items.value = result.items || []
        total.value = result.total || 0
    } catch (error) {
        ElMessage.error(
            error instanceof Error
                ? error.message
                : '获取知识库列表失败',
        )
    } finally {
        loading.value = false
    }
}

// 获取 Embedding 模型
async function loadEmbeddingModels() {
    try {
        const result = await getModelListApi('embedding')

        embeddingModels.value = result.filter(
            item => item.status === 1,
        )
    } catch (error) {
        ElMessage.error(
            error instanceof Error
                ? error.message
                : '获取 Embedding 模型失败',
        )
    }
}

// 搜索
function handleSearch() {
    page.value = 1
    loadList()
}

// 重置搜索
function handleReset() {
    keyword.value = ''
    statusFilter.value = undefined
    page.value = 1
    loadList()
}

// 打开创建弹窗
async function openCreateDialog() {
    await loadEmbeddingModels()

    if (embeddingModels.value.length === 0) {
        ElMessage.warning(
            '当前没有可用的 Embedding 模型，请先在模型中心配置并启用模型',
        )
        return
    }

    Object.assign(form, {
        name: '',
        description: '',
        embedding_model_id: embeddingModels.value[0].id,
        chunk_size: 512,
        chunk_overlap: 50,
    })

    dialogVisible.value = true
}

// 创建知识库
async function handleCreate() {
    if (!formRef.value) return

    await formRef.value.validate(async (valid: boolean) => {
        if (!valid) return

        if (
            form.chunk_size < 1 ||
            form.chunk_size > 8192
        ) {
            ElMessage.warning(
                '分块大小必须在 1 到 8192 之间',
            )
            return
        }

        if (
            form.chunk_overlap < 0 ||
            form.chunk_overlap >= form.chunk_size
        ) {
            ElMessage.warning(
                '分块重叠大小必须大于等于 0 且小于分块大小',
            )
            return
        }

        submitting.value = true

        try {
            await createKnowledgeBaseApi({
                name: form.name.trim(),
                description: form.description,
                embedding_model_id: form.embedding_model_id,
                chunk_size: form.chunk_size,
                chunk_overlap: form.chunk_overlap,
            })

            ElMessage.success('知识库创建成功')

            dialogVisible.value = false
            page.value = 1

            await loadList()
        } catch (error) {
            ElMessage.error(
                error instanceof Error
                    ? error.message
                    : '创建知识库失败',
            )
        } finally {
            submitting.value = false
        }
    })
}

// 启用 / 禁用
async function handleStatusChange(
    item: KnowledgeBaseItem,
) {
    const nextStatus = item.status === 1 ? 0 : 1

    try {
        await ElMessageBox.confirm(
            `确定${nextStatus === 1 ? '启用' : '禁用'}知识库「${item.name}」吗？`,
            '操作确认',
            {
                type: 'warning',
                confirmButtonText: '确定',
                cancelButtonText: '取消',
            },
        )

        await updateKnowledgeBaseStatusApi(item.id, {
            status: nextStatus,
        })

        ElMessage.success(
            nextStatus === 1
                ? '知识库已启用'
                : '知识库已禁用',
        )

        await loadList()
    } catch (error) {
        if (error === 'cancel' || error === 'close') {
            return
        }

        ElMessage.error(
            error instanceof Error
                ? error.message
                : '修改知识库状态失败',
        )
    }
}

// 删除知识库
async function handleDelete(item: KnowledgeBaseItem) {
    try {
        await ElMessageBox.confirm(
            `确定删除知识库「${item.name}」吗？此操作可能影响其中的文档和向量数据。`,
            '删除确认',
            {
                type: 'warning',
                confirmButtonText: '确认删除',
                cancelButtonText: '取消',
            },
        )

        await deleteKnowledgeBaseApi(item.id)

        ElMessage.success('知识库删除成功')

        if (items.value.length === 1 && page.value > 1) {
            page.value--
        }

        await loadList()
    } catch (error) {
        if (error === 'cancel' || error === 'close') {
            return
        }

        ElMessage.error(
            error instanceof Error
                ? error.message
                : '删除知识库失败',
        )
    }
}

// 分页
function handlePageChange(value: number) {
    page.value = value
    loadList()
}

function handlePageSizeChange(value: number) {
    pageSize.value = value
    page.value = 1
    loadList()
}

// 时间格式
function formatTime(value: string) {
    if (!value) return '-'

    return new Date(value).toLocaleString()
}

onMounted(() => {
    loadList()
})
</script>

<template>
    <div class="knowledge-page">
        <div class="page-header">
            <div>
                <h2>知识库管理</h2>
                <p>管理企业知识库、Embedding 模型和文档数据</p>
            </div>

            <el-button
                type="primary"
                @click="openCreateDialog"
            >
                创建知识库
            </el-button>
        </div>

        <el-card shadow="never">
            <div class="search-bar">
                <el-input
                    v-model="keyword"
                    placeholder="请输入知识库名称"
                    clearable
                    style="width: 240px"
                    @keyup.enter="handleSearch"
                />

                <el-select
                    v-model="statusFilter"
                    placeholder="全部状态"
                    clearable
                    style="width: 140px"
                >
                    <el-option label="启用" :value="1" />
                    <el-option label="禁用" :value="0" />
                </el-select>

                <el-button
                    type="primary"
                    @click="handleSearch"
                >
                    搜索
                </el-button>

                <el-button @click="handleReset">
                    重置
                </el-button>
            </div>

            <el-table
                v-loading="loading"
                :data="items"
                row-key="id"
                style="width: 100%"
                empty-text="暂无知识库数据"
            >
                <el-table-column
                    prop="id"
                    label="ID"
                    width="80"
                />

                <el-table-column
                    prop="name"
                    label="知识库名称"
                    min-width="180"
                />

                <el-table-column
                    prop="description"
                    label="描述"
                    min-width="200"
                    show-overflow-tooltip
                />

                <el-table-column
                    prop="embedding_model"
                    label="Embedding 模型"
                    min-width="180"
                />

                <el-table-column
                    label="分块配置"
                    width="150"
                >
                    <template #default="{ row }">
                        {{ row.chunk_size }} / {{ row.chunk_overlap }}
                    </template>
                </el-table-column>

                <el-table-column
                    label="状态"
                    width="100"
                >
                    <template #default="{ row }">
                        <el-tag
                            :type="row.status === 1 ? 'success' : 'info'"
                        >
                            {{ row.status === 1 ? '启用' : '禁用' }}
                        </el-tag>
                    </template>
                </el-table-column>

                <el-table-column
                    label="创建时间"
                    min-width="180"
                >
                    <template #default="{ row }">
                        {{ formatTime(row.created_at) }}
                    </template>
                </el-table-column>

                <el-table-column
                    label="操作"
                    width="210"
                    fixed="right"
                >
                    <template #default="{ row }">
                        <el-button
                            type="primary"
                            link
                            @click="$router.push(`/knowledge/${row.id}`)"
                        >
                            详情
                        </el-button>

                        <el-button
                            :type="row.status === 1 ? 'warning' : 'success'"
                            link
                            @click="handleStatusChange(row)"
                        >
                            {{ row.status === 1 ? '禁用' : '启用' }}
                        </el-button>

                        <el-button
                            type="danger"
                            link
                            @click="handleDelete(row)"
                        >
                            删除
                        </el-button>
                    </template>
                </el-table-column>
            </el-table>

            <div class="pagination">
                <el-pagination
                    :current-page="page"
                    :page-size="pageSize"
                    :page-sizes="[10, 20, 50, 100]"
                    :total="total"
                    layout="total, sizes, prev, pager, next, jumper"
                    @current-change="handlePageChange"
                    @size-change="handlePageSizeChange"
                />
            </div>
        </el-card>

        <!-- 创建知识库 -->
        <el-dialog
            v-model="dialogVisible"
            title="创建知识库"
            width="560px"
            destroy-on-close
        >
            <el-form
                ref="formRef"
                :model="form"
                :rules="rules"
                label-width="130px"
            >
                <el-form-item
                    label="知识库名称"
                    prop="name"
                >
                    <el-input
                        v-model="form.name"
                        maxlength="128"
                        show-word-limit
                        placeholder="例如：企业产品知识库"
                    />
                </el-form-item>

                <el-form-item label="知识库描述">
                    <el-input
                        v-model="form.description"
                        type="textarea"
                        :rows="3"
                        placeholder="请输入知识库描述"
                    />
                </el-form-item>

                <el-form-item
                    label="Embedding 模型"
                    prop="embedding_model_id"
                >
                    <el-select
                        v-model="form.embedding_model_id"
                        placeholder="请选择 Embedding 模型"
                        style="width: 100%"
                    >
                        <el-option
                            v-for="model in embeddingModels"
                            :key="model.id"
                            :label="`${model.model_name} (${model.model_code})`"
                            :value="model.id"
                        />
                    </el-select>
                </el-form-item>

                <el-form-item
                    label="Chunk Size"
                    prop="chunk_size"
                >
                    <el-input-number
                        v-model="form.chunk_size"
                        :min="1"
                        :max="8192"
                        :step="128"
                    />
                </el-form-item>

                <el-form-item
                    label="Chunk Overlap"
                    prop="chunk_overlap"
                >
                    <el-input-number
                        v-model="form.chunk_overlap"
                        :min="0"
                        :max="8191"
                        :step="10"
                    />
                </el-form-item>

                <el-alert
                    title="Chunk Size 表示分块大小，Chunk Overlap 表示相邻分块之间的重叠大小。"
                    type="info"
                    :closable="false"
                    show-icon
                />
            </el-form>

            <template #footer>
                <el-button
                    @click="dialogVisible = false"
                >
                    取消
                </el-button>

                <el-button
                    type="primary"
                    :loading="submitting"
                    @click="handleCreate"
                >
                    创建
                </el-button>
            </template>
        </el-dialog>
    </div>
</template>

<style scoped lang="scss">
.knowledge-page {
    width: 100%;
}

.page-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 20px;

    h2 {
        margin: 0 0 8px;
        font-size: 22px;
        color: #303133;
    }

    p {
        margin: 0;
        color: #909399;
        font-size: 14px;
    }
}

.search-bar {
    display: flex;
    align-items: center;
    gap: 12px;
    margin-bottom: 20px;
}

.pagination {
    display: flex;
    justify-content: flex-end;
    margin-top: 20px;
}
</style>
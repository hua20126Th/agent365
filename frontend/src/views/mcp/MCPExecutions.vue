
<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'

import { getMCPExecutionListApi } from '@/api/mcp'
import {
    MCP_EXECUTION_STATUS,
} from '@/types/mcp'
import type {
    MCPExecutionLog,
    MCPExecutionQuery,
    MCPExecutionStatus,
} from '@/types/mcp'
import { useUserStore } from '@/stores/user'

const userStore = useUserStore()

// =========================
// 权限
// =========================

const canRead = computed(() =>
    userStore.hasPermission('mcp:execution:read'),
)

// =========================
// 页面状态
// =========================

const loading = ref(false)

const records = ref<MCPExecutionLog[]>([])
const total = ref(0)

const pagination = reactive({
    currentPage: 1,
    pageSize: 20,
})

const filters = reactive<{
    serverId: number | undefined
    toolId: number | undefined
    status: MCPExecutionStatus | ''
}>({
    serverId: undefined,
    toolId: undefined,
    status: '',
})

// =========================
// 状态展示
// =========================

const statusOptions = [
    {
        label: '全部状态',
        value: '',
    },
    {
        label: '成功',
        value: MCP_EXECUTION_STATUS.SUCCESS,
    },
    {
        label: '失败',
        value: MCP_EXECUTION_STATUS.FAILED,
    },
    {
        label: '超时',
        value: MCP_EXECUTION_STATUS.TIMEOUT,
    },
]

function getStatusLabel(status: number) {
    switch (status) {
        case MCP_EXECUTION_STATUS.SUCCESS:
            return '成功'
        case MCP_EXECUTION_STATUS.FAILED:
            return '失败'
        case MCP_EXECUTION_STATUS.TIMEOUT:
            return '超时'
        default:
            return '未知状态'
    }
}

function getStatusType(
    status: number,
): 'success' | 'danger' | 'warning' | 'info' {
    switch (status) {
        case MCP_EXECUTION_STATUS.SUCCESS:
            return 'success'
        case MCP_EXECUTION_STATUS.FAILED:
            return 'danger'
        case MCP_EXECUTION_STATUS.TIMEOUT:
            return 'warning'
        default:
            return 'info'
    }
}

// =========================
// 数据格式化
// =========================

function formatDate(value: string) {
    if (!value) return '-'

    const date = new Date(value)

    if (Number.isNaN(date.getTime())) {
        return value
    }

    return date.toLocaleString()
}

function formatDuration(value: number) {
    if (value < 1000) {
        return `${value} ms`
    }

    return `${(value / 1000).toFixed(2)} s`
}

// =========================
// 查询参数
// =========================

const activeFilters = computed(() => {
    let count = 0

    if (filters.serverId !== undefined) count++
    if (filters.toolId !== undefined) count++
    if (filters.status !== '') count++

    return count
})

function buildQuery(): MCPExecutionQuery {
    const query: MCPExecutionQuery = {
        offset: (pagination.currentPage - 1) * pagination.pageSize,
        limit: pagination.pageSize,
    }

    if (filters.serverId !== undefined) {
        query.server_id = filters.serverId
    }

    if (filters.toolId !== undefined) {
        query.tool_id = filters.toolId
    }

    if (filters.status !== '') {
        query.status = filters.status
    }

    return query
}

// =========================
// 加载执行历史
// =========================

async function loadData() {
    if (!canRead.value) {
        ElMessage.warning('没有查看 MCP 执行历史的权限')
        return
    }

    loading.value = true

    try {
        const result = await getMCPExecutionListApi(
            buildQuery(),
        )

        records.value = result.items ?? []
        total.value = result.total ?? 0
    } catch (error) {
        console.error('加载 MCP 执行历史失败：', error)
        ElMessage.error('加载 MCP 执行历史失败')
    } finally {
        loading.value = false
    }
}

// =========================
// 筛选操作
// =========================

function handleSearch() {
    pagination.currentPage = 1
    loadData()
}

function handleReset() {
    filters.serverId = undefined
    filters.toolId = undefined
    filters.status = ''

    pagination.currentPage = 1
    loadData()
}

function handleRefresh() {
    loadData()
}

// =========================
// 分页操作
// =========================

function handlePageChange(page: number) {
    pagination.currentPage = page
    loadData()
}

function handleSizeChange(size: number) {
    pagination.pageSize = size
    pagination.currentPage = 1
    loadData()
}

// =========================
// 初始化
// =========================

onMounted(() => {
    loadData()
})
</script>

<template>
    <div class="mcp-executions-page">
        <!-- 页面标题 -->
        <div class="page-header">
            <div>
                <h2>MCP 执行历史</h2>
                <p class="page-description">
                    查看 MCP Tool 执行记录、执行状态和异常信息，追踪工具调用情况。
                </p>
            </div>

            <el-button
                :loading="loading"
                @click="handleRefresh"
            >
                <el-icon><Refresh /></el-icon>
                刷新
            </el-button>
        </div>

        <!-- 统计信息 -->
        <el-row :gutter="16" class="summary-row">
            <el-col :xs="24" :sm="12" :md="8">
                <el-card shadow="never" class="summary-card">
                    <div class="summary-label">匹配记录总数</div>
                    <div class="summary-value">
                        {{ total }}
                    </div>
                    <div class="summary-description">
                        当前筛选条件下的执行记录
                    </div>
                </el-card>
            </el-col>

            <el-col :xs="24" :sm="12" :md="8">
                <el-card shadow="never" class="summary-card">
                    <div class="summary-label">当前页记录数</div>
                    <div class="summary-value">
                        {{ records.length }}
                    </div>
                    <div class="summary-description">
                        当前页面展示的记录数量
                    </div>
                </el-card>
            </el-col>

            <el-col :xs="24" :sm="12" :md="8">
                <el-card shadow="never" class="summary-card">
                    <div class="summary-label">已启用筛选条件</div>
                    <div class="summary-value">
                        {{ activeFilters }}
                    </div>
                    <div class="summary-description">
                        Server、Tool 和状态筛选
                    </div>
                </el-card>
            </el-col>
        </el-row>

        <!-- 筛选区域 -->
        <el-card shadow="never" class="filter-card">
            <template #header>
                <div class="section-header">
                    <div>
                        <el-icon><Filter /></el-icon>
                        <span>筛选条件</span>
                    </div>

                    <el-button
                        link
                        type="primary"
                        @click="handleReset"
                    >
                        重置筛选
                    </el-button>
                </div>
            </template>

            <el-form
                :model="filters"
                label-position="top"
                @submit.prevent="handleSearch"
            >
                <el-row :gutter="16">
                    <el-col :xs="24" :sm="12" :md="6">
                        <el-form-item label="Server ID">
                            <el-input-number
                                v-model="filters.serverId"
                                :min="1"
                                :precision="0"
                                :controls="false"
                                placeholder="输入 Server ID"
                                clearable
                                style="width: 100%"
                            />
                        </el-form-item>
                    </el-col>

                    <el-col :xs="24" :sm="12" :md="6">
                        <el-form-item label="Tool ID">
                            <el-input-number
                                v-model="filters.toolId"
                                :min="1"
                                :precision="0"
                                :controls="false"
                                placeholder="输入 Tool ID"
                                clearable
                                style="width: 100%"
                            />
                        </el-form-item>
                    </el-col>

                    <el-col :xs="24" :sm="12" :md="6">
                        <el-form-item label="执行状态">
                            <el-select
                                v-model="filters.status"
                                placeholder="全部状态"
                                style="width: 100%"
                            >
                                <el-option
                                    v-for="option in statusOptions"
                                    :key="String(option.value)"
                                    :label="option.label"
                                    :value="option.value"
                                />
                            </el-select>
                        </el-form-item>
                    </el-col>

                    <el-col :xs="24" :sm="12" :md="6">
                        <el-form-item label=" ">
                            <el-button
                                type="primary"
                                :loading="loading"
                                @click="handleSearch"
                            >
                                <el-icon><Search /></el-icon>
                                查询
                            </el-button>

                            <el-button
                                @click="handleReset"
                            >
                                重置
                            </el-button>
                        </el-form-item>
                    </el-col>
                </el-row>
            </el-form>
        </el-card>

        <!-- 执行历史列表 -->
        <el-card shadow="never" class="table-card">
            <template #header>
                <div class="section-header">
                    <div>
                        <span>执行记录</span>
                        <el-tag type="info" class="count-tag">
                            共 {{ total }} 条
                        </el-tag>
                    </div>

                    <el-button
                        :loading="loading"
                        @click="handleRefresh"
                    >
                        <el-icon><Refresh /></el-icon>
                        刷新列表
                    </el-button>
                </div>
            </template>

            <el-table
                v-loading="loading"
                :data="records"
                row-key="id"
                stripe
                style="width: 100%"
                empty-text="暂无 MCP Tool 执行记录"
            >
                <el-table-column
                    prop="id"
                    label="记录 ID"
                    width="90"
                />

                <el-table-column
                    label="MCP Server"
                    min-width="190"
                >
                    <template #default="{ row }">
                        <div class="name-cell">
                            <strong>{{ row.server_name || '未知 Server' }}</strong>
                            <span class="sub-text">
                                ID: {{ row.server_id }}
                            </span>
                        </div>
                    </template>
                </el-table-column>

                <el-table-column
                    label="MCP Tool"
                    min-width="150"
                >
                    <template #default="{ row }">
                        <div class="name-cell">
                            <strong>{{ row.tool_name || '未知 Tool' }}</strong>
                            <span class="sub-text">
                                ID: {{ row.tool_id }}
                            </span>
                        </div>
                    </template>
                </el-table-column>

                <el-table-column
                    label="执行状态"
                    width="110"
                >
                    <template #default="{ row }">
                        <el-tag
                            :type="getStatusType(row.status)"
                            effect="light"
                        >
                            {{ getStatusLabel(row.status) }}
                        </el-tag>
                    </template>
                </el-table-column>

                <el-table-column
                    label="执行耗时"
                    width="120"
                    align="right"
                >
                    <template #default="{ row }">
                        <span class="duration-value">
                            {{ formatDuration(row.duration_ms) }}
                        </span>
                    </template>
                </el-table-column>

                <el-table-column
                    label="错误信息"
                    min-width="210"
                    show-overflow-tooltip
                >
                    <template #default="{ row }">
                        <span
                            v-if="row.error_message"
                            class="error-message"
                        >
                            {{ row.error_message }}
                        </span>

                        <span
                            v-else
                            class="success-message"
                        >
                            -
                        </span>
                    </template>
                </el-table-column>

                <el-table-column
                    prop="user_id"
                    label="执行用户"
                    width="100"
                >
                    <template #default="{ row }">
                        用户 {{ row.user_id }}
                    </template>
                </el-table-column>

                <el-table-column
                    label="执行时间"
                    min-width="180"
                >
                    <template #default="{ row }">
                        {{ formatDate(row.created_at) }}
                    </template>
                </el-table-column>
            </el-table>

            <!-- 分页 -->
            <div class="pagination-wrapper">
                <el-pagination
                    v-model:current-page="pagination.currentPage"
                    v-model:page-size="pagination.pageSize"
                    :total="total"
                    :page-sizes="[10, 20, 50, 100]"
                    layout="total, sizes, prev, pager, next, jumper"
                    background
                    @current-change="handlePageChange"
                    @size-change="handleSizeChange"
                />
            </div>
        </el-card>
    </div>
</template>

<style scoped lang="scss">
.mcp-executions-page {
    display: flex;
    flex-direction: column;
    gap: 20px;
}

.page-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 16px;

    h2 {
        margin: 0 0 8px;
        font-size: 22px;
        font-weight: 600;
        color: var(--el-text-color-primary);
    }
}

.page-description {
    margin: 0;
    color: var(--el-text-color-secondary);
    font-size: 13px;
    line-height: 1.6;
}

.summary-row {
    margin-bottom: -4px;
}

.summary-card {
    height: 100%;

    :deep(.el-card__body) {
        padding: 18px 20px;
    }
}

.summary-label {
    color: var(--el-text-color-secondary);
    font-size: 13px;
}

.summary-value {
    margin-top: 10px;
    font-size: 28px;
    font-weight: 650;
    color: var(--el-text-color-primary);
    font-variant-numeric: tabular-nums;
}

.summary-description {
    margin-top: 6px;
    color: var(--el-text-color-secondary);
    font-size: 12px;
}

.filter-card,
.table-card {
    width: 100%;
}

.section-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    font-weight: 600;

    > div:first-child {
        display: flex;
        align-items: center;
        gap: 8px;
    }
}

.count-tag {
    margin-left: 4px;
}

.name-cell {
    display: flex;
    flex-direction: column;
    gap: 5px;

    strong {
        color: var(--el-text-color-primary);
        font-weight: 600;
    }
}

.sub-text {
    color: var(--el-text-color-secondary);
    font-size: 12px;
}

.duration-value {
    font-variant-numeric: tabular-nums;
    font-weight: 500;
}

.error-message {
    color: var(--el-color-danger);
}

.success-message {
    color: var(--el-text-color-placeholder);
}

.pagination-wrapper {
    display: flex;
    justify-content: flex-end;
    margin-top: 20px;
}

@media (max-width: 768px) {
    .page-header {
        flex-direction: column;
    }

    .pagination-wrapper {
        justify-content: flex-start;
        overflow-x: auto;
    }
}
</style>

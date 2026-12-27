<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import type { MCPJsonSchema, MCPServer, MCPTool } from '@/types/mcp'
import {
    executeMCPToolApi,
    getMCPServerDetailApi,
    getMCPToolListApi,
    updateMCPToolApi,
} from '@/api/mcp'
import { useUserStore } from '@/stores/user'

const route = useRoute()
const router = useRouter()
const userStore = useUserStore()

const serverId = computed(() => Number(route.params.serverId))

const loading = ref(false)
const updatingToolId = ref<number | null>(null)
const executingToolId = ref<number | null>(null)

const server = ref<MCPServer | null>(null)
const tools = ref<MCPTool[]>([])
const searchKeyword = ref('')

const schemaDialogVisible = ref(false)
const currentSchemaTitle = ref('')
const currentSchemaContent = ref('')

const executeDialogVisible = ref(false)
const currentExecuteTool = ref<MCPTool | null>(null)
const executeArguments = reactive<Record<string, unknown>>({})
const executeResult = ref<unknown>(null)
const executeError = ref('')
const executeResultVisible = ref(false)

const canUpdate = computed(() =>
    userStore.hasPermission('mcp:tool:update'),
)

const canInvoke = computed(() =>
    userStore.hasPermission('mcp:tool:invoke'),
)

const parameterDefinitions = computed(() => {
    const schema = currentExecuteTool.value?.input_schema
    const properties = schema?.properties ?? {}
    const required = schema?.required ?? []

    return Object.entries(properties).map(([name, definition]) => ({
        name,
        schema: definition,
        required: required.includes(name),
    }))
})

const filteredTools = computed(() => {
    const keyword = searchKeyword.value.trim().toLowerCase()

    if (!keyword) return tools.value

    return tools.value.filter((tool) =>
        [
            tool.tool_name,
            tool.title,
            tool.description,
        ].some((value) => value?.toLowerCase().includes(keyword)),
    )
})

function formatDate(value: string | null) {
    if (!value) return '-'

    const date = new Date(value)

    if (Number.isNaN(date.getTime())) return value

    return date.toLocaleString()
}

function formatJSON(value: unknown) {
    return JSON.stringify(value ?? {}, null, 2)
}

function getParameterType(schema: MCPJsonSchema) {
    if (schema.enum?.length) return 'enum'
    return schema.type ?? 'string'
}

function getParameterPlaceholder(schema: MCPJsonSchema) {
    if (schema.description) return schema.description

    switch (schema.type) {
        case 'number':
        case 'integer':
            return '请输入数字'
        case 'boolean':
            return '请选择'
        case 'object':
            return '请输入 JSON 对象'
        case 'array':
            return '请输入 JSON 数组'
        default:
            return '请输入内容'
    }
}

function getParameterValue(schema: MCPJsonSchema) {
    if (schema.default !== undefined) {
        return schema.default
    }

    switch (schema.type) {
        case 'boolean':
            return false
        case 'object':
            return '{}'
        case 'array':
            return '[]'
        default:
            return ''
    }
}

function resetExecuteForm(tool: MCPTool) {
    Object.keys(executeArguments).forEach((key) => {
        delete executeArguments[key]
    })

    const properties = tool.input_schema?.properties ?? {}

    for (const [name, schema] of Object.entries(properties)) {
        executeArguments[name] = getParameterValue(schema)
    }

    executeResult.value = null
    executeError.value = ''
    executeResultVisible.value = false
}

function openExecuteDialog(tool: MCPTool) {
    if (!canInvoke.value) {
        ElMessage.warning('没有执行 MCP Tool 的权限')
        return
    }

    if (!tool.is_enabled) {
        ElMessage.warning('当前工具已禁用，不能执行')
        return
    }

    currentExecuteTool.value = tool
    resetExecuteForm(tool)
    executeDialogVisible.value = true
}

function parseArguments() {
    const result: Record<string, unknown> = {}

    for (const parameter of parameterDefinitions.value) {
        const name = parameter.name
        const schema = parameter.schema
        const type = getParameterType(schema)
        const value = executeArguments[name]

        if (
            parameter.required &&
            (value === undefined || value === null || value === '')
        ) {
            throw new Error(`参数「${name}」不能为空`)
        }

        if (value === undefined || value === '') {
            continue
        }

        if (type === 'number' || type === 'integer') {
            const numberValue = Number(value)

            if (!Number.isFinite(numberValue)) {
                throw new Error(`参数「${name}」必须是有效数字`)
            }

            if (type === 'integer' && !Number.isInteger(numberValue)) {
                throw new Error(`参数「${name}」必须是整数`)
            }

            result[name] = numberValue
            continue
        }

        if (type === 'object' || type === 'array') {
            let parsed: unknown

            try {
                parsed = typeof value === 'string'
                    ? JSON.parse(value)
                    : value
            } catch {
                throw new Error(`参数「${name}」不是有效 JSON`)
            }

            if (
                type === 'object' &&
                (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed))
            ) {
                throw new Error(`参数「${name}」必须是 JSON 对象`)
            }

            if (type === 'array' && !Array.isArray(parsed)) {
                throw new Error(`参数「${name}」必须是 JSON 数组`)
            }

            result[name] = parsed
            continue
        }

        result[name] = value
    }

    return result
}

async function handleExecuteTool() {
    const tool = currentExecuteTool.value

    if (!tool) return

    if (!canInvoke.value) {
        ElMessage.warning('没有执行 MCP Tool 的权限')
        return
    }

    try {
        const argumentsData = parseArguments()

        executingToolId.value = tool.id
        executeResult.value = null
        executeError.value = ''
        executeResultVisible.value = false

        const result = await executeMCPToolApi(
            serverId.value,
            tool.id,
            { arguments: argumentsData },
        )

        executeResult.value = result
        executeResultVisible.value = true

        if (result.is_error) {
            executeError.value = '工具执行返回错误状态，请检查执行结果。'
            ElMessage.warning('工具执行完成，但返回了错误状态')
        } else {
            ElMessage.success('MCP Tool 执行成功')
        }
    } catch (error) {
        const message = error instanceof Error
            ? error.message
            : '工具执行失败'

        executeError.value = message
        executeResultVisible.value = true

        console.error('执行 MCP Tool 失败：', error)
        ElMessage.error(message)
    } finally {
        executingToolId.value = null
    }
}

async function loadData() {
    if (!Number.isInteger(serverId.value) || serverId.value <= 0) {
        ElMessage.error('无效的 MCP Server ID')
        return
    }

    loading.value = true

    try {
        const [serverResult, toolResult] = await Promise.all([
            getMCPServerDetailApi(serverId.value),
            getMCPToolListApi(serverId.value, {
                offset: 0,
                limit: 100,
            }),
        ])

        server.value = serverResult
        tools.value = toolResult.items ?? []
    } catch (error) {
        console.error('加载 MCP Tools 失败：', error)
        ElMessage.error('加载 MCP 工具列表失败')
    } finally {
        loading.value = false
    }
}

async function handleToggleTool(tool: MCPTool) {
    if (!canUpdate.value) {
        ElMessage.warning('没有修改 MCP Tool 的权限')
        return
    }

    const nextEnabled = !tool.is_enabled
    const actionText = nextEnabled ? '启用' : '禁用'

    try {
        await ElMessageBox.confirm(
            `确定${actionText}工具「${tool.title || tool.tool_name}」吗？`,
            '操作确认',
            {
                confirmButtonText: '确定',
                cancelButtonText: '取消',
                type: 'warning',
            },
        )

        updatingToolId.value = tool.id

        await updateMCPToolApi(
            serverId.value,
            tool.id,
            { is_enabled: nextEnabled },
        )

        ElMessage.success(`工具${actionText}成功`)
        await loadData()
    } catch (error) {
        if (error !== 'cancel' && error !== 'close') {
            console.error(`${actionText} MCP Tool 失败：`, error)
            ElMessage.error(`工具${actionText}失败`)
        }
    } finally {
        updatingToolId.value = null
    }
}

function showSchema(tool: MCPTool, schemaType: 'input' | 'output') {
    const isInput = schemaType === 'input'

    currentSchemaTitle.value = `${tool.title || tool.tool_name} - ${
        isInput ? '输入 Schema' : '输出 Schema'
    }`

    currentSchemaContent.value = formatJSON(
        isInput ? tool.input_schema : tool.output_schema,
    )

    schemaDialogVisible.value = true
}

function goBack() {
    router.push('/mcp/servers')
}

onMounted(loadData)
</script>

<template>
    <div class="mcp-tools-page">
        <div class="page-header">
            <div>
                <el-button link @click="goBack">
                    <el-icon><ArrowLeft /></el-icon>
                    返回 MCP Server
                </el-button>

                <h2>MCP Tool 管理</h2>

                <p class="page-description">
                    查看 MCP Server 自动发现的工具，管理工具状态和参数 Schema。
                </p>
            </div>

            <el-button :loading="loading" @click="loadData">
                <el-icon><Refresh /></el-icon>
                刷新
            </el-button>
        </div>

        <el-card v-if="server" shadow="never" class="server-card">
            <template #header>
                <div class="card-header">
                    <span>所属 MCP Server</span>
                    <el-tag
                        :type="server.connection_status === 1 ? 'success' : 'danger'"
                    >
                        {{ server.connection_status === 1 ? '已连接' : '未连接' }}
                    </el-tag>
                </div>
            </template>

            <el-descriptions :column="2" border>
                <el-descriptions-item label="Server ID">
                    {{ server.id }}
                </el-descriptions-item>

                <el-descriptions-item label="名称">
                    {{ server.name }}
                </el-descriptions-item>

                <el-descriptions-item label="Endpoint" :span="2">
                    {{ server.endpoint }}
                </el-descriptions-item>

                <el-descriptions-item label="传输协议">
                    {{ server.transport_type }}
                </el-descriptions-item>

                <el-descriptions-item label="认证方式">
                    {{ server.auth_type }}
                </el-descriptions-item>
            </el-descriptions>
        </el-card>

        <el-card shadow="never" class="tools-card">
            <template #header>
                <div class="card-header">
                    <div>
                        <span>工具列表</span>
                        <el-tag type="info" class="count-tag">
                            {{ filteredTools.length }} 个工具
                        </el-tag>
                    </div>

                    <el-input
                        v-model="searchKeyword"
                        placeholder="搜索工具名称或描述"
                        clearable
                        style="width: 260px"
                    >
                        <template #prefix>
                            <el-icon><Search /></el-icon>
                        </template>
                    </el-input>
                </div>
            </template>

            <el-table
                v-loading="loading"
                :data="filteredTools"
                row-key="id"
                stripe
                style="width: 100%"
                empty-text="暂无 MCP Tool，请先连接 Server 并同步工具"
            >
                <el-table-column prop="id" label="ID" width="75" />

                <el-table-column
                    prop="tool_name"
                    label="工具名称"
                    min-width="150"
                >
                    <template #default="{ row }">
                        <strong>{{ row.tool_name }}</strong>
                    </template>
                </el-table-column>

                <el-table-column
                    prop="title"
                    label="显示名称"
                    min-width="130"
                />

                <el-table-column
                    prop="description"
                    label="工具描述"
                    min-width="220"
                    show-overflow-tooltip
                />

                <el-table-column label="状态" width="100">
                    <template #default="{ row }">
                        <el-tag :type="row.is_enabled ? 'success' : 'info'">
                            {{ row.is_enabled ? '已启用' : '已禁用' }}
                        </el-tag>
                    </template>
                </el-table-column>

                <el-table-column label="Schema" width="160">
                    <template #default="{ row }">
                        <el-button
                            link
                            type="primary"
                            @click="showSchema(row, 'input')"
                        >
                            输入参数
                        </el-button>

                        <el-button
                            link
                            type="primary"
                            @click="showSchema(row, 'output')"
                        >
                            输出结构
                        </el-button>
                    </template>
                </el-table-column>

                <el-table-column
                    prop="discovered_at"
                    label="发现时间"
                    min-width="170"
                >
                    <template #default="{ row }">
                        {{ formatDate(row.discovered_at) }}
                    </template>
                </el-table-column>

                <el-table-column label="操作" width="190" fixed="right">
                    <template #default="{ row }">
                        <el-button
                            v-if="canInvoke && row.is_enabled"
                            link
                            type="primary"
                            @click="openExecuteDialog(row)"
                        >
                            在线执行
                        </el-button>

                        <el-button
                            v-if="canUpdate"
                            link
                            :type="row.is_enabled ? 'danger' : 'success'"
                            :loading="updatingToolId === row.id"
                            @click="handleToggleTool(row)"
                        >
                            {{ row.is_enabled ? '禁用' : '启用' }}
                        </el-button>

                        <el-tag
                            v-if="!canInvoke && !canUpdate"
                            type="info"
                            size="small"
                        >
                            只读
                        </el-tag>
                    </template>
                </el-table-column>
            </el-table>
        </el-card>

        <!-- Schema 查看弹窗 -->
        <el-dialog
            v-model="schemaDialogVisible"
            :title="currentSchemaTitle"
            width="720px"
            destroy-on-close
        >
            <pre class="schema-content">{{ currentSchemaContent }}</pre>

            <template #footer>
                <el-button @click="schemaDialogVisible = false">
                    关闭
                </el-button>
            </template>
        </el-dialog>

        <!-- Tool 在线执行弹窗 -->
        <el-dialog
            v-model="executeDialogVisible"
            :title="`在线执行 - ${currentExecuteTool?.title || currentExecuteTool?.tool_name || ''}`"
            width="680px"
            destroy-on-close
        >
            <div v-if="currentExecuteTool">
                <el-alert
                    :title="currentExecuteTool.description || '请输入工具执行参数'"
                    type="info"
                    :closable="false"
                    show-icon
                    class="execute-description"
                />

                <el-form
                    ref="executeFormRef"
                    label-position="top"
                    class="execute-form"
                >
                    <template v-if="parameterDefinitions.length">
                        <el-form-item
                            v-for="parameter in parameterDefinitions"
                            :key="parameter.name"
                            :label="`${parameter.name}${parameter.required ? ' *' : ''}`"
                        >
                            <div class="parameter-description">
                                {{ parameter.schema.description || '暂无参数说明' }}
                            </div>

                            <el-select
                                v-if="getParameterType(parameter.schema) === 'enum'"
                                v-model="executeArguments[parameter.name]"
                                placeholder="请选择"
                                style="width: 100%"
                                clearable
                            >
                                <el-option
                                    v-for="option in parameter.schema.enum"
                                    :key="String(option)"
                                    :label="String(option)"
                                    :value="option"
                                />
                            </el-select>

                            <el-switch
                                v-else-if="parameter.schema.type === 'boolean'"
                                v-model="executeArguments[parameter.name]"
                            />

                            <el-input-number
                                v-else-if="
                                    parameter.schema.type === 'number' ||
                                    parameter.schema.type === 'integer'
                                "
                                v-model="executeArguments[parameter.name]"
                                :precision="parameter.schema.type === 'integer' ? 0 : undefined"
                                controls-position="right"
                                style="width: 100%"
                            />

                            <el-input
                                v-else-if="
                                    parameter.schema.type === 'object' ||
                                    parameter.schema.type === 'array'
                                "
                                v-model="executeArguments[parameter.name] as string"
                                type="textarea"
                                :rows="5"
                                :placeholder="getParameterPlaceholder(parameter.schema)"
                            />

                            <el-input
                                v-else
                                v-model="executeArguments[parameter.name] as string"
                                :placeholder="getParameterPlaceholder(parameter.schema)"
                                clearable
                            />
                        </el-form-item>
                    </template>

                    <el-empty
                        v-else
                        description="该工具不需要输入参数"
                        :image-size="80"
                    />
                </el-form>

                <div v-if="executeResultVisible" class="execute-result">
                    <el-divider content-position="left">
                        执行结果
                    </el-divider>

                    <el-alert
                        v-if="executeError"
                        :title="executeError"
                        type="error"
                        :closable="false"
                        show-icon
                    />

                    <pre class="result-content">{{ formatJSON(executeResult) }}</pre>
                </div>
            </div>

            <template #footer>
                <el-button @click="executeDialogVisible = false">
                    关闭
                </el-button>

                <el-button
                    type="primary"
                    :loading="executingToolId === currentExecuteTool?.id"
                    :disabled="!canInvoke"
                    @click="handleExecuteTool"
                >
                    执行工具
                </el-button>
            </template>
        </el-dialog>
    </div>
</template>

<style scoped>
.mcp-tools-page {
    display: flex;
    flex-direction: column;
    gap: 20px;
}

.page-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 16px;
}

.page-header h2 {
    margin: 12px 0 6px;
    font-size: 22px;
    font-weight: 600;
}

.page-description {
    margin: 0;
    color: var(--el-text-color-secondary);
    font-size: 13px;
}

.server-card,
.tools-card {
    width: 100%;
}

.card-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    font-weight: 600;
}

.count-tag {
    margin-left: 10px;
}

.schema-content,
.result-content {
    max-height: 420px;
    overflow: auto;
    padding: 16px;
    border-radius: 6px;
    background: var(--el-fill-color-light);
    color: var(--el-text-color-primary);
    font-size: 13px;
    line-height: 1.6;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
}

.execute-description {
    margin-bottom: 20px;
}

.execute-form {
    max-height: 420px;
    overflow-y: auto;
    padding: 0 4px;
}

.parameter-description {
    width: 100%;
    margin-bottom: 8px;
    color: var(--el-text-color-secondary);
    font-size: 12px;
}

.execute-form :deep(.el-form-item) {
    margin-bottom: 20px;
}

.execute-result {
    margin-top: 20px;
}

@media (max-width: 768px) {
    .page-header,
    .card-header {
        flex-direction: column;
        align-items: stretch;
    }

    .card-header :deep(.el-input) {
        width: 100% !important;
    }
}
</style>
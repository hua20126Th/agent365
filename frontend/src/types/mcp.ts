
/**
 * Agent 365 MCP Tool Center 类型定义
 * 与 backend/internal/mcp/model.go 保持一致。
 */

// =========================
// 状态常量
// =========================

export const MCP_SERVER_STATUS = {
    DISABLED: 0,
    ENABLED: 1,
} as const

export const MCP_CONNECTION_STATUS = {
    UNTESTED: 0,
    CONNECTED: 1,
    ERROR: 2,
} as const

export type MCPServerStatus =
    (typeof MCP_SERVER_STATUS)[keyof typeof MCP_SERVER_STATUS]

export type MCPConnectionStatus =
    (typeof MCP_CONNECTION_STATUS)[keyof typeof MCP_CONNECTION_STATUS]

export type MCPTransportType = 'streamable_http'

export type MCPAuthType = 'none' | 'bearer' | 'api_key'

// =========================
// JSON Schema
// =========================

export interface MCPJsonSchema {
    type?: string
    title?: string
    description?: string
    properties?: Record<string, MCPJsonSchema>
    required?: string[]
    items?: MCPJsonSchema
    enum?: unknown[]
    default?: unknown
    format?: string
    additionalProperties?: boolean | MCPJsonSchema
    [key: string]: unknown
}

// =========================
// MCP Server
// =========================

export interface MCPServer {
    id: number
    tenant_id: number
    name: string
    description: string
    transport_type: string
    endpoint: string
    auth_type: string
    connection_config: Record<string, unknown> | null
    status: MCPServerStatus
    connection_status: MCPConnectionStatus
    last_connected_at: string | null
    last_error: string
    created_by: number
    created_at: string
    updated_at: string
}

export interface CreateMCPServerRequest {
    name: string
    description?: string
    transport_type: MCPTransportType
    endpoint: string
    auth_type: MCPAuthType
    connection_config?: Record<string, unknown>
    credentials?: string
}

export interface UpdateMCPServerRequest {
    name?: string
    description?: string
    endpoint?: string
    auth_type?: MCPAuthType
    connection_config?: Record<string, unknown>
    credentials?: string
    status?: MCPServerStatus
}

// =========================
// MCP Tool
// =========================

export interface MCPTool {
    id: number
    tenant_id: number
    server_id: number
    tool_name: string
    title: string
    description: string
    input_schema: MCPJsonSchema
    output_schema: MCPJsonSchema | null
    annotations: Record<string, unknown> | null
    is_enabled: boolean
    discovered_at: string | null
    created_at: string
    updated_at: string
}

export interface CreateMCPToolRequest {
    tool_name: string
    title?: string
    description?: string
    input_schema: MCPJsonSchema
    output_schema?: MCPJsonSchema
    annotations?: Record<string, unknown>
}

export interface UpdateMCPToolRequest {
    title?: string
    description?: string
    is_enabled?: boolean
}

// =========================
// 分页
// =========================

export interface MCPPaginationParams {
    offset?: number
    limit?: number
}

export interface MCPPaginationResult<T> {
    items: T[]
    offset: number
    limit: number
    total: number
}

// =========================
// Server 连接与同步
// =========================

export interface MCPToolSyncResult {
    created: number
    updated: number
    unchanged: number
    removed: number
}

export interface MCPConnectServerResult {
    server: MCPServer
    sync: MCPToolSyncResult
}

// =========================
// Tool 执行
// =========================

export interface MCPExecuteToolRequest {
    arguments: Record<string, unknown>
}

export interface MCPToolContentItem {
    type: string
    text?: string
    data?: string
    mimeType?: string
    [key: string]: unknown
}

export interface MCPExecuteToolResult {
    content: MCPToolContentItem[] | unknown
    structured_content?: Record<string, unknown> | unknown[]
    is_error: boolean
}

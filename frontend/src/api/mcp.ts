
import request from './request'

import type {
    CreateMCPServerRequest,
    UpdateMCPServerRequest,
    MCPServer,
    MCPPaginationParams,
    MCPPaginationResult,
    MCPConnectServerResult,
    CreateMCPToolRequest,
    UpdateMCPToolRequest,
    MCPTool,
    MCPExecuteToolRequest,
    MCPExecuteToolResult,
    MCPExecutionQuery,
    MCPExecutionListResult,
} from '@/types/mcp'

// =========================
// MCP Server
// =========================

/** 创建 MCP Server */
export function createMCPServerApi(
    data: CreateMCPServerRequest,
) {
    return request.post<MCPServer>('/mcp/servers', data)
}

/** 获取 MCP Server 列表 */
export function getMCPServerListApi(
    params?: MCPPaginationParams,
) {
    return request.get<MCPPaginationResult<MCPServer>>(
        '/mcp/servers',
        { params },
    )
}

/** 获取 MCP Server 详情 */
export function getMCPServerDetailApi(
    serverId: number,
) {
    return request.get<MCPServer>(
        `/mcp/servers/${serverId}`,
    )
}

/** 更新 MCP Server */
export function updateMCPServerApi(
    serverId: number,
    data: UpdateMCPServerRequest,
) {
    return request.put<MCPServer>(
        `/mcp/servers/${serverId}`,
        data,
    )
}

/** 删除 MCP Server */
export function deleteMCPServerApi(
    serverId: number,
) {
    return request.delete<void>(
        `/mcp/servers/${serverId}`,
    )
}

/** 连接 MCP Server 并同步远端 Tools */
export function connectMCPServerApi(
    serverId: number,
) {
    return request.post<MCPConnectServerResult>(
        `/mcp/servers/${serverId}/connect`,
    )
}

// =========================
// MCP Tool
// =========================

/** 创建 MCP Tool */
export function createMCPToolApi(
    serverId: number,
    data: CreateMCPToolRequest,
) {
    return request.post<MCPTool>(
        `/mcp/servers/${serverId}/tools`,
        data,
    )
}

/** 获取 MCP Tool 列表 */
export function getMCPToolListApi(
    serverId: number,
    params?: MCPPaginationParams,
) {
    return request.get<MCPPaginationResult<MCPTool>>(
        `/mcp/servers/${serverId}/tools`,
        { params },
    )
}

/** 获取 MCP Tool 详情 */
export function getMCPToolDetailApi(
    serverId: number,
    toolId: number,
) {
    return request.get<MCPTool>(
        `/mcp/servers/${serverId}/tools/${toolId}`,
    )
}

/** 更新 MCP Tool */
export function updateMCPToolApi(
    serverId: number,
    toolId: number,
    data: UpdateMCPToolRequest,
) {
    return request.put<MCPTool>(
        `/mcp/servers/${serverId}/tools/${toolId}`,
        data,
    )
}

/** 删除 MCP Tool */
export function deleteMCPToolApi(
    serverId: number,
    toolId: number,
) {
    return request.delete<void>(
        `/mcp/servers/${serverId}/tools/${toolId}`,
    )
}

/** 执行 MCP Tool */
export function executeMCPToolApi(
    serverId: number,
    toolId: number,
    data: MCPExecuteToolRequest,
) {
    return request.post<MCPExecuteToolResult>(
        `/mcp/servers/${serverId}/tools/${toolId}/execute`,
        data,
    )
}

// =========================
// MCP Tool 执行审计历史
// =========================

/** 获取 MCP Tool 执行审计历史 */
export function getMCPExecutionListApi(
    params?: MCPExecutionQuery,
) {
    return request.get<MCPExecutionListResult>(
        '/mcp/executions',
        { params },
    )
}

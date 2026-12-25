
-- Agent 365
-- Migration: 010_mcp_permissions
-- MCP Server / Tool RBAC permissions

INSERT IGNORE INTO sys_permissions
    (name, code, resource, action, description)
VALUES
    ('MCP 服务创建', 'mcp:server:create', 'mcp_server', 'create', '创建 MCP Server'),
    ('MCP 服务查询', 'mcp:server:read', 'mcp_server', 'read', '查询 MCP Server'),
    ('MCP 服务更新', 'mcp:server:update', 'mcp_server', 'update', '更新 MCP Server'),
    ('MCP 服务删除', 'mcp:server:delete', 'mcp_server', 'delete', '删除 MCP Server'),
    ('MCP 工具创建', 'mcp:tool:create', 'mcp_tool', 'create', '创建 MCP Tool'),
    ('MCP 工具查询', 'mcp:tool:read', 'mcp_tool', 'read', '查询 MCP Tool'),
    ('MCP 工具更新', 'mcp:tool:update', 'mcp_tool', 'update', '更新 MCP Tool'),
    ('MCP 工具删除', 'mcp:tool:delete', 'mcp_tool', 'delete', '删除 MCP Tool');

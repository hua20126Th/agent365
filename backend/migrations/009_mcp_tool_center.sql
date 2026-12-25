
-- Agent 365
-- Migration: 009_mcp_tool_center
-- MCP Server / Tool Center

-- =========================================================
-- 1. MCP Server 配置表
-- =========================================================

CREATE TABLE IF NOT EXISTS mcp_servers (
                                           id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
                                           tenant_id BIGINT UNSIGNED NOT NULL,

                                           name VARCHAR(100) NOT NULL,
    description VARCHAR(500) NOT NULL DEFAULT '',

    -- 第一版先支持 Streamable HTTP
    transport_type VARCHAR(40) NOT NULL DEFAULT 'streamable_http',

    -- MCP Server 地址
    endpoint VARCHAR(1000) NOT NULL,

    -- none / bearer / api_key
    auth_type VARCHAR(30) NOT NULL DEFAULT 'none',

    -- 非敏感连接配置
    connection_config JSON NULL,

    -- AES-GCM 加密后的认证凭据
    encrypted_credentials TEXT NULL,

    -- 管理状态：0 停用，1 启用
    status TINYINT NOT NULL DEFAULT 0,

    -- 连接状态：0 未测试，1 正常，2 异常
    connection_status TINYINT NOT NULL DEFAULT 0,

    last_connected_at DATETIME(3) NULL,
    last_error VARCHAR(1000) NULL,

    created_by BIGINT UNSIGNED NOT NULL DEFAULT 0,

    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
    ON UPDATE CURRENT_TIMESTAMP(3),
    deleted_at DATETIME(3) NULL,

    -- 软删除后允许重新使用名称
    active_name VARCHAR(100)
    GENERATED ALWAYS AS (
                            CASE WHEN deleted_at IS NULL THEN name ELSE NULL END
                        ) STORED,

    PRIMARY KEY (id),

    UNIQUE KEY uk_mcp_server_tenant_active_name (
                                                    tenant_id,
                                                    active_name
                                                ),

    -- 用于多租户复合外键
    UNIQUE KEY uk_mcp_server_tenant_id (
                                           tenant_id,
                                           id
                                       ),

    KEY idx_mcp_server_tenant_id (tenant_id),
    KEY idx_mcp_server_status (tenant_id, status),
    KEY idx_mcp_server_deleted_at (deleted_at)

    ) ENGINE=InnoDB
    DEFAULT CHARSET=utf8mb4
    COLLATE=utf8mb4_unicode_ci;


-- =========================================================
-- 2. MCP Tool 元数据表
-- =========================================================

CREATE TABLE IF NOT EXISTS mcp_tools (
                                         id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
                                         tenant_id BIGINT UNSIGNED NOT NULL,
                                         server_id BIGINT UNSIGNED NOT NULL,

    -- MCP Server 暴露的工具名称
                                         tool_name VARCHAR(150) NOT NULL,

    -- 展示名称
    title VARCHAR(200) NOT NULL DEFAULT '',

    description TEXT NULL,

    -- 工具输入参数 JSON Schema
    input_schema JSON NOT NULL,

    -- 工具输出 Schema（可选）
    output_schema JSON NULL,

    -- 工具附加元数据
    annotations JSON NULL,

    -- 0 禁用，1 启用
    is_enabled TINYINT(1) NOT NULL DEFAULT 0,

    -- 最近一次发现时间
    discovered_at DATETIME(3) NULL,

    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
    ON UPDATE CURRENT_TIMESTAMP(3),
    deleted_at DATETIME(3) NULL,

    -- 软删除后允许重新发现同名工具
    active_tool_name VARCHAR(150)
    GENERATED ALWAYS AS (
                            CASE WHEN deleted_at IS NULL THEN tool_name ELSE NULL END
                        ) STORED,

    PRIMARY KEY (id),

    UNIQUE KEY uk_mcp_tool_tenant_server_name (
                                                  tenant_id,
                                                  server_id,
                                                  active_tool_name
                                              ),

    KEY idx_mcp_tool_tenant_id (tenant_id),
    KEY idx_mcp_tool_server_id (tenant_id, server_id),
    KEY idx_mcp_tool_enabled (
                                 tenant_id,
                                 server_id,
                                 is_enabled
                             ),
    KEY idx_mcp_tool_deleted_at (deleted_at),

    -- 保证 Tool 所属 Server 与租户一致
    CONSTRAINT fk_mcp_tool_server
    FOREIGN KEY (tenant_id, server_id)
    REFERENCES mcp_servers (tenant_id, id)
    ON UPDATE RESTRICT
    ON DELETE RESTRICT

    ) ENGINE=InnoDB
    DEFAULT CHARSET=utf8mb4
    COLLATE=utf8mb4_unicode_ci;


-- =========================================================
-- 3. 注册 MCP Server 权限
-- =========================================================

INSERT IGNORE INTO sys_permissions
(name, code, resource, action, description)
VALUES
('MCP服务创建', 'mcp:server:create', 'mcp:server', 'create', '创建MCP服务配置'),
('MCP服务查看', 'mcp:server:read', 'mcp:server', 'read', '查看MCP服务配置'),
('MCP服务修改', 'mcp:server:update', 'mcp:server', 'update', '修改MCP服务配置'),
('MCP服务删除', 'mcp:server:delete', 'mcp:server', 'delete', '删除MCP服务配置'),
('MCP服务连接测试', 'mcp:server:connect', 'mcp:server', 'connect', '测试MCP服务连接'),

('MCP工具查看', 'mcp:tool:read', 'mcp:tool', 'read', '查看MCP工具元数据'),
('MCP工具修改', 'mcp:tool:update', 'mcp:tool', 'update', '修改MCP工具启用状态'),
('MCP工具调用', 'mcp:tool:invoke', 'mcp:tool', 'invoke', '调用MCP工具');

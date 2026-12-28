
-- Agent 365
-- Migration: 011_mcp_execution_logs
-- MCP Tool execution audit logs

-- =========================================================
-- 1. MCP Tool 执行审计记录表
-- =========================================================

CREATE TABLE IF NOT EXISTS mcp_tool_execution_logs (
                                                       id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,

    -- 租户与执行人
                                                       tenant_id BIGINT UNSIGNED NOT NULL,
                                                       user_id BIGINT UNSIGNED NOT NULL,

    -- MCP Server 快照
                                                       server_id BIGINT UNSIGNED NOT NULL,
                                                       server_name VARCHAR(100) NOT NULL DEFAULT '',

    -- MCP Tool 快照
    tool_id BIGINT UNSIGNED NOT NULL,
    tool_name VARCHAR(150) NOT NULL DEFAULT '',

    -- 执行状态：
    -- 1 成功，2 失败，3 超时
    status TINYINT UNSIGNED NOT NULL,

    -- 执行耗时，单位毫秒
    duration_ms BIGINT UNSIGNED NOT NULL DEFAULT 0,

    -- 脱敏后的错误摘要，不保存完整参数和结果
    error_message VARCHAR(1000) NOT NULL DEFAULT '',

    -- 执行完成时间
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),

    -- 按租户和用户查询执行历史
    KEY idx_mcp_execution_tenant_user (
                                          tenant_id,
                                          user_id,
                                          created_at
                                      ),

    -- 按 Server 查询执行历史
    KEY idx_mcp_execution_server (
                                     tenant_id,
                                     server_id,
                                     created_at
                                 ),

    -- 按 Tool 查询执行历史
    KEY idx_mcp_execution_tool (
                                   tenant_id,
                                   tool_id,
                                   created_at
                               ),

    -- 按执行状态筛选
    KEY idx_mcp_execution_status (
                                     tenant_id,
                                     status,
                                     created_at
                                 )

    ) ENGINE=InnoDB
    DEFAULT CHARSET=utf8mb4
    COLLATE=utf8mb4_unicode_ci;


-- =========================================================
-- 2. 注册 MCP 执行历史查询权限
-- =========================================================

INSERT IGNORE INTO sys_permissions
    (name, code, resource, action, description)
VALUES
    (
        'MCP 执行历史查看',
        'mcp:execution:read',
        'mcp_execution',
        'read',
        '查看 MCP Tool 执行审计记录'
    );

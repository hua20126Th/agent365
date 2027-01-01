
-- ============================================================
-- Agent 365
-- Migration: 012_agent_core
-- Description: Agent Core Tables, Versioning, Release,
--              Session, Execution, Harness and RBAC
--
-- Prerequisites:
--   003_identity.sql
--   004_rbac.sql
--   005_model_center.sql
--   009_mcp_tool_center.sql
--   010_mcp_permissions.sql
--   011_mcp_execution_logs.sql
--
-- MySQL 8.0+
-- Engine: InnoDB
-- Charset: utf8mb4
-- Collation: utf8mb4_unicode_ci
--
-- IMPORTANT:
--   1. Back up database before applying.
--   2. Do not run this migration more than once without
--      checking the existing schema.
--   3. Existing tables are not modified by this migration.
-- ============================================================

SET NAMES utf8mb4;

-- ============================================================
-- 1. agents
-- Agent main entity
-- ============================================================

CREATE TABLE IF NOT EXISTS agents (
                                      id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
                                      tenant_id BIGINT UNSIGNED NOT NULL,

                                      name VARCHAR(150) NOT NULL,
    description VARCHAR(1000) NOT NULL DEFAULT '',
    avatar VARCHAR(500) NOT NULL DEFAULT '',

    status TINYINT UNSIGNED NOT NULL DEFAULT 1
    COMMENT '1 enabled, 0 disabled',

    current_draft_version_id BIGINT UNSIGNED NULL
    COMMENT 'Current draft version pointer',

    published_version_id BIGINT UNSIGNED NULL
    COMMENT 'Latest published version pointer',

    created_by BIGINT UNSIGNED NOT NULL,
    updated_by BIGINT UNSIGNED NOT NULL,

    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
    ON UPDATE CURRENT_TIMESTAMP(3),

    deleted_at DATETIME(3) NULL,

    PRIMARY KEY (id),

    UNIQUE KEY uk_agents_tenant_id (
                                       tenant_id,
                                       id
                                   ),

    KEY idx_agents_tenant_status (
                                     tenant_id,
                                     status
                                 ),

    KEY idx_agents_tenant_created (
                                      tenant_id,
                                      created_at
                                  ),

    KEY idx_agents_deleted_at (
                                  deleted_at
                              )

    ) ENGINE=InnoDB
    DEFAULT CHARSET=utf8mb4
    COLLATE=utf8mb4_unicode_ci;


-- ============================================================
-- 2. agent_versions
-- Agent configuration versions
--
-- status:
--   0 draft
--   1 published
--   2 archived
--
-- version_no:
--   NULL for draft
--   1, 2, 3... for published versions
--
-- Harness configuration is stored in config_snapshot.
-- ============================================================

CREATE TABLE IF NOT EXISTS agent_versions (
                                              id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
                                              tenant_id BIGINT UNSIGNED NOT NULL,
                                              agent_id BIGINT UNSIGNED NOT NULL,

                                              version_no INT UNSIGNED NULL,

                                              status TINYINT UNSIGNED NOT NULL DEFAULT 0
                                              COMMENT '0 draft, 1 published, 2 archived',

                                              model_id BIGINT UNSIGNED NOT NULL
                                              COMMENT 'Reference to llm_models.id',

                                              system_prompt LONGTEXT NOT NULL,

                                              temperature DECIMAL(5,2) NOT NULL DEFAULT 0.70,

    max_tokens INT UNSIGNED NOT NULL DEFAULT 4096,

    max_iterations SMALLINT UNSIGNED NOT NULL DEFAULT 8
    COMMENT 'Harness maximum execution iterations',

    timeout_seconds INT UNSIGNED NOT NULL DEFAULT 120
    COMMENT 'Maximum execution duration',

    config_snapshot JSON NOT NULL
    COMMENT 'Complete immutable configuration snapshot after publishing',

    published_at DATETIME(3) NULL,

    created_by BIGINT UNSIGNED NOT NULL,

    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
    ON UPDATE CURRENT_TIMESTAMP(3),

    -- Only draft versions produce a non-NULL value.
    -- Unique index ensures one draft per Agent.
    draft_agent_id BIGINT UNSIGNED
    GENERATED ALWAYS AS (
                            CASE
                            WHEN status = 0 THEN agent_id
                            ELSE NULL
                            END
                        ) STORED,

    PRIMARY KEY (id),

    UNIQUE KEY uk_agent_versions_tenant_id (
                                               tenant_id,
                                               id
                                           ),

    UNIQUE KEY uk_agent_versions_tenant_agent_id (
                                                     tenant_id,
                                                     agent_id,
                                                     id
                                                 ),

    UNIQUE KEY uk_agent_versions_version_no (
                                                tenant_id,
                                                agent_id,
                                                version_no
                                            ),

    UNIQUE KEY uk_agent_versions_single_draft (
                                                  tenant_id,
                                                  draft_agent_id
                                              ),

    KEY idx_agent_versions_agent_status (
                                            tenant_id,
                                            agent_id,
                                            status
                                        ),

    KEY idx_agent_versions_created (
                                       tenant_id,
                                       created_at
                                   ),

    CONSTRAINT fk_agent_versions_agent
    FOREIGN KEY (tenant_id, agent_id)
    REFERENCES agents (tenant_id, id)
    ON UPDATE RESTRICT
    ON DELETE RESTRICT

    ) ENGINE=InnoDB
    DEFAULT CHARSET=utf8mb4
    COLLATE=utf8mb4_unicode_ci;


-- ============================================================
-- 3. agent_version_knowledge_bindings
-- Knowledge Base bindings for Agent versions
--
-- knowledge_base_id is validated by Service because
-- knowledge_bases currently does not expose a suitable
-- tenant_id + id unique key for this composite FK.
-- ============================================================

CREATE TABLE IF NOT EXISTS agent_version_knowledge_bindings (
                                                                id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,

                                                                tenant_id BIGINT UNSIGNED NOT NULL,
                                                                version_id BIGINT UNSIGNED NOT NULL,

                                                                knowledge_base_id BIGINT UNSIGNED NOT NULL,

                                                                created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),

    UNIQUE KEY uk_agent_version_knowledge (
                                              tenant_id,
                                              version_id,
                                              knowledge_base_id
                                          ),

    KEY idx_agent_knowledge_kb (
                                   tenant_id,
                                   knowledge_base_id
                               ),

    CONSTRAINT fk_agent_knowledge_version
    FOREIGN KEY (tenant_id, version_id)
    REFERENCES agent_versions (tenant_id, id)
    ON UPDATE RESTRICT
    ON DELETE RESTRICT

    ) ENGINE=InnoDB
    DEFAULT CHARSET=utf8mb4
    COLLATE=utf8mb4_unicode_ci;


-- ============================================================
-- 4. agent_version_tool_bindings
-- MCP Tool bindings for Agent versions
--
-- server_id and tool_id are validated by MCP Service.
-- No cross-module FK is added because mcp_tools currently
-- does not have the required tenant_id + id unique key.
-- ============================================================

CREATE TABLE IF NOT EXISTS agent_version_tool_bindings (
                                                           id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,

                                                           tenant_id BIGINT UNSIGNED NOT NULL,
                                                           version_id BIGINT UNSIGNED NOT NULL,

                                                           server_id BIGINT UNSIGNED NOT NULL,
                                                           tool_id BIGINT UNSIGNED NOT NULL,

                                                           tool_name VARCHAR(150) NOT NULL,

    tool_policy JSON NULL
    COMMENT 'Per-tool execution policy',

    is_enabled TINYINT UNSIGNED NOT NULL DEFAULT 1
    COMMENT '1 enabled, 0 disabled',

    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
    ON UPDATE CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),

    UNIQUE KEY uk_agent_version_tool (
                                         tenant_id,
                                         version_id,
                                         tool_id
                                     ),

    KEY idx_agent_tool_server (
                                  tenant_id,
                                  server_id
                              ),

    KEY idx_agent_tool_tool (
                                tenant_id,
                                tool_id
                            ),

    KEY idx_agent_tool_enabled (
                                   tenant_id,
                                   version_id,
                                   is_enabled
                               ),

    CONSTRAINT fk_agent_tool_version
    FOREIGN KEY (tenant_id, version_id)
    REFERENCES agent_versions (tenant_id, id)
    ON UPDATE RESTRICT
    ON DELETE RESTRICT

    ) ENGINE=InnoDB
    DEFAULT CHARSET=utf8mb4
    COLLATE=utf8mb4_unicode_ci;


-- ============================================================
-- 5. agent_releases
-- Agent release history and environment pointers
--
-- status:
--   0 inactive
--   1 active
--
-- First release environment: production
--
-- Only active releases generate active_agent_id.
-- Unique index ensures one active release per
-- tenant + environment + agent.
-- ============================================================

CREATE TABLE IF NOT EXISTS agent_releases (
                                              id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,

                                              tenant_id BIGINT UNSIGNED NOT NULL,
                                              agent_id BIGINT UNSIGNED NOT NULL,
                                              version_id BIGINT UNSIGNED NOT NULL,

                                              environment VARCHAR(50) NOT NULL DEFAULT 'production',

    status TINYINT UNSIGNED NOT NULL DEFAULT 1
    COMMENT '0 inactive, 1 active',

    traffic_percent DECIMAL(5,2) NOT NULL DEFAULT 100.00,

    released_by BIGINT UNSIGNED NOT NULL,

    released_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    rollback_from_release_id BIGINT UNSIGNED NULL,

    active_agent_id BIGINT UNSIGNED
    GENERATED ALWAYS AS (
                            CASE
                            WHEN status = 1 THEN agent_id
                            ELSE NULL
                            END
                        ) STORED,

    PRIMARY KEY (id),

    UNIQUE KEY uk_agent_releases_tenant_id (
                                               tenant_id,
                                               id
                                           ),

    UNIQUE KEY uk_agent_releases_binding (
                                             tenant_id,
                                             agent_id,
                                             version_id,
                                             id
                                         ),

    UNIQUE KEY uk_agent_active_release (
                                           tenant_id,
                                           environment,
                                           active_agent_id
                                       ),

    KEY idx_agent_releases_agent (
                                     tenant_id,
                                     agent_id,
                                     released_at
                                 ),

    KEY idx_agent_releases_version (
                                       tenant_id,
                                       version_id
                                   ),

    KEY idx_agent_releases_status (
                                      tenant_id,
                                      status,
                                      environment
                                  ),

    KEY idx_agent_releases_rollback (
                                        tenant_id,
                                        rollback_from_release_id
                                    ),

    CONSTRAINT fk_agent_releases_agent
    FOREIGN KEY (tenant_id, agent_id)
    REFERENCES agents (tenant_id, id)
    ON UPDATE RESTRICT
    ON DELETE RESTRICT,

    CONSTRAINT fk_agent_releases_version
    FOREIGN KEY (tenant_id, agent_id, version_id)
    REFERENCES agent_versions (tenant_id, agent_id, id)
    ON UPDATE RESTRICT
    ON DELETE RESTRICT,

    CONSTRAINT fk_agent_releases_rollback
    FOREIGN KEY (tenant_id, rollback_from_release_id)
    REFERENCES agent_releases (tenant_id, id)
    ON UPDATE RESTRICT
    ON DELETE RESTRICT

    ) ENGINE=InnoDB
    DEFAULT CHARSET=utf8mb4
    COLLATE=utf8mb4_unicode_ci;


-- ============================================================
-- 6. agent_sessions
-- User sessions bound to a fixed Agent Version and Release
-- ============================================================

CREATE TABLE IF NOT EXISTS agent_sessions (
                                              id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,

                                              tenant_id BIGINT UNSIGNED NOT NULL,
                                              user_id BIGINT UNSIGNED NOT NULL,

                                              agent_id BIGINT UNSIGNED NOT NULL,
                                              version_id BIGINT UNSIGNED NOT NULL,
                                              release_id BIGINT UNSIGNED NOT NULL,

                                              title VARCHAR(200) NOT NULL DEFAULT '新对话',

    status TINYINT UNSIGNED NOT NULL DEFAULT 1
    COMMENT '0 closed, 1 active',

    last_message_at DATETIME(3) NULL,

    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
    ON UPDATE CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),

    UNIQUE KEY uk_agent_sessions_tenant_id (
                                               tenant_id,
                                               id
                                           ),

    UNIQUE KEY uk_agent_session_binding (
                                            tenant_id,
                                            id,
                                            agent_id,
                                            version_id,
                                            release_id
                                        ),

    KEY idx_agent_sessions_user (
                                    tenant_id,
                                    user_id,
                                    updated_at
                                ),

    KEY idx_agent_sessions_agent (
                                     tenant_id,
                                     agent_id,
                                     updated_at
                                 ),

    KEY idx_agent_sessions_release (
                                       tenant_id,
                                       release_id
                                   ),

    KEY idx_agent_sessions_status (
                                      tenant_id,
                                      status
                                  ),

    CONSTRAINT fk_agent_sessions_agent
    FOREIGN KEY (tenant_id, agent_id)
    REFERENCES agents (tenant_id, id)
    ON UPDATE RESTRICT
    ON DELETE RESTRICT,

    CONSTRAINT fk_agent_sessions_release
    FOREIGN KEY (tenant_id, agent_id, version_id, release_id)
    REFERENCES agent_releases (tenant_id, agent_id, version_id, id)
    ON UPDATE RESTRICT
    ON DELETE RESTRICT

    ) ENGINE=InnoDB
    DEFAULT CHARSET=utf8mb4
    COLLATE=utf8mb4_unicode_ci;


-- ============================================================
-- 7. agent_executions
-- One execution represents one task run
-- ============================================================

CREATE TABLE IF NOT EXISTS agent_executions (
                                                id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,

                                                tenant_id BIGINT UNSIGNED NOT NULL,

                                                session_id BIGINT UNSIGNED NOT NULL,

                                                agent_id BIGINT UNSIGNED NOT NULL,
                                                version_id BIGINT UNSIGNED NOT NULL,
                                                release_id BIGINT UNSIGNED NOT NULL,

                                                user_id BIGINT UNSIGNED NOT NULL,

                                                status TINYINT UNSIGNED NOT NULL DEFAULT 0
                                                COMMENT '0 running, 1 succeeded, 2 failed, 3 timeout, 4 cancelled',

                                                input LONGTEXT NOT NULL,
                                                output LONGTEXT NULL,

                                                input_tokens BIGINT UNSIGNED NOT NULL DEFAULT 0,
                                                output_tokens BIGINT UNSIGNED NOT NULL DEFAULT 0,
                                                total_tokens BIGINT UNSIGNED NOT NULL DEFAULT 0,

                                                started_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    finished_at DATETIME(3) NULL,

    duration_ms BIGINT UNSIGNED NOT NULL DEFAULT 0,

    error_code VARCHAR(100) NOT NULL DEFAULT '',
    error_message VARCHAR(1000) NOT NULL DEFAULT '',

    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
    ON UPDATE CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),

    UNIQUE KEY uk_agent_executions_tenant_id (
                                                 tenant_id,
                                                 id
                                             ),

    KEY idx_agent_executions_session_binding  (
                                                      tenant_id,
                                                      session_id,
                                                      agent_id,
                                                      version_id,
                                                      release_id
                                                  ),

    UNIQUE KEY uk_agent_execution_session_id (
                                                 tenant_id,
                                                 session_id,
                                                 id
                                             ),

    KEY idx_agent_executions_user (
                                      tenant_id,
                                      user_id,
                                      created_at
                                  ),

    KEY idx_agent_executions_agent (
                                       tenant_id,
                                       agent_id,
                                       created_at
                                   ),

    KEY idx_agent_executions_session (
                                         tenant_id,
                                         session_id,
                                         created_at
                                     ),

    KEY idx_agent_executions_status (
                                        tenant_id,
                                        status,
                                        created_at
                                    ),

    KEY idx_agent_executions_version (
                                         tenant_id,
                                         version_id
                                     ),

    CONSTRAINT fk_agent_executions_session
    FOREIGN KEY (
                    tenant_id,
                    session_id,
                    agent_id,
                    version_id,
                    release_id
                )
    REFERENCES agent_sessions (
                                  tenant_id,
                                  id,
                                  agent_id,
                                  version_id,
                                  release_id
                              )
    ON UPDATE RESTRICT
    ON DELETE RESTRICT

    ) ENGINE=InnoDB
    DEFAULT CHARSET=utf8mb4
    COLLATE=utf8mb4_unicode_ci;


-- ============================================================
-- 8. agent_messages
-- Conversation messages
--
-- execution_id may be NULL for messages not associated
-- with a specific execution.
-- metadata can contain safe structured tool-call information.
-- Do not store credentials or sensitive full tool parameters.
-- ============================================================

CREATE TABLE IF NOT EXISTS agent_messages (
                                              id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,

                                              tenant_id BIGINT UNSIGNED NOT NULL,

                                              session_id BIGINT UNSIGNED NOT NULL,
                                              execution_id BIGINT UNSIGNED NULL,

                                              role VARCHAR(30) NOT NULL
    COMMENT 'system, user, assistant, tool',

    content LONGTEXT NOT NULL,

    sequence BIGINT UNSIGNED NOT NULL,

    metadata JSON NULL,

    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),

    UNIQUE KEY uk_agent_messages_sequence (
                                              tenant_id,
                                              session_id,
                                              sequence
                                          ),

    KEY idx_agent_messages_session (
                                       tenant_id,
                                       session_id,
                                       created_at
                                   ),

    KEY idx_agent_messages_execution (
                                         tenant_id,
                                         execution_id
                                     ),

    CONSTRAINT fk_agent_messages_session
    FOREIGN KEY (tenant_id, session_id)
    REFERENCES agent_sessions (tenant_id, id)
    ON UPDATE RESTRICT
    ON DELETE RESTRICT,

    CONSTRAINT fk_agent_messages_execution
    FOREIGN KEY (tenant_id, session_id, execution_id)
    REFERENCES agent_executions (tenant_id, session_id, id)
    ON UPDATE RESTRICT
    ON DELETE RESTRICT

    ) ENGINE=InnoDB
    DEFAULT CHARSET=utf8mb4
    COLLATE=utf8mb4_unicode_ci;


-- ============================================================
-- 9. agent_execution_steps
-- Runtime / Harness execution trace
--
-- step_type:
--   context
--   llm
--   retrieval
--   tool_call
--   final
--
-- Future extensions:
--   planner, memory, reflection
--
-- mcp_execution_log_id is a logical reference to
-- mcp_tool_execution_logs.id.
-- ============================================================

CREATE TABLE IF NOT EXISTS agent_execution_steps (
                                                     id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,

                                                     tenant_id BIGINT UNSIGNED NOT NULL,
                                                     execution_id BIGINT UNSIGNED NOT NULL,

                                                     step_number INT UNSIGNED NOT NULL,

                                                     step_type VARCHAR(32) NOT NULL,

    name VARCHAR(150) NOT NULL DEFAULT '',

    status TINYINT UNSIGNED NOT NULL DEFAULT 0
    COMMENT '0 running, 1 succeeded, 2 failed, 3 skipped',

    input_summary TEXT NULL,
    output_summary TEXT NULL,

    mcp_execution_log_id BIGINT UNSIGNED NULL
    COMMENT 'Logical reference to MCP execution audit log',

    input_tokens BIGINT UNSIGNED NOT NULL DEFAULT 0,
    output_tokens BIGINT UNSIGNED NOT NULL DEFAULT 0,
    total_tokens BIGINT UNSIGNED NOT NULL DEFAULT 0,

    duration_ms BIGINT UNSIGNED NOT NULL DEFAULT 0,

    error_message VARCHAR(1000) NOT NULL DEFAULT '',

    started_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    finished_at DATETIME(3) NULL,

    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),

    UNIQUE KEY uk_agent_execution_step_number (
                                                  tenant_id,
                                                  execution_id,
                                                  step_number
                                              ),

    KEY idx_agent_steps_type (
                                 tenant_id,
                                 step_type
                             ),

    KEY idx_agent_steps_status (
                                   tenant_id,
                                   status
                               ),

    KEY idx_agent_steps_mcp_log (
                                    tenant_id,
                                    mcp_execution_log_id
                                ),

    KEY idx_agent_steps_created (
                                    tenant_id,
                                    execution_id,
                                    created_at
                                ),

    CONSTRAINT fk_agent_steps_execution
    FOREIGN KEY (tenant_id, execution_id)
    REFERENCES agent_executions (tenant_id, id)
    ON UPDATE RESTRICT
    ON DELETE RESTRICT

    ) ENGINE=InnoDB
    DEFAULT CHARSET=utf8mb4
    COLLATE=utf8mb4_unicode_ci;


-
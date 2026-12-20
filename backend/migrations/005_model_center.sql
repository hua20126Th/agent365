
-- Agent 365
-- Migration: 005_model_center
-- LLM Provider / Model Center

-- 1. 模型服务商配置表
CREATE TABLE IF NOT EXISTS llm_provider_configs (
                                                    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
                                                    tenant_id BIGINT UNSIGNED NOT NULL,
                                                    name VARCHAR(100) NOT NULL,
    provider_code VARCHAR(50) NOT NULL,
    base_url VARCHAR(500) NOT NULL,
    api_key_ciphertext TEXT NOT NULL,
    status TINYINT NOT NULL DEFAULT 1,
    created_by BIGINT UNSIGNED NOT NULL DEFAULT 0,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
    ON UPDATE CURRENT_TIMESTAMP(3),
    deleted_at DATETIME(3) NULL,

    -- 只对未删除的数据生成唯一值
    active_name VARCHAR(100)
    GENERATED ALWAYS AS (
                            CASE WHEN deleted_at IS NULL THEN name ELSE NULL END
                        ) STORED,

    PRIMARY KEY (id),
    UNIQUE KEY uk_provider_tenant_active_name (tenant_id, active_name),
    KEY idx_provider_tenant_id (tenant_id),
    KEY idx_provider_deleted_at (deleted_at)
    ) ENGINE=InnoDB
    DEFAULT CHARSET=utf8mb4
    COLLATE=utf8mb4_unicode_ci;


-- 2. 模型配置表
CREATE TABLE IF NOT EXISTS llm_models (
                                          id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
                                          tenant_id BIGINT UNSIGNED NOT NULL,
                                          provider_id BIGINT UNSIGNED NOT NULL,
                                          model_code VARCHAR(100) NOT NULL,
    model_name VARCHAR(150) NOT NULL,
    model_type VARCHAR(30) NOT NULL,
    context_window INT UNSIGNED NOT NULL DEFAULT 0,
    max_output_tokens INT UNSIGNED NOT NULL DEFAULT 0,
    supports_stream TINYINT(1) NOT NULL DEFAULT 0,
    parameters JSON NULL,
    is_default TINYINT(1) NOT NULL DEFAULT 0,
    status TINYINT NOT NULL DEFAULT 1,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
    ON UPDATE CURRENT_TIMESTAMP(3),
    deleted_at DATETIME(3) NULL,

    -- 同一租户、同一服务商下，未删除的模型编码唯一
    active_model_code VARCHAR(100)
    GENERATED ALWAYS AS (
                            CASE WHEN deleted_at IS NULL THEN model_code ELSE NULL END
                        ) STORED,

    PRIMARY KEY (id),
    UNIQUE KEY uk_model_tenant_provider_code (
                                                 tenant_id,
                                                 provider_id,
                                                 active_model_code
                                             ),
    KEY idx_model_tenant_id (tenant_id),
    KEY idx_model_provider_id (provider_id),
    KEY idx_model_tenant_type_default (
                                          tenant_id,
                                          model_type,
                                          is_default,
                                          status
                                      ),
    KEY idx_model_deleted_at (deleted_at)
    ) ENGINE=InnoDB
    DEFAULT CHARSET=utf8mb4
    COLLATE=utf8mb4_unicode_ci;


-- 3. 注册模型中心权限
INSERT IGNORE INTO sys_permissions
(name, code, resource, action, description)
VALUES
('服务商创建', 'model:provider:create', 'model:provider', 'create', '创建模型服务商'),
('服务商查看', 'model:provider:read', 'model:provider', 'read', '查看模型服务商'),
('服务商修改', 'model:provider:update', 'model:provider', 'update', '修改模型服务商'),
('服务商删除', 'model:provider:delete', 'model:provider', 'delete', '删除模型服务商'),

('模型创建', 'model:create', 'model', 'create', '创建模型配置'),
('模型查看', 'model:read', 'model', 'read', '查看模型配置'),
('模型修改', 'model:update', 'model', 'update', '修改模型配置'),
('模型删除', 'model:delete', 'model', 'delete', '删除模型配置'),
('模型调用', 'model:invoke', 'model', 'invoke', '调用模型进行推理');

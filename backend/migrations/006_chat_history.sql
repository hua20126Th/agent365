
-- Agent 365
-- Migration: 006_chat_history
-- Chat sessions, messages and token usage

-- 1. 聊天会话
CREATE TABLE IF NOT EXISTS ai_chat_sessions (
                                                id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
                                                tenant_id BIGINT UNSIGNED NOT NULL,
                                                user_id BIGINT UNSIGNED NOT NULL,

                                                title VARCHAR(200) NOT NULL DEFAULT '新对话',
    model_id BIGINT UNSIGNED NOT NULL,
    model_name VARCHAR(150) NOT NULL DEFAULT '',

    total_prompt_tokens BIGINT UNSIGNED NOT NULL DEFAULT 0,
    total_completion_tokens BIGINT UNSIGNED NOT NULL DEFAULT 0,
    total_tokens BIGINT UNSIGNED NOT NULL DEFAULT 0,

    message_count INT UNSIGNED NOT NULL DEFAULT 0,
    last_message_at DATETIME(3) NULL,

    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
    ON UPDATE CURRENT_TIMESTAMP(3),
    deleted_at DATETIME(3) NULL,

    PRIMARY KEY (id),

    KEY idx_chat_session_owner (
                                   tenant_id,
                                   user_id,
                                   deleted_at,
                                   updated_at
                               ),

    KEY idx_chat_session_model (
                                   tenant_id,
                                   model_id
                               )
    ) ENGINE=InnoDB
    DEFAULT CHARSET=utf8mb4
    COLLATE=utf8mb4_unicode_ci;


-- 2. 聊天消息
CREATE TABLE IF NOT EXISTS ai_chat_messages (
                                                id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
                                                tenant_id BIGINT UNSIGNED NOT NULL,
                                                session_id BIGINT UNSIGNED NOT NULL,

                                                sequence_no INT UNSIGNED NOT NULL,
                                                role VARCHAR(20) NOT NULL,
    content LONGTEXT NOT NULL,

    model_id BIGINT UNSIGNED NOT NULL DEFAULT 0,

    prompt_tokens INT UNSIGNED NOT NULL DEFAULT 0,
    completion_tokens INT UNSIGNED NOT NULL DEFAULT 0,
    total_tokens INT UNSIGNED NOT NULL DEFAULT 0,

    usage_source VARCHAR(30) NOT NULL DEFAULT 'unavailable',

    status TINYINT NOT NULL DEFAULT 1,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),

    UNIQUE KEY uk_chat_message_sequence (
                                            tenant_id,
                                            session_id,
                                            sequence_no
                                        ),

    KEY idx_chat_message_session (
                                     tenant_id,
                                     session_id,
                                     sequence_no
                                 ),

    KEY idx_chat_message_created (
                                     tenant_id,
                                     created_at
                                 )
    ) ENGINE=InnoDB
    DEFAULT CHARSET=utf8mb4
    COLLATE=utf8mb4_unicode_ci;


-- 3. 模型调用 Token 使用记录
CREATE TABLE IF NOT EXISTS ai_chat_usage_logs (
                                                  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,

                                                  tenant_id BIGINT UNSIGNED NOT NULL,
                                                  user_id BIGINT UNSIGNED NOT NULL,
                                                  session_id BIGINT UNSIGNED NOT NULL,
                                                  message_id BIGINT UNSIGNED NOT NULL,

                                                  model_id BIGINT UNSIGNED NOT NULL,
                                                  model_name VARCHAR(150) NOT NULL DEFAULT '',
    provider_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
    provider_code VARCHAR(50) NOT NULL DEFAULT '',

    prompt_tokens INT UNSIGNED NOT NULL DEFAULT 0,
    completion_tokens INT UNSIGNED NOT NULL DEFAULT 0,
    total_tokens INT UNSIGNED NOT NULL DEFAULT 0,

    usage_source VARCHAR(30) NOT NULL DEFAULT 'unavailable',
    request_status TINYINT NOT NULL DEFAULT 1,

    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),

    KEY idx_chat_usage_tenant_user (
                                       tenant_id,
                                       user_id,
                                       created_at
                                   ),

    KEY idx_chat_usage_session (
                                   tenant_id,
                                   session_id
                               ),

    KEY idx_chat_usage_model (
                                 tenant_id,
                                 model_id,
                                 created_at
                             )
    ) ENGINE=InnoDB
    DEFAULT CHARSET=utf8mb4
    COLLATE=utf8mb4_unicode_ci;

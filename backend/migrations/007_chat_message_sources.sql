
-- 007_chat_message_sources.sql
-- RAG 聊天消息检索来源快照

CREATE TABLE IF NOT EXISTS ai_chat_message_sources (
                                                       id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
                                                       tenant_id BIGINT UNSIGNED NOT NULL,
                                                       message_id BIGINT UNSIGNED NOT NULL,
                                                       knowledge_base_id BIGINT UNSIGNED NOT NULL,
                                                       document_id BIGINT UNSIGNED NOT NULL,
                                                       chunk_id BIGINT UNSIGNED NOT NULL,
                                                       chunk_index INT UNSIGNED NOT NULL,
                                                       score DOUBLE NOT NULL DEFAULT 0,
                                                       content LONGTEXT NOT NULL,
                                                       created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),

    PRIMARY KEY (id),

    UNIQUE KEY uk_tenant_message_chunk (
                                           tenant_id,
                                           message_id,
                                           chunk_id
                                       ),

    KEY idx_tenant_message (
                               tenant_id,
                               message_id
                           ),

    KEY idx_tenant_knowledge_base (
                                      tenant_id,
                                      knowledge_base_id
                                  ),

    KEY idx_tenant_document (
                                tenant_id,
                                document_id
                            )
    ) ENGINE=InnoDB
    DEFAULT CHARSET=utf8mb4
    COLLATE=utf8mb4_unicode_ci
    COMMENT='AI聊天消息的RAG检索来源快照';

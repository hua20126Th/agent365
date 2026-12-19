-- Agent 365 文档 Chunk 表
-- 请在 agent365 数据库中执行一次；如果表已存在，请先核对字段和索引，不要直接重复创建。

CREATE TABLE IF NOT EXISTS `document_chunks` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint unsigned NOT NULL,
  `knowledge_base_id` bigint unsigned NOT NULL,
  `document_id` bigint unsigned NOT NULL,
  `chunk_index` int unsigned NOT NULL,
  `content` mediumtext NOT NULL,
  `char_count` int unsigned NOT NULL DEFAULT '0',
  `token_count` int unsigned NOT NULL DEFAULT '0',
  `content_hash` char(64) NOT NULL DEFAULT '',
  `status` tinyint NOT NULL DEFAULT '0' COMMENT '0=pending,1=processing,2=completed,3=failed',
  `created_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_document_chunk` (`tenant_id`,`document_id`,`chunk_index`),
  KEY `idx_tenant_kb` (`knowledge_base_id`),
  KEY `idx_chunk_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

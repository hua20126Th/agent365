package knowledge

import (
	"context"

	"gorm.io/gorm"
)

type ChunkRepository struct {
	db *gorm.DB
}

func NewChunkRepository(db *gorm.DB) *ChunkRepository {
	return &ChunkRepository{db: db}
}

// ReplaceByDocument 事务性替换文档的全部 Chunk
func (r *ChunkRepository) ReplaceByDocument(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	documentID uint64,
	chunks []DocumentChunk,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 删除旧分块
		if err := tx.
			Where(
				"tenant_id = ? AND knowledge_base_id = ? AND document_id = ?",
				tenantID, kbID, documentID,
			).
			Delete(&DocumentChunk{}).Error; err != nil {
			return err
		}

		if len(chunks) == 0 {
			return nil
		}

		// 统一设置关联信息
		for i := range chunks {
			chunks[i].TenantID = tenantID
			chunks[i].KnowledgeBaseID = kbID
			chunks[i].DocumentID = documentID
			chunks[i].ChunkIndex = uint32(i)
			chunks[i].Status = ChunkStatusPending
		}

		// 批量插入，每批 100 条
		return tx.CreateInBatches(&chunks, 100).Error
	})
}

// ListByDocument 查询文档的全部 Chunk
func (r *ChunkRepository) ListByDocument(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	documentID uint64,
) ([]DocumentChunk, error) {
	var chunks []DocumentChunk

	err := r.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND knowledge_base_id = ? AND document_id = ?",
			tenantID, kbID, documentID,
		).
		Order("chunk_index ASC").
		Find(&chunks).Error

	if err != nil {
		return nil, err
	}

	return chunks, nil
}

// GetByID 根据 ID 查询 Chunk
func (r *ChunkRepository) GetByID(
	ctx context.Context,
	tenantID uint64,
	id uint64,
) (*DocumentChunk, error) {
	var chunk DocumentChunk

	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, id).
		Take(&chunk).Error

	if err != nil {
		return nil, err
	}

	return &chunk, nil
}

// DeleteByDocument 删除文档的全部 Chunk
func (r *ChunkRepository) DeleteByDocument(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	documentID uint64,
) error {
	return r.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND knowledge_base_id = ? AND document_id = ?",
			tenantID, kbID, documentID,
		).
		Delete(&DocumentChunk{}).Error
}

// ListPending 查询待向量化的 Chunk
func (r *ChunkRepository) ListPending(
	ctx context.Context,
	tenantID uint64,
	limit int,
) ([]DocumentChunk, error) {
	var chunks []DocumentChunk

	if limit <= 0 || limit > 500 {
		limit = 100
	}

	err := r.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND status = ?",
			tenantID, ChunkStatusPending,
		).
		Order("id ASC").
		Limit(limit).
		Find(&chunks).Error

	if err != nil {
		return nil, err
	}

	return chunks, nil
}

// UpdateStatus 更新向量化状态
func (r *ChunkRepository) UpdateStatus(
	ctx context.Context,
	tenantID uint64,
	id uint64,
	status int8,
) error {
	if status < ChunkStatusPending || status > ChunkStatusFailed {
		return gorm.ErrInvalidData
	}

	result := r.db.WithContext(ctx).
		Model(&DocumentChunk{}).
		Where("tenant_id = ? AND id = ?", tenantID, id).
		Update("status", status)

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

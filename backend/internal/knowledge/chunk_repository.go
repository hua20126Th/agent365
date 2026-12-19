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

// ClaimPendingByDocument 原子领取指定文档的待向量化 Chunk。
// 通过 status = Pending 条件更新，保证多个请求不会成功领取同一条记录。
func (r *ChunkRepository) ClaimPendingByDocument(
	ctx context.Context,
	tenantID, kbID, documentID uint64,
	limit int,
) ([]DocumentChunk, error) {
	if tenantID == 0 || kbID == 0 || documentID == 0 {
		return nil, gorm.ErrInvalidData
	}

	if limit <= 0 || limit > 64 {
		limit = 32
	}

	var candidates []DocumentChunk
	err := r.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND knowledge_base_id = ? AND document_id = ? AND status = ?",
			tenantID, kbID, documentID, ChunkStatusPending,
		).
		Order("id ASC").
		Limit(limit).
		Find(&candidates).Error
	if err != nil {
		return nil, err
	}

	if len(candidates) == 0 {
		return []DocumentChunk{}, nil
	}

	claimedIDs := make([]uint64, 0, len(candidates))

	for _, item := range candidates {
		result := r.db.WithContext(ctx).
			Model(&DocumentChunk{}).
			Where(
				"tenant_id = ? AND knowledge_base_id = ? AND document_id = ? AND id = ? AND status = ?",
				tenantID, kbID, documentID, item.ID, ChunkStatusPending,
			).
			Update("status", ChunkStatusProcessing)

		if result.Error != nil {
			return nil, result.Error
		}

		// 只有成功将 Pending 更新为 Processing 的请求才拥有该 Chunk。
		if result.RowsAffected == 1 {
			claimedIDs = append(claimedIDs, item.ID)
		}
	}

	if len(claimedIDs) == 0 {
		return []DocumentChunk{}, nil
	}

	var claimed []DocumentChunk
	err = r.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND knowledge_base_id = ? AND document_id = ? AND status = ? AND id IN ?",
			tenantID, kbID, documentID, ChunkStatusProcessing, claimedIDs,
		).
		Order("id ASC").
		Find(&claimed).Error

	if err != nil {
		return nil, err
	}

	return claimed, nil
}

// UpdateProcessingStatus 只允许正在处理的 Chunk 更新为完成或失败。
func (r *ChunkRepository) UpdateProcessingStatus(
	ctx context.Context,
	tenantID, id uint64,
	status int8,
) error {
	if tenantID == 0 || id == 0 {
		return gorm.ErrInvalidData
	}

	if status != ChunkStatusCompleted && status != ChunkStatusFailed {
		return gorm.ErrInvalidData
	}

	result := r.db.WithContext(ctx).
		Model(&DocumentChunk{}).
		Where(
			"tenant_id = ? AND id = ? AND status = ?",
			tenantID, id, ChunkStatusProcessing,
		).
		Update("status", status)

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

// RetryFailedByDocument 将指定文档的失败 Chunk 重置为待处理。
func (r *ChunkRepository) RetryFailedByDocument(
	ctx context.Context,
	tenantID, kbID, documentID uint64,
) (int64, error) {
	if tenantID == 0 || kbID == 0 || documentID == 0 {
		return 0, gorm.ErrInvalidData
	}

	result := r.db.WithContext(ctx).
		Model(&DocumentChunk{}).
		Where(
			"tenant_id = ? AND knowledge_base_id = ? AND document_id = ? AND status = ?",
			tenantID, kbID, documentID, ChunkStatusFailed,
		).
		Update("status", ChunkStatusPending)

	return result.RowsAffected, result.Error
}

// GetByIDs 根据租户、知识库和 Chunk ID 批量查询已完成向量化的 Chunk。
func (r *ChunkRepository) GetByIDs(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	ids []uint64,
) ([]DocumentChunk, error) {
	if tenantID == 0 || kbID == 0 {
		return nil, gorm.ErrInvalidData
	}

	if len(ids) == 0 {
		return []DocumentChunk{}, nil
	}

	var chunks []DocumentChunk

	err := r.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND knowledge_base_id = ? AND id IN ? AND status = ?",
			tenantID,
			kbID,
			ids,
			ChunkStatusCompleted,
		).
		Find(&chunks).Error

	if err != nil {
		return nil, err
	}

	return chunks, nil
}

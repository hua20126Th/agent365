package knowledge

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrDocumentDeleting = errors.New("document is already deleting")
)

type CleanupTaskRepository struct {
	db *gorm.DB
}

func NewCleanupTaskRepository(db *gorm.DB) *CleanupTaskRepository {
	return &CleanupTaskRepository{
		db: db,
	}
}

// CreateDeleteTask 创建文档删除任务。
// 文档状态、任务记录、Chunk ID 快照必须在同一事务中提交。
func (r *CleanupTaskRepository) CreateDeleteTask(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	documentID uint64,
) (*KnowledgeCleanupTask, error) {
	if tenantID == 0 || kbID == 0 || documentID == 0 {
		return nil, gorm.ErrInvalidData
	}

	var task KnowledgeCleanupTask

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. 锁定文档行，避免多个删除请求同时创建任务。
		var doc KnowledgeDocument

		err := tx.
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where(
				"tenant_id = ? AND knowledge_base_id = ? AND id = ?",
				tenantID,
				kbID,
				documentID,
			).
			Take(&doc).Error

		if err != nil {
			return err
		}

		// 2. 检查删除状态。
		if doc.DeletionStatus != DocumentDeletionStatusNormal {
			return ErrDocumentDeleting
		}

		// 当前解析流程使用 Processing 状态。
		// 第一版先拒绝删除正在解析的文档，后续再完善操作协调。
		if doc.Status == DocumentStatusProcessing {
			return ErrDocumentProcessing
		}

		// 3. 创建清理任务。
		task = KnowledgeCleanupTask{
			TenantID:        tenantID,
			KnowledgeBaseID: kbID,
			DocumentID:      documentID,
			TaskType:        CleanupTaskTypeDeleteDocument,
			Status:          CleanupTaskStatusPending,
			FileURL:         doc.FileURL,
		}

		if err := tx.Create(&task).Error; err != nil {
			return err
		}

		// 4. 保存该文档全部 Chunk ID。
		var chunkIDs []uint64

		if err := tx.
			Model(&DocumentChunk{}).
			Where(
				"tenant_id = ? AND knowledge_base_id = ? AND document_id = ?",
				tenantID,
				kbID,
				documentID,
			).
			Order("id ASC").
			Pluck("id", &chunkIDs).Error; err != nil {
			return err
		}

		// 5. 保存 Chunk ID 快照。
		if len(chunkIDs) > 0 {
			items := make([]KnowledgeCleanupTaskChunk, 0, len(chunkIDs))

			for _, chunkID := range chunkIDs {
				items = append(items, KnowledgeCleanupTaskChunk{
					TaskID:  task.ID,
					ChunkID: chunkID,
				})
			}

			if err := tx.CreateInBatches(&items, 100).Error; err != nil {
				return err
			}
		}

		// 6. 将文档标记为正在删除。
		result := tx.
			Model(&KnowledgeDocument{}).
			Where(
				"tenant_id = ? AND knowledge_base_id = ? AND id = ? AND deletion_status = ?",
				tenantID,
				kbID,
				documentID,
				DocumentDeletionStatusNormal,
			).
			Update(
				"deletion_status",
				DocumentDeletionStatusDeleting,
			)

		if result.Error != nil {
			return result.Error
		}

		if result.RowsAffected != 1 {
			return ErrDocumentDeleting
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return &task, nil
}

// GetChunkIDs 获取清理任务保存的 Chunk ID 快照。
func (r *CleanupTaskRepository) GetChunkIDs(
	ctx context.Context,
	taskID uint64,
) ([]uint64, error) {
	var chunkIDs []uint64

	err := r.db.WithContext(ctx).
		Model(&KnowledgeCleanupTaskChunk{}).
		Where("task_id = ?", taskID).
		Order("chunk_id ASC").
		Pluck("chunk_id", &chunkIDs).Error

	if err != nil {
		return nil, err
	}

	return chunkIDs, nil
}

// GetByID 获取清理任务。
func (r *CleanupTaskRepository) GetByID(
	ctx context.Context,
	tenantID uint64,
	taskID uint64,
) (*KnowledgeCleanupTask, error) {
	var task KnowledgeCleanupTask

	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, taskID).
		Take(&task).Error

	if err != nil {
		return nil, err
	}

	return &task, nil
}

// ClaimTask 原子领取待执行任务。
func (r *CleanupTaskRepository) ClaimTask(
	ctx context.Context,
	tenantID uint64,
	taskID uint64,
) error {
	result := r.db.WithContext(ctx).
		Model(&KnowledgeCleanupTask{}).
		Where(
			"tenant_id = ? AND id = ? AND status = ?",
			tenantID,
			taskID,
			CleanupTaskStatusPending,
		).
		Update("status", CleanupTaskStatusProcessing)

	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("cleanup task is not pending or already claimed")
	}
	return nil
}

// MarkFailed 标记任务失败，并保留文档供后续重试。
func (r *CleanupTaskRepository) MarkFailed(
	ctx context.Context,
	task *KnowledgeCleanupTask,
	cause error,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&KnowledgeCleanupTask{}).
			Where(
				"id = ? AND tenant_id = ? AND status = ?",
				task.ID,
				task.TenantID,
				CleanupTaskStatusProcessing,
			).
			Updates(map[string]interface{}{
				"status":        CleanupTaskStatusFailed,
				"retry_count":   gorm.Expr("retry_count + 1"),
				"error_message": cause.Error(),
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("cleanup task status changed unexpectedly")
		}

		// Unscoped 很重要：文档可能已经软删除，但文件清理仍然失败。
		result = tx.Unscoped().
			Model(&KnowledgeDocument{}).
			Where(
				"tenant_id = ? AND knowledge_base_id = ? AND id = ?",
				task.TenantID,
				task.KnowledgeBaseID,
				task.DocumentID,
			).
			Update(
				"deletion_status",
				DocumentDeletionStatusCleanupFailed,
			)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("document not found while marking cleanup failure")
		}

		return nil
	})
}

// MarkCompleted 标记任务和文档均已清理完成。
func (r *CleanupTaskRepository) MarkCompleted(
	ctx context.Context,
	task *KnowledgeCleanupTask,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Unscoped().
			Model(&KnowledgeDocument{}).
			Where(
				"tenant_id = ? AND knowledge_base_id = ? AND id = ?",
				task.TenantID,
				task.KnowledgeBaseID,
				task.DocumentID,
			).
			Update(
				"deletion_status",
				DocumentDeletionStatusDeleted,
			)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("document not found while completing cleanup")
		}

		result = tx.Model(&KnowledgeCleanupTask{}).
			Where(
				"id = ? AND tenant_id = ? AND status = ?",
				task.ID,
				task.TenantID,
				CleanupTaskStatusProcessing,
			).
			Updates(map[string]interface{}{
				"status":        CleanupTaskStatusCompleted,
				"error_message": "",
				"processed_at":  gorm.Expr("CURRENT_TIMESTAMP(3)"),
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("cleanup task status changed unexpectedly")
		}

		return nil
	})
}

// RetryFailedTask 将失败任务重新放回待执行状态。
func (r *CleanupTaskRepository) RetryFailedTask(
	ctx context.Context,
	tenantID uint64,
	taskID uint64,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var task KnowledgeCleanupTask

		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND id = ?", tenantID, taskID).
			Take(&task).Error; err != nil {
			return err
		}

		if task.Status != CleanupTaskStatusFailed {
			return errors.New("only failed cleanup tasks can be retried")
		}

		result := tx.Model(&KnowledgeCleanupTask{}).
			Where(
				"id = ? AND tenant_id = ? AND status = ?",
				taskID,
				tenantID,
				CleanupTaskStatusFailed,
			).
			Updates(map[string]interface{}{
				"status":        CleanupTaskStatusPending,
				"error_message": "",
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("cleanup task retry state changed unexpectedly")
		}

		result = tx.Unscoped().
			Model(&KnowledgeDocument{}).
			Where(
				"tenant_id = ? AND knowledge_base_id = ? AND id = ?",
				task.TenantID,
				task.KnowledgeBaseID,
				task.DocumentID,
			).
			Update(
				"deletion_status",
				DocumentDeletionStatusDeleting,
			)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("document not found while retrying cleanup")
		}

		return nil
	})
}

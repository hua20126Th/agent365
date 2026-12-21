package knowledge

import (
	"context"
	"errors"
	"fmt"

	"agent-365/backend/internal/qdrant"

	"gorm.io/gorm"
)

// VectorDeleter 抽象 Qdrant 删除能力。
type VectorDeleter interface {
	DeletePoints(ctx context.Context, ids []uint64) error
}

type DocumentCleanupService struct {
	db      *gorm.DB
	tasks   *CleanupTaskRepository
	vectors VectorDeleter
	storage FileStorage
}

func NewDocumentCleanupService(
	db *gorm.DB,
	vectors VectorDeleter,
	storage FileStorage,
) *DocumentCleanupService {
	return &DocumentCleanupService{
		db:      db,
		tasks:   NewCleanupTaskRepository(db),
		vectors: vectors,
		storage: storage,
	}
}

// Execute 执行一个文档删除任务。
func (s *DocumentCleanupService) Execute(
	ctx context.Context,
	tenantID uint64,
	taskID uint64,
) error {
	if tenantID == 0 || taskID == 0 {
		return gorm.ErrInvalidData
	}

	if s.vectors == nil || s.storage == nil {
		return errors.New("document cleanup dependencies are not configured")
	}

	task, err := s.tasks.GetByID(ctx, tenantID, taskID)
	if err != nil {
		return err
	}

	// 原子领取，避免同一任务被并发执行。
	if err := s.tasks.ClaimTask(ctx, tenantID, taskID); err != nil {
		return err
	}

	if err := s.executeClaimed(ctx, task); err != nil {
		markErr := s.tasks.MarkFailed(
			context.Background(),
			task,
			err,
		)
		if markErr != nil {
			return fmt.Errorf(
				"cleanup failed: %v; marking task failed also failed: %w",
				err,
				markErr,
			)
		}

		return fmt.Errorf("execute document cleanup: %w", err)
	}

	if err := s.tasks.MarkCompleted(ctx, task); err != nil {
		markErr := s.tasks.MarkFailed(
			context.Background(),
			task,
			err,
		)
		if markErr != nil {
			return fmt.Errorf(
				"complete cleanup failed: %v; marking task failed also failed: %w",
				err,
				markErr,
			)
		}

		return fmt.Errorf("mark cleanup completed: %w", err)
	}

	return nil
}

func (s *DocumentCleanupService) executeClaimed(
	ctx context.Context,
	task *KnowledgeCleanupTask,
) error {
	// 第一步：获取创建任务时保存的 Chunk ID 快照。
	chunkIDs, err := s.tasks.GetChunkIDs(ctx, task.ID)
	if err != nil {
		return fmt.Errorf("get cleanup chunk IDs: %w", err)
	}

	// 第二步：删除 Qdrant 向量。
	// 重试时重复删除不存在的 Point 是允许的。
	if err := s.vectors.DeletePoints(ctx, chunkIDs); err != nil {
		return fmt.Errorf("delete qdrant points: %w", err)
	}

	// 第三步：MySQL 事务删除 Chunk，并软删除文档。
	if err := s.deleteMySQLData(ctx, task); err != nil {
		return fmt.Errorf("delete mysql document data: %w", err)
	}

	// 第四步：删除本地文件。
	// 文件不存在时，LocalStorage.Delete 会按幂等成功处理。
	if task.FileURL != "" {
		if err := s.storage.Delete(ctx, task.FileURL); err != nil {
			return fmt.Errorf("delete document file: %w", err)
		}
	}

	return nil
}

func (s *DocumentCleanupService) deleteMySQLData(
	ctx context.Context,
	task *KnowledgeCleanupTask,
) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 先删除该文档的全部 Chunk。
		if err := tx.
			Where(
				"tenant_id = ? AND knowledge_base_id = ? AND document_id = ?",
				task.TenantID,
				task.KnowledgeBaseID,
				task.DocumentID,
			).
			Delete(&DocumentChunk{}).Error; err != nil {
			return err
		}

		// 查询文档时使用 Unscoped，兼容文件删除失败后的重试。
		var doc KnowledgeDocument
		if err := tx.Unscoped().
			Where(
				"tenant_id = ? AND knowledge_base_id = ? AND id = ?",
				task.TenantID,
				task.KnowledgeBaseID,
				task.DocumentID,
			).
			Take(&doc).Error; err != nil {
			return err
		}

		// 如果之前已经软删除，说明数据库阶段已完成，不重复删除。
		if doc.DeletedAt.Valid {
			return nil
		}

		result := tx.Where(
			"tenant_id = ? AND knowledge_base_id = ? AND id = ? AND deletion_status = ?",
			task.TenantID,
			task.KnowledgeBaseID,
			task.DocumentID,
			DocumentDeletionStatusDeleting,
		).Delete(&KnowledgeDocument{})

		if result.Error != nil {
			return result.Error
		}

		if result.RowsAffected != 1 {
			return errors.New("document deletion state changed unexpectedly")
		}

		return nil
	})
}

// Retry 重新执行一个失败的清理任务。
func (s *DocumentCleanupService) Retry(
	ctx context.Context,
	tenantID uint64,
	taskID uint64,
) error {
	if err := s.tasks.RetryFailedTask(ctx, tenantID, taskID); err != nil {
		return err
	}

	return s.Execute(ctx, tenantID, taskID)
}

// 让编译器确认当前 Qdrant Client 满足 VectorDeleter。
var _ VectorDeleter = (*qdrant.Client)(nil)

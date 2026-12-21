package knowledge

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

type DocumentRepository struct{ db *gorm.DB }

var (
	ErrDocumentOperationInProgress    = errors.New("document operation is in progress")
	ErrDocumentOperationTokenMismatch = errors.New("document operation token mismatch")
	ErrDocumentOperationLeaseExpired  = errors.New("document operation lease expired")
)

func NewDocumentRepository(db *gorm.DB) *DocumentRepository { return &DocumentRepository{db: db} }

func (r *DocumentRepository) Create(ctx context.Context, doc *KnowledgeDocument) error {
	return r.db.WithContext(ctx).Create(doc).Error
}

func (r *DocumentRepository) GetByID(ctx context.Context, tenantID, kbID, documentID uint64) (*KnowledgeDocument, error) {
	var doc KnowledgeDocument
	err := r.db.WithContext(ctx).Where("tenant_id = ? AND knowledge_base_id = ? AND id = ?", tenantID, kbID, documentID).Take(&doc).Error
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

func (r *DocumentRepository) List(ctx context.Context, tenantID, kbID uint64, page, pageSize int) ([]KnowledgeDocument, int64, error) {
	var docs []KnowledgeDocument
	var total int64
	q := r.db.WithContext(ctx).Model(&KnowledgeDocument{}).Where("tenant_id = ? AND knowledge_base_id = ?", tenantID, kbID)
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := q.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&docs).Error; err != nil {
		return nil, 0, err
	}
	if docs == nil {
		docs = []KnowledgeDocument{}
	}
	return docs, total, nil
}

func (r *DocumentRepository) Delete(ctx context.Context, tenantID, kbID, documentID uint64) error {
	result := r.db.WithContext(ctx).Where("tenant_id = ? AND knowledge_base_id = ? AND id = ?", tenantID, kbID, documentID).Delete(&KnowledgeDocument{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *DocumentRepository) UpdateProcessingStatus(
	ctx context.Context,
	tenantID uint64,
	documentID uint64,
	status int8,
	errorMessage string,
) error {
	q := r.db.WithContext(ctx).
		Model(&KnowledgeDocument{}).
		Where(
			`tenant_id = ?
            AND id = ?
            AND deletion_status = ?
            AND operation_status = ?`,
			tenantID,
			documentID,
			DocumentDeletionStatusNormal,
			DocumentOperationParsing,
		)

	if status == DocumentStatusProcessing {
		q = q.Where("status <> ?", DocumentStatusProcessing)
	} else {
		q = q.Where("status = ?", DocumentStatusProcessing)
	}

	result := q.Updates(map[string]interface{}{
		"status":        status,
		"error_message": errorMessage,
	})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 1 {
		return nil
	}

	var doc KnowledgeDocument

	err := r.db.WithContext(ctx).
		Select(
			"id",
			"deletion_status",
			"operation_status",
			"status",
		).
		Where(
			"tenant_id = ? AND id = ?",
			tenantID,
			documentID,
		).
		Take(&doc).Error

	if err != nil {
		return err
	}

	if doc.DeletionStatus != DocumentDeletionStatusNormal {
		return ErrDocumentDeleting
	}

	if doc.OperationStatus != DocumentOperationParsing {
		return errors.New("document parsing operation is not owned")
	}

	if status == DocumentStatusProcessing &&
		doc.Status == DocumentStatusProcessing {
		return ErrDocumentProcessing
	}

	return errors.New("document status was not updated")
}

// AcquireOperation 原子获取文档操作锁。
// 仅允许空闲且未删除的文档获取锁，不自动抢占过期锁。
func (r *DocumentRepository) AcquireOperation(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	documentID uint64,
	operationStatus int8,
	token string,
	leaseDuration time.Duration,
) error {
	if tenantID == 0 || kbID == 0 || documentID == 0 {
		return gorm.ErrInvalidData
	}

	if operationStatus != DocumentOperationParsing &&
		operationStatus != DocumentOperationVectorizing {
		return errors.New("invalid document operation status")
	}

	if token == "" || len(token) > 64 {
		return errors.New("invalid operation token")
	}

	if leaseDuration <= 0 {
		return errors.New("operation lease duration must be positive")
	}

	leaseUntil := time.Now().Add(leaseDuration)

	result := r.db.WithContext(ctx).
		Model(&KnowledgeDocument{}).
		Where(
			`tenant_id = ?
            AND knowledge_base_id = ?
            AND id = ?
            AND deletion_status = ?
            AND operation_status = ?`,
			tenantID,
			kbID,
			documentID,
			DocumentDeletionStatusNormal,
			DocumentOperationIdle,
		).
		Updates(map[string]interface{}{
			"operation_status":      operationStatus,
			"operation_token":       token,
			"operation_lease_until": leaseUntil,
		})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 1 {
		return nil
	}

	var doc KnowledgeDocument
	err := r.db.WithContext(ctx).
		Select("id", "deletion_status", "operation_status").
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

	if doc.DeletionStatus != DocumentDeletionStatusNormal {
		return ErrDocumentDeleting
	}

	return ErrDocumentOperationInProgress
}

// RenewOperation 仅允许当前持有者续期。
// 已过期的租约不能通过本方法恢复。
func (r *DocumentRepository) RenewOperation(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	documentID uint64,
	token string,
	leaseDuration time.Duration,
) error {
	if token == "" || leaseDuration <= 0 {
		return errors.New("invalid operation lease parameters")
	}

	leaseUntil := time.Now().Add(leaseDuration)

	result := r.db.WithContext(ctx).
		Model(&KnowledgeDocument{}).
		Where(
			`tenant_id = ?
            AND knowledge_base_id = ?
            AND id = ?
            AND deletion_status = ?
            AND operation_token = ?
            AND operation_status <> ?
            AND operation_lease_until > ?`,
			tenantID,
			kbID,
			documentID,
			DocumentDeletionStatusNormal,
			token,
			DocumentOperationIdle,
			time.Now(),
		).
		Update("operation_lease_until", leaseUntil)

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected != 1 {
		return ErrDocumentOperationLeaseExpired
	}

	return nil
}

// ReleaseOperation 只能释放当前 token 持有的操作锁。
// 防止旧任务释放后来任务获取的锁。
func (r *DocumentRepository) ReleaseOperation(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	documentID uint64,
	token string,
) error {
	if token == "" {
		return errors.New("operation token is required")
	}

	result := r.db.WithContext(ctx).
		Model(&KnowledgeDocument{}).
		Where(
			`tenant_id = ?
            AND knowledge_base_id = ?
            AND id = ?
            AND operation_token = ?
            AND operation_status <> ?`,
			tenantID,
			kbID,
			documentID,
			token,
			DocumentOperationIdle,
		).
		Updates(map[string]interface{}{
			"operation_status":      DocumentOperationIdle,
			"operation_token":       "",
			"operation_lease_until": nil,
		})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected != 1 {
		return ErrDocumentOperationTokenMismatch
	}

	return nil
}

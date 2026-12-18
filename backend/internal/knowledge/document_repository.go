package knowledge

import (
	"context"

	"gorm.io/gorm"
)

type DocumentRepository struct {
	db *gorm.DB
}

func NewDocumentRepository(db *gorm.DB) *DocumentRepository {
	return &DocumentRepository{db: db}
}

func (r *DocumentRepository) GetByID(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	documentID uint64,
) (*KnowledgeDocument, error) {
	var doc KnowledgeDocument

	err := r.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND knowledge_base_id = ? AND id = ?",
			tenantID,
			kbID,
			documentID,
		).
		Take(&doc).Error

	if err != nil {
		return nil, err
	}

	return &doc, nil
}

func (r *DocumentRepository) UpdateProcessingStatus(
	ctx context.Context,
	tenantID uint64,
	documentID uint64,
	status int8,
	errorMessage string,
) error {
	result := r.db.WithContext(ctx).
		Model(&KnowledgeDocument{}).
		Where(
			"tenant_id = ? AND id = ?",
			tenantID,
			documentID,
		).
		Updates(map[string]interface{}{
			"status":        status,
			"error_message": errorMessage,
		})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

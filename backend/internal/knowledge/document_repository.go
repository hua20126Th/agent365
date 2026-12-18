package knowledge

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

type DocumentRepository struct{ db *gorm.DB }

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

func (r *DocumentRepository) UpdateProcessingStatus(ctx context.Context, tenantID, documentID uint64, status int8, errorMessage string) error {
	q := r.db.WithContext(ctx).Model(&KnowledgeDocument{}).Where("tenant_id = ? AND id = ?", tenantID, documentID)
	if status == DocumentStatusProcessing {
		q = q.Where("status <> ?", DocumentStatusProcessing)
	}
	result := q.Updates(map[string]interface{}{"status": status, "error_message": errorMessage})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		var count int64
		if err := r.db.WithContext(ctx).Model(&KnowledgeDocument{}).Where("tenant_id = ? AND id = ?", tenantID, documentID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return gorm.ErrRecordNotFound
		}
		if status == DocumentStatusProcessing {
			return ErrDocumentProcessing
		}
		return errors.New("document status was not updated")
	}
	return nil
}

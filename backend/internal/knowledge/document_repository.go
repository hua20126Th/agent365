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

func (r *DocumentRepository) Create(
	ctx context.Context,
	doc *KnowledgeDocument,
) error {
	return r.db.WithContext(ctx).Create(doc).Error
}

func (r *DocumentRepository) GetByID(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	docID uint64,
) (*KnowledgeDocument, error) {
	var doc KnowledgeDocument

	err := r.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND knowledge_base_id = ? AND id = ?",
			tenantID, kbID, docID,
		).
		First(&doc).Error

	if err != nil {
		return nil, err
	}

	return &doc, nil
}

func (r *DocumentRepository) List(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	page int,
	pageSize int,
) ([]KnowledgeDocument, int64, error) {
	var docs []KnowledgeDocument
	var total int64

	query := r.db.WithContext(ctx).
		Model(&KnowledgeDocument{}).
		Where(
			"tenant_id = ? AND knowledge_base_id = ?",
			tenantID, kbID,
		)

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	err := query.
		Order("created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&docs).Error

	if err != nil {
		return nil, 0, err
	}

	if docs == nil {
		docs = []KnowledgeDocument{}
	}

	return docs, total, nil
}

func (r *DocumentRepository) Delete(
	ctx context.Context,
	tenantID uint64,
	kbID uint64,
	docID uint64,
) error {
	result := r.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND knowledge_base_id = ? AND id = ?",
			tenantID, kbID, docID,
		).
		Delete(&KnowledgeDocument{})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

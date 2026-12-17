package knowledge

import (
	"context"

	"gorm.io/gorm"
)

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(
	ctx context.Context,
	item *KnowledgeBase,
) error {
	return r.db.WithContext(ctx).Create(item).Error
}

func (r *Repository) GetByID(
	ctx context.Context,
	tenantID uint64,
	id uint64,
) (*KnowledgeBase, error) {
	var item KnowledgeBase

	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, id).
		Take(&item).Error

	if err != nil {
		return nil, err
	}

	return &item, nil
}

func (r *Repository) List(
	ctx context.Context,
	tenantID uint64,
	req KnowledgeBaseListRequest,
) ([]KnowledgeBase, int64, error) {
	var items []KnowledgeBase
	var total int64

	query := r.db.WithContext(ctx).
		Model(&KnowledgeBase{}).
		Where("tenant_id = ?", tenantID)

	if req.Keyword != "" {
		keyword := "%" + req.Keyword + "%"
		query = query.Where(
			"(name LIKE ? OR description LIKE ?)",
			keyword, keyword,
		)
	}

	if req.Status != nil {
		query = query.Where("status = ?", *req.Status)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (req.Page - 1) * req.PageSize

	err := query.
		Order("created_at DESC").
		Offset(offset).
		Limit(req.PageSize).
		Find(&items).Error

	if err != nil {
		return nil, 0, err
	}

	if items == nil {
		items = []KnowledgeBase{}
	}

	return items, total, nil
}

func (r *Repository) Update(
	ctx context.Context,
	tenantID uint64,
	id uint64,
	updates map[string]interface{},
) error {
	result := r.db.WithContext(ctx).
		Model(&KnowledgeBase{}).
		Where("tenant_id = ? AND id = ?", tenantID, id).
		Updates(updates)

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

func (r *Repository) Delete(
	ctx context.Context,
	tenantID uint64,
	id uint64,
) error {
	result := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, id).
		Delete(&KnowledgeBase{})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

func (r *Repository) CollectionExists(
	ctx context.Context,
	tenantID uint64,
	collection string,
) (bool, error) {
	var count int64

	err := r.db.WithContext(ctx).
		Model(&KnowledgeBase{}).
		Where(
			"tenant_id = ? AND vector_collection = ?",
			tenantID, collection,
		).
		Count(&count).Error

	return count > 0, err
}

package modelcenter

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func isDuplicateError(err error) bool {
	return err != nil &&
		strings.Contains(strings.ToLower(err.Error()), "duplicate")
}

func (r *Repository) lockTenant(tx *gorm.DB, tenantID uint64) error {
	var tenant struct {
		ID uint64
	}

	return tx.Table("tenants").
		Select("id").
		Where("id = ?", tenantID).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Take(&tenant).Error
}

// ---------------- Provider ----------------

func (r *Repository) CreateProvider(
	ctx context.Context,
	provider *ProviderConfig,
) error {
	err := r.db.WithContext(ctx).Create(provider).Error
	if isDuplicateError(err) {
		return ErrProviderExists
	}
	return err
}

func (r *Repository) ListProviders(
	ctx context.Context,
	tenantID uint64,
) ([]ProviderItem, error) {
	var items []ProviderItem

	err := r.db.WithContext(ctx).
		Model(&ProviderConfig{}).
		Select(
			"id",
			"name",
			"provider_code",
			"base_url",
			"status",
			"created_at",
			"updated_at",
		).
		Where("tenant_id = ?", tenantID).
		Order("id DESC").
		Find(&items).Error

	return items, err
}

func (r *Repository) GetProvider(
	ctx context.Context,
	tenantID, providerID uint64,
) (*ProviderConfig, error) {
	var provider ProviderConfig

	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, providerID).
		First(&provider).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrProviderNotFound
	}
	if err != nil {
		return nil, err
	}

	return &provider, nil
}

func (r *Repository) UpdateProvider(
	ctx context.Context,
	tenantID, providerID uint64,
	updates map[string]interface{},
) error {
	var provider ProviderConfig

	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, providerID).
		First(&provider).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrProviderNotFound
	}
	if err != nil {
		return err
	}

	return r.db.WithContext(ctx).
		Model(&provider).
		Updates(updates).Error
}

func (r *Repository) DeleteProvider(
	ctx context.Context,
	tenantID, providerID uint64,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := r.lockTenant(tx, tenantID); err != nil {
			return err
		}

		var provider ProviderConfig
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND id = ?", tenantID, providerID).
			First(&provider).Error

		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrProviderNotFound
		}
		if err != nil {
			return err
		}

		var count int64
		if err := tx.Model(&Model{}).
			Where("tenant_id = ? AND provider_id = ?", tenantID, providerID).
			Count(&count).Error; err != nil {
			return err
		}

		if count > 0 {
			return ErrProviderHasModels
		}

		return tx.Delete(&provider).Error
	})
}

// ---------------- Model ----------------

func (r *Repository) CreateModel(
	ctx context.Context,
	model *Model,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := r.lockTenant(tx, model.TenantID); err != nil {
			return err
		}

		var provider ProviderConfig
		err := tx.Where(
			"tenant_id = ? AND id = ? AND status = ?",
			model.TenantID,
			model.ProviderID,
			StatusEnabled,
		).First(&provider).Error

		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrProviderNotFound
		}
		if err != nil {
			return err
		}

		if model.IsDefault {
			if err := tx.Model(&Model{}).
				Where(
					"tenant_id = ? AND model_type = ?",
					model.TenantID,
					model.ModelType,
				).
				Update("is_default", false).Error; err != nil {
				return err
			}
		}

		err = tx.Create(model).Error
		if isDuplicateError(err) {
			return ErrModelExists
		}
		return err
	})
}

func (r *Repository) ListModels(
	ctx context.Context,
	tenantID uint64,
	modelType string,
) ([]Model, error) {
	var models []Model

	query := r.db.WithContext(ctx).
		Where("tenant_id = ?", tenantID)

	if modelType != "" {
		query = query.Where("model_type = ?", modelType)
	}

	err := query.Order("id DESC").Find(&models).Error
	return models, err
}

func (r *Repository) GetModel(
	ctx context.Context,
	tenantID, modelID uint64,
) (*Model, error) {
	var model Model
	fmt.Println("----------------------------")
	fmt.Println(tenantID)
	fmt.Println("----------------------------")
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, modelID).
		First(&model).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrModelNotFound
	}
	if err != nil {
		return nil, err
	}

	return &model, nil
}

func (r *Repository) GetDefaultModel(
	ctx context.Context,
	tenantID uint64,
	modelType string,
) (*Model, error) {
	var model Model

	err := r.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND model_type = ? AND is_default = ? AND status = ?",
			tenantID,
			modelType,
			true,
			StatusEnabled,
		).
		First(&model).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrModelNotFound
	}
	if err != nil {
		return nil, err
	}

	return &model, nil
}

func (r *Repository) UpdateModel(
	ctx context.Context,
	tenantID, modelID uint64,
	updates map[string]interface{},
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := r.lockTenant(tx, tenantID); err != nil {
			return err
		}

		var model Model
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND id = ?", tenantID, modelID).
			First(&model).Error

		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrModelNotFound
		}
		if err != nil {
			return err
		}

		providerID := model.ProviderID
		if value, ok := updates["provider_id"]; ok {
			providerID = value.(uint64)
		}

		var provider ProviderConfig
		err = tx.Where(
			"tenant_id = ? AND id = ? AND status = ?",
			tenantID,
			providerID,
			StatusEnabled,
		).First(&provider).Error

		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrProviderNotFound
		}
		if err != nil {
			return err
		}

		modelType := model.ModelType
		if value, ok := updates["model_type"]; ok {
			modelType = value.(string)
		}

		if isDefault, ok := updates["is_default"].(bool); ok && isDefault {
			if err := tx.Model(&Model{}).
				Where(
					"tenant_id = ? AND model_type = ? AND id <> ?",
					tenantID,
					modelType,
					modelID,
				).
				Update("is_default", false).Error; err != nil {
				return err
			}
		}

		return tx.Model(&model).Updates(updates).Error
	})
}

func (r *Repository) DeleteModel(
	ctx context.Context,
	tenantID, modelID uint64,
) error {
	var model Model

	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, modelID).
		First(&model).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrModelNotFound
	}
	if err != nil {
		return err
	}

	return r.db.WithContext(ctx).Delete(&model).Error
}

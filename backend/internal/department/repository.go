package department

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(
	ctx context.Context,
	input CreateDepartmentInput,
) (*Department, error) {
	var result Department

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var tenant struct {
			ID uint64
		}

		if err := tx.Table("tenants").
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id").
			Where("id = ? AND status = 1", input.TenantID).
			Take(&tenant).Error; err != nil {
			return err
		}

		if input.ParentID != 0 {
			if err := checkParent(tx, input.TenantID, input.ParentID, 0); err != nil {
				return err
			}
		}

		var count int64
		if err := tx.Model(&Department{}).
			Where("tenant_id = ? AND code = ?", input.TenantID, input.Code).
			Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrDepartmentExists
		}

		result = Department{
			TenantID:    input.TenantID,
			ParentID:    input.ParentID,
			Name:        input.Name,
			Code:        input.Code,
			Description: input.Description,
			Sort:        input.Sort,
			Status:      StatusEnabled,
		}

		return tx.Create(&result).Error
	})

	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (r *Repository) List(
	ctx context.Context,
	tenantID uint64,
) ([]DepartmentListItem, error) {
	items := make([]DepartmentListItem, 0)

	err := r.db.WithContext(ctx).
		Table("departments d").
		Select(`
			d.id,
			d.parent_id,
			d.name,
			d.code,
			d.description,
			d.sort,
			d.status,
			d.created_at,
			d.updated_at,
			COUNT(dm.id) AS member_count
		`).
		Joins(`
			LEFT JOIN department_members dm
			ON dm.tenant_id = d.tenant_id
			AND dm.department_id = d.id
		`).
		Where("d.tenant_id = ?", tenantID).
		Where("d.deleted_at IS NULL").
		Group("d.id").
		Order("d.parent_id ASC, d.sort ASC, d.id ASC").
		Scan(&items).Error

	return items, err
}

func (r *Repository) Get(
	ctx context.Context,
	tenantID, departmentID uint64,
) (*DepartmentListItem, error) {
	var item DepartmentListItem

	err := r.db.WithContext(ctx).
		Table("departments d").
		Select(`
			d.id,
			d.parent_id,
			d.name,
			d.code,
			d.description,
			d.sort,
			d.status,
			d.created_at,
			d.updated_at,
			(
				SELECT COUNT(*)
				FROM department_members dm
				WHERE dm.tenant_id = d.tenant_id
				  AND dm.department_id = d.id
			) AS member_count
		`).
		Where("d.tenant_id = ?", tenantID).
		Where("d.id = ?", departmentID).
		Where("d.deleted_at IS NULL").
		Take(&item).Error

	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *Repository) Update(
	ctx context.Context,
	input UpdateDepartmentInput,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var tenant struct {
			ID uint64
		}
		if err := tx.Table("tenants").
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id").
			Where("id = ? AND status = 1", input.TenantID).
			Take(&tenant).Error; err != nil {
			return err
		}

		var current Department
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND id = ?", input.TenantID, input.DepartmentID).
			Take(&current).Error; err != nil {
			return err
		}

		updates := make(map[string]interface{})

		if input.Name != nil {
			updates["name"] = *input.Name
		}
		if input.Description != nil {
			updates["description"] = *input.Description
		}
		if input.Sort != nil {
			updates["sort"] = *input.Sort
		}
		if input.Status != nil {
			updates["status"] = *input.Status
		}
		if input.ParentID != nil {
			if *input.ParentID == input.DepartmentID {
				return ErrDepartmentCycle
			}
			if err := checkParent(tx, input.TenantID, *input.ParentID, input.DepartmentID); err != nil {
				return err
			}
			updates["parent_id"] = *input.ParentID
		}

		if len(updates) == 0 {
			return ErrInvalidInput
		}

		return tx.Model(&Department{}).
			Where("tenant_id = ? AND id = ?", input.TenantID, input.DepartmentID).
			Updates(updates).Error
	})
}

func (r *Repository) Delete(
	ctx context.Context,
	tenantID, departmentID uint64,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var tenant struct {
			ID uint64
		}
		if err := tx.Table("tenants").
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id").
			Where("id = ? AND status = 1", tenantID).
			Take(&tenant).Error; err != nil {
			return err
		}

		var dept Department
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND id = ?", tenantID, departmentID).
			Take(&dept).Error; err != nil {
			return err
		}

		var childCount int64
		if err := tx.Model(&Department{}).
			Where("tenant_id = ? AND parent_id = ?", tenantID, departmentID).
			Count(&childCount).Error; err != nil {
			return err
		}

		var memberCount int64
		if err := tx.Model(&DepartmentMember{}).
			Where("tenant_id = ? AND department_id = ?", tenantID, departmentID).
			Count(&memberCount).Error; err != nil {
			return err
		}

		if childCount > 0 || memberCount > 0 {
			return ErrDepartmentNotEmpty
		}

		return tx.Delete(&dept).Error
	})
}

func (r *Repository) AssignMember(
	ctx context.Context,
	tenantID, departmentID, userID uint64,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var tenant struct {
			ID uint64
		}
		if err := tx.Table("tenants").
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id").
			Where("id = ? AND status = 1", tenantID).
			Take(&tenant).Error; err != nil {
			return err
		}

		var dept Department
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND id = ? AND status = 1", tenantID, departmentID).
			Take(&dept).Error; err != nil {
			return err
		}

		var member struct {
			ID uint64
		}
		if err := tx.Table("tenant_members").
			Select("id").
			Where("tenant_id = ? AND user_id = ? AND status = 1", tenantID, userID).
			Take(&member).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return ErrMemberNotFound
			}
			return err
		}

		var count int64
		if err := tx.Model(&DepartmentMember{}).
			Where("tenant_id = ? AND user_id = ?", tenantID, userID).
			Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrMemberAssigned
		}

		return tx.Create(&DepartmentMember{
			TenantID:     tenantID,
			DepartmentID: departmentID,
			UserID:       userID,
		}).Error
	})
}

func (r *Repository) RemoveMember(
	ctx context.Context,
	tenantID, departmentID, userID uint64,
) error {
	result := r.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND department_id = ? AND user_id = ?",
			tenantID, departmentID, userID,
		).
		Delete(&DepartmentMember{})

	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrMemberNotAssigned
	}
	return nil
}

func (r *Repository) ListMembers(
	ctx context.Context,
	tenantID, departmentID uint64,
) (*DepartmentMemberList, error) {
	var dept Department
	if err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, departmentID).
		Take(&dept).Error; err != nil {
		return nil, err
	}

	items := make([]DepartmentMemberItem, 0)
	query := r.db.WithContext(ctx).
		Table("department_members dm").
		Select(`
			dm.user_id,
			u.email,
			u.name,
			dm.created_at
		`).
		Joins("JOIN users u ON u.id = dm.user_id").
		Joins(`
			JOIN tenant_members tm
			ON tm.tenant_id = dm.tenant_id
			AND tm.user_id = dm.user_id
		`).
		Where("dm.tenant_id = ? AND dm.department_id = ?", tenantID, departmentID).
		Where("tm.status = 1")

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	if err := query.Order("dm.created_at DESC").Scan(&items).Error; err != nil {
		return nil, err
	}

	return &DepartmentMemberList{
		DepartmentID: departmentID,
		Total:        total,
		List:         items,
	}, nil
}

// checkParent 检查父部门存在、属于当前租户，并且不会形成循环。
func checkParent(
	tx *gorm.DB,
	tenantID, parentID, currentDepartmentID uint64,
) error {
	if parentID == 0 {
		return nil
	}

	visited := make(map[uint64]bool)
	currentID := parentID

	for depth := 0; currentID != 0; depth++ {
		if depth >= 1000 {
			return ErrDepartmentCycle
		}
		if currentID == currentDepartmentID && currentDepartmentID != 0 {
			return ErrDepartmentCycle
		}
		if visited[currentID] {
			return ErrDepartmentCycle
		}
		visited[currentID] = true

		var parent struct {
			ID       uint64
			ParentID uint64
		}

		err := tx.Model(&Department{}).
			Select("id", "parent_id").
			Where("tenant_id = ? AND id = ?", tenantID, currentID).
			Take(&parent).Error
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				return ErrParentNotFound
			}
			return err
		}

		currentID = parent.ParentID
	}

	return nil
}

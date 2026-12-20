package user

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrLastOwner = errors.New("不能禁用或移除企业最后一个有效所有者")
)

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// ListMembers 查询当前租户成员
func (r *Repository) ListMembers(
	ctx context.Context,
	tenantID uint64,
	page, pageSize int,
	keyword string,
) (*Pagination, error) {

	query := r.db.WithContext(ctx).
		Table("tenant_members tm").
		Joins("JOIN users u ON u.id = tm.user_id").
		Where("tm.tenant_id = ?", tenantID)

	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where(
			"(u.email LIKE ? OR u.name LIKE ?)",
			like, like,
		)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	list := make([]MemberListItem, 0)

	err := query.
		Select(`
            u.id AS user_id,
            tm.id AS member_id,
            u.email,
            u.name,
            u.status AS user_status,
            tm.status,
            tm.role AS member_role,
            tm.created_at
        `).
		Order("tm.id DESC").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Scan(&list).Error

	if err != nil {
		return nil, err
	}

	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(pageSize) - 1) / int64(pageSize))
	}

	return &Pagination{
		Page:       page,
		PageSize:   pageSize,
		Total:      total,
		TotalPages: totalPages,
		List:       list,
	}, nil
}

// GetMember 查询当前租户指定成员
func (r *Repository) GetMember(
	ctx context.Context,
	tenantID uint64,
	userID uint64,
) (*MemberDetail, error) {

	var detail MemberDetail

	err := r.db.WithContext(ctx).
		Table("tenant_members tm").
		Select(`
             	tm.user_id AS user_id,
				tm.id AS member_id,
				u.email AS email,
				u.name AS name,
				u.status AS user_status,
				tm.status AS status,
				tm.role AS member_role,
				tm.created_at AS created_at,
				tm.updated_at AS updated_at
        `).
		Joins("JOIN users u ON u.id = tm.user_id").
		Where("tm.tenant_id = ?", tenantID).
		Where("tm.user_id = ?", userID).
		First(&detail).Error

	if err != nil {
		return nil, err
	}

	// 第二次查询用户 RBAC 角色
	roles, err := r.ListMemberRoles(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}

	detail.Roles = roles

	return &detail, nil
}

// ListMemberRoles 查询用户在当前租户中的 RBAC 角色
func (r *Repository) ListMemberRoles(
	ctx context.Context,
	tenantID, userID uint64,
) ([]RoleSummary, error) {

	roles := make([]RoleSummary, 0)

	err := r.db.WithContext(ctx).
		Table("sys_roles r").
		Select("r.id, r.name, r.code").
		Joins(`
            JOIN sys_user_roles ur
            ON ur.role_id = r.id
            AND ur.tenant_id = r.tenant_id
        `).
		Where(
			"ur.tenant_id = ? AND ur.user_id = ? AND r.status = 1",
			tenantID, userID,
		).
		Order("r.id ASC").
		Scan(&roles).Error

	return roles, err
}

// UpdateMemberStatus 修改租户成员状态
func (r *Repository) UpdateMemberStatus(
	ctx context.Context,
	tenantID, userID uint64,
	status uint8,
) error {

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {

		// 锁定租户，串行化 Owner 状态变更
		var tenant struct {
			ID uint64
		}

		if err := tx.Table("tenants").
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", tenantID).
			Take(&tenant).Error; err != nil {
			return err
		}

		var member struct {
			ID     uint64
			Role   string
			Status uint8
		}

		if err := tx.Table("tenant_members").
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id", "role", "status").
			Where(
				"tenant_id = ? AND user_id = ?",
				tenantID, userID,
			).
			Take(&member).Error; err != nil {
			return err
		}

		if member.Role == "owner" &&
			member.Status == 1 &&
			status == 0 {

			var count int64

			if err := tx.Table("tenant_members").
				Where(
					"tenant_id = ? AND role = ? AND status = 1",
					tenantID, "owner",
				).
				Count(&count).Error; err != nil {
				return err
			}

			if count <= 1 {
				return ErrLastOwner
			}
		}

		result := tx.Table("tenant_members").
			Where("id = ?", member.ID).
			Update("status", status)

		if result.Error != nil {
			return result.Error
		}

		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}

		return nil
	})
}

// RemoveMember 移除企业成员
func (r *Repository) RemoveMember(
	ctx context.Context,
	tenantID, userID uint64,
) error {

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {

		// 锁定租户，避免并发移除最后一个 Owner
		var tenant struct {
			ID uint64
		}

		if err := tx.Table("tenants").
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", tenantID).
			Take(&tenant).Error; err != nil {
			return err
		}

		var member struct {
			ID     uint64
			Role   string
			Status uint8
		}

		if err := tx.Table("tenant_members").
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id", "role", "status").
			Where(
				"tenant_id = ? AND user_id = ?",
				tenantID, userID,
			).
			Take(&member).Error; err != nil {
			return err
		}

		if member.Role == "owner" && member.Status == 1 {
			var count int64

			if err := tx.Table("tenant_members").
				Where(
					"tenant_id = ? AND role = ? AND status = 1",
					tenantID, "owner",
				).
				Count(&count).Error; err != nil {
				return err
			}

			if count <= 1 {
				return ErrLastOwner
			}
		}

		// 删除当前租户的 RBAC 角色关系
		if err := tx.Exec(
			`DELETE FROM sys_user_roles
             WHERE tenant_id = ? AND user_id = ?`,
			tenantID, userID,
		).Error; err != nil {
			return err
		}

		// 删除租户成员关系，不删除 users 全局账号
		result := tx.Exec(
			`DELETE FROM tenant_members
             WHERE tenant_id = ? AND user_id = ?`,
			tenantID, userID,
		)

		if result.Error != nil {
			return result.Error
		}

		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}

		return nil
	})
}
